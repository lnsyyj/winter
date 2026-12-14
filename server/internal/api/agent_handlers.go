// Package api 的 Agent pull-mode 端点（ADR-03/19/36）。
// Agent 用哈希后的预共享 token 认证，与浏览器 Cookie/CSRF 栈完全分离；
// 控制面只下发工单，绝不执行 Ceph 命令。
package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lnsyyj/winter/server/internal/auth"
	"github.com/lnsyyj/winter/server/internal/task"
)

// slogClaimError 以统一格式记录队列操作失败（所有 Agent 端点共用）。
// 参数：err —— 原始错误。返回值：无。副作用：输出一条 error 日志。
// 注意事项：本 helper 只负责日志；HTTP 响应由各 handler 用 fail() 独立写出。
func slogClaimError(err error) {
	slog.Error("agent task operation failed", "error", err)
}

// Agent pull-mode 端点（ADR-03/19/36）：用哈希后的预共享 token 认证；
// mTLS（ADR-28）后续会再加一层校验。控制面只下发工单，不执行 Ceph 命令。
//
// requireAgent 返回 Agent 专用鉴权中间件：校验 Authorization: Agent <token>。
//
// 参数：无（方法接收者提供 db）。返回值：gin.HandlerFunc，仅注册在 /v1/agent/* 路由组。
//
// 校验流程：
//  1. 头必须以 "Agent " 开头（6 个字符，含空格）——注意不能写成 [:7]，
//     那会连 token 首字符一起切掉导致永远不匹配；
//  2. 明文 token 经 auth.HashRefreshToken（SHA-256）与 agent_tokens.token_hash 比对；
//  3. 记录不存在、已撤销（revoked_at 非空）或已过期（expires_at <= now）一律 401。
//
// 副作用：一次数据库只读查询；校验通过把 agent_id 写入 context 供后续 handler 使用。
// 注意事项：与浏览器鉴权栈完全隔离——Agent 不走 Cookie、不校验 CSRF。
func (s *Server) requireAgent() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		// "Agent " is 6 chars (including the space); slicing [:7] would also
		// consume the first token character and never match.
		if len(h) <= 6 || h[:6] != "Agent " {
			fail(c, http.StatusUnauthorized, codeUnauthorized, "missing Agent token")
			return
		}
		plain := h[6:]
		digest := auth.HashRefreshToken(plain)
		var agentID string
		var revokedAt *time.Time
		var expiresAt time.Time
		err := s.db.Pool.QueryRow(c,
			`select agent_id, revoked_at, expires_at from agent_tokens where token_hash = $1`,
			digest).Scan(&agentID, &revokedAt, &expiresAt)
		if err != nil || revokedAt != nil || !expiresAt.After(time.Now()) {
			fail(c, http.StatusUnauthorized, codeUnauthorized, "Agent token invalid or expired")
			return
		}
		c.Set("agent_id", agentID)
		c.Next()
	}
}

// agentClaim 处理 POST /v1/agent/tasks/claim：领取一条任务并取得租约。
//
// 参数：c —— gin 上下文（已通过 requireAgent，含 agent_id）。返回值：无——写 JSON 响应。
// 响应：
//   - 200 {"task":{...}}：领到的任务（id/type/cluster_id/params/attempt_count/idempotency_key）；
//   - 200 {"task":null}：队列空，Agent 应退避后重试（不是错误）；
//   - 500：队列操作失败（详情只进日志）。
//
// 副作用：通过 task.Queue.Claim 把任务状态改为 RUNNING 并绑定本 Agent 租约。
// 注意事项：这里传入 task.DefaultLease（ADR-36 默认值）而非配置值——Agent 侧
//
//	续租也用同一个默认值，保证两端一致；如需配置化必须同时改两端。
func (s *Server) agentClaim(c *gin.Context) {
	agentID := c.GetString("agent_id")
	claimed, err := s.queue.Claim(c, agentID, task.DefaultLease)
	if err != nil {
		slogClaimError(err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to claim task")
		return
	}
	if claimed == nil {
		c.JSON(http.StatusOK, gin.H{"task": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"task": gin.H{
		"id":              claimed.ID,
		"type":            claimed.Type,
		"cluster_id":      claimed.ClusterID,
		"params":          string(claimed.Params),
		"attempt_count":   claimed.AttemptCount,
		"idempotency_key": claimed.IdempotencyKey,
	}})
}

// agentFinishReq 是 Agent 回报任务终态的请求体。
// 字段含义：
//   - TaskID：任务 UUID，binding:"required" 表示必填；必须与 URL 路径中的 :id 一致；
//   - Status：终态（SUCCEEDED/FAILED/CANCELED/DEAD_LETTER），必填，由 Queue.Finish 校验；
//   - ErrorCode：失败时的错误码（可空）；
//   - ErrorReason：失败详情（可空），写入 tasks.error_message。
//
// 副作用：无——纯请求体结构，由 gin 绑定填充。
type agentFinishReq struct {
	TaskID      string `json:"task_id" binding:"required"`
	Status      string `json:"status" binding:"required"`
	ErrorCode   string `json:"error_code"`
	ErrorReason string `json:"error_reason"`
}

// agentRenew 处理 POST /v1/agent/tasks/:id/renew：Agent 心跳续租。
//
// 参数：c —— gin 上下文（URL 参数 id = 任务 UUID；已鉴权的 agent_id）。返回值：无——写响应。
// 响应：200 {"status":"renewed"}；409 LEASE_LOST 表示租约已失（任务已被回收或完成），
//
//	Agent 必须停止执行，不能再产生副作用；500 表示队列操作失败。
//
// 副作用：成功时刷新 tasks.leased_until 与 last_progress_at（由 Queue.Renew 完成）。
// 注意事项：owner 由 context 中的 agent_id 提供，不接受请求体指定——防止 Agent 续别人的租约。
func (s *Server) agentRenew(c *gin.Context) {
	agentID := c.GetString("agent_id")
	ok, err := s.queue.Renew(c, c.Param("id"), agentID, task.DefaultLease)
	if err != nil {
		slogClaimError(err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to renew lease")
		return
	}
	if !ok {
		fail(c, http.StatusConflict, "LEASE_LOST", "lease lost or not owned by this Agent")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "renewed"})
}

// agentFinish 处理 POST /v1/agent/tasks/:id/finish：Agent 回报任务终态。
//
// 参数：c —— gin 上下文（URL 参数 id、已鉴权 agent_id、JSON 请求体 agentFinishReq）。
// 返回值：无——写响应。
//
// 校验顺序：
//  1. 绑定 JSON，task_id 与 status 必填；失败 → 400；
//  2. 请求体的 task_id 必须与 URL 路径 :id 一致，防止串改别的任务 → 400；
//  3. 调 Queue.Finish 写终态（owner 不匹配或任务已非 RUNNING → 409 LEASE_LOST）；
//  4. 队列错误 → 500（详情只进日志）。
//
// 副作用：通过 Queue.Finish 把任务推到终态并清除租约。
// 注意事项：与 agentRenew 一样，owner 取 context 的 agent_id，不可由请求体伪造。
func (s *Server) agentFinish(c *gin.Context) {
	agentID := c.GetString("agent_id")
	var req agentFinishReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, codeBadRequest, "task_id and status are required")
		return
	}
	if req.TaskID != c.Param("id") {
		fail(c, http.StatusBadRequest, codeBadRequest, "task_id does not match URL path")
		return
	}
	ok, err := s.queue.Finish(c, req.TaskID, agentID, req.Status, req.ErrorCode, req.ErrorReason)
	if err != nil {
		slogClaimError(err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to report task result")
		return
	}
	if !ok {
		fail(c, http.StatusConflict, "LEASE_LOST", "lease lost or not owned by this Agent")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "finished"})
}
