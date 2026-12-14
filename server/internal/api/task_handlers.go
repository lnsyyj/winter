// Package api 的任务端点：提交（异步工单）、分页列表、详情。
// 核心原则：变更只落任务、不直接改资源；所有写操作经 submitTask 幂等提交。
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/lnsyyj/winter/server/internal/task"
)

// validationError 区分「调用方传错」（400）与「系统故障」（500），
// 让 taskSubmitError 能给出正确的 HTTP 状态。
// 字段：message —— 英文校验失败原因，直接返回给客户端。
type validationError struct{ message string }

// Error 实现 error 接口，返回校验失败消息。
// 参数：无（方法接收者 e）。返回值：message 字符串。副作用：无。
func (e *validationError) Error() string { return e.message }

// createTaskReq 是参数化任务提交请求体。
// 字段：Type 必填且须在 task.AllowedTypes 白名单；ClusterID 可空但须为合法 UUID；
//
//	Params 为任意 JSON 对象（透传给 Agent）；IdempotencyKey 可空（为空时按
//	Idempotency-Key 头或业务参数自动生成）。
type createTaskReq struct {
	Type           string         `json:"type" binding:"required"`
	ClusterID      string         `json:"cluster_id"`
	Params         map[string]any `json:"params"`
	IdempotencyKey string         `json:"idempotency_key"`
}

// taskListItem 是任务列表接口返回的单条摘要（不含 params 与租约详情）。
// 时间字段 StartedAt/FinishedAt 为指针：NULL 表示尚未开始/尚未结束，
// 前端据此显示进度而非伪造时间。
type taskListItem struct {
	ID           string     `json:"id"`
	Type         string     `json:"type"`
	ClusterID    string     `json:"cluster_id"`
	Status       string     `json:"status"`
	AttemptCount int        `json:"attempt_count"`
	ErrorCode    string     `json:"error_code,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	StartedAt    *time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}

// taskDetail 是任务详情接口的返回结构，含参数原文与租约信息供排障直接看 tasks 表事实。
// 字段：Params 为原始 JSON（json.RawMessage，不解析以保留原文）；LeaseOwner 显示
//
//	当前持有租约的 Agent；NextRetryAt 为下次可重试时间；其余字段同 taskListItem。
type taskDetail struct {
	ID           string          `json:"id"`
	Type         string          `json:"type"`
	ClusterID    string          `json:"cluster_id"`
	Params       json.RawMessage `json:"params"`
	Status       string          `json:"status"`
	AttemptCount int             `json:"attempt_count"`
	ErrorCode    string          `json:"error_code,omitempty"`
	ErrorMessage string          `json:"error_message,omitempty"`
	LeaseOwner   string          `json:"lease_owner,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	StartedAt    *time.Time      `json:"started_at"`
	FinishedAt   *time.Time      `json:"finished_at"`
	NextRetryAt  time.Time       `json:"next_retry_at"`
}

// submitTask 是「变更只落任务、不直接改资源」的唯一入口（ADR-36）。
//
// 参数：
//   - c：gin 上下文（提供 mustUser 取当前用户、读 Idempotency-Key 头）；
//   - spec：任务提交请求（类型、集群、参数、可选幂等键）。
//
// 返回值（四元组）：
//   - task_id：新工单 UUID 字符串；
//   - status：初始状态（通常为 "PENDING"）；
//   - replayed：true 表示幂等命中——返回的是首次创建的工单，而非新建；
//   - error：校验失败（*validationError → 400）或系统故障（→ 500）。
//
// 幂等键优先级：请求显式 IdempotencyKey > Idempotency-Key 请求头 >
//
//	task.IdempotencyKey(clusterID, type, params) 自动生成。同一请求重放不会开出第二张工单。
//
// 关键副作用：INSERT tasks 一行，status=PENDING、next_retry_at=now、created_by=当前用户；
//
//	`on conflict (idempotency_key) do nothing` 保证幂等，冲突时查出既有工单返回。
//
// 注意事项：Type 必须先过 task.ValidateType 白名单；ClusterID 若提供必须合法 UUID。
func (s *Server) submitTask(c *gin.Context, spec createTaskReq) (string, string, bool, error) {
	if err := task.ValidateType(spec.Type); err != nil {
		return "", "", false, &validationError{err.Error()}
	}
	if spec.ClusterID != "" {
		if _, err := uuid.Parse(spec.ClusterID); err != nil {
			return "", "", false, &validationError{"cluster_id is not a valid UUID"}
		}
	}

	key := spec.IdempotencyKey
	if key == "" {
		key = c.GetHeader("Idempotency-Key")
	}
	if key == "" {
		key = task.IdempotencyKey(spec.ClusterID, spec.Type, spec.Params)
	}

	params := []byte("{}")
	if spec.Params != nil {
		b, err := json.Marshal(spec.Params)
		if err != nil {
			return "", "", false, fmt.Errorf("marshal task params: %w", err)
		}
		params = b
	}

	u := mustUser(c)
	var id, status string
	err := s.db.Pool.QueryRow(c, `
		insert into tasks (cluster_id, type, params, status, idempotency_key, created_by, next_retry_at)
		values (nullif($1, '')::uuid, $2, $3::jsonb, 'PENDING', $4, nullif($5, '')::uuid, now())
		on conflict (idempotency_key) do nothing
		returning id::text, status`,
		spec.ClusterID, spec.Type, params, key, u.ID).Scan(&id, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		// 冲突即重放：返回首次创建的那张工单，而不是报错或新建。
		err = s.db.Pool.QueryRow(c,
			`select id::text, status from tasks where idempotency_key = $1`, key).Scan(&id, &status)
		if err != nil {
			return "", "", false, fmt.Errorf("query existing task: %w", err)
		}
		return id, status, true, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("insert task: %w", err)
	}
	return id, status, false, nil
}

// taskSubmitError 把 submitTask 的错误映射为 HTTP 响应。
//
// 参数：
//   - c：gin 上下文；
//   - err：submitTask 返回的错误；若为 *validationError（调用方传错）→ 400 BAD_REQUEST，
//     其他（系统故障）→ 500 INTERNAL_ERROR，详情只进日志。
//
// 返回值：无——直接写响应。副作用：失败时输出一条 error 日志并中止请求。
func taskSubmitError(c *gin.Context, err error) {
	var ve *validationError
	if errors.As(err, &ve) {
		fail(c, http.StatusBadRequest, codeBadRequest, ve.message)
		return
	}
	slog.Error("failed to submit task", "error", err)
	fail(c, http.StatusInternalServerError, codeInternal, "failed to submit task")
}

// createTask 处理 POST /v1/tasks：参数化任务提交（变更类接口一律 202 + task_id）。
//
// 参数：c —— gin 上下文，JSON 请求体为 createTaskReq。返回值：无——写响应。
// 流程：绑定请求体（type 必填、params 须为 JSON 对象）→ submitTask →
//
//	成功返回 202 {task_id,status}，幂等重放时响应头带 Idempotency-Replayed: true。
//
// 副作用：经 submitTask 写 tasks 表；审计由中间件负责。
// 注意事项：202 表示工单已受理、尚未执行；前端必须按 task_id 轮询，不假设立即生效。
func (s *Server) createTask(c *gin.Context) {
	var req createTaskReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, codeBadRequest, "type is required and params must be a JSON object")
		return
	}
	id, status, replayed, err := s.submitTask(c, req)
	if err != nil {
		taskSubmitError(c, err)
		return
	}
	if replayed {
		c.Header("Idempotency-Replayed", "true")
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": id, "status": status})
}

// listTasks 处理 GET /v1/tasks：分页返回任务列表，可按 status/cluster_id 筛选。
//
// 参数：c —— gin 上下文；query 参数 page/size、status、cluster_id。
// 返回值：无——写 JSON {items,total,page,size}。
//
// 校验：status 必须是 task.ValidStatuses 中的合法值（非法 → 400）；
//
//	cluster_id 若提供必须是合法 UUID（非法 → 400）。
//
// 关键实现：用 buildFilter 生成**动态** WHERE（而非 `($1=” or status=$1)`），
//
//	让提供过滤时规划器能走 tasks_cluster_idx / 部分状态索引；所有值仍参数化绑定。
//	limit/offset 占位符从 len(args)+1 开始，与过滤参数不冲突。
//	items 初始化为空切片，保证空列表输出 []。
//
// 副作用：两次只读查询，不修改数据。错误详情只进日志。
func (s *Server) listTasks(c *gin.Context) {
	p := s.parsePagination(c)
	status := c.Query("status")
	clusterID := c.Query("cluster_id")
	if status != "" && !task.IsValidStatus(status) {
		fail(c, http.StatusBadRequest, codeBadRequest, "status is not a valid task status")
		return
	}
	if clusterID != "" {
		if _, err := uuid.Parse(clusterID); err != nil {
			fail(c, http.StatusBadRequest, codeBadRequest, "cluster_id is not a valid UUID")
			return
		}
	}

	// Build the WHERE clause dynamically. A catch-all `($1='' or status=$1)`
	// prevents the planner from using indexes; appending predicates only when a
	// filter is present lets it use tasks_cluster_idx / partial status indexes.
	// All values stay parameterized — no user text is concatenated.
	where, args := buildFilter([]filterValue{
		{column: "status", value: status},
		{column: "cluster_id", value: clusterID, cast: "::uuid"},
	})

	var total int
	if err := s.db.Pool.QueryRow(c,
		`select count(*) from tasks `+where, args...).Scan(&total); err != nil {
		slog.Error("failed to count tasks", "error", err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to query tasks")
		return
	}

	limitArg := "$" + strconv.Itoa(len(args)+1)
	offsetArg := "$" + strconv.Itoa(len(args)+2)
	rows, err := s.db.Pool.Query(c, `
		select id::text, type, coalesce(cluster_id::text, ''), status, attempt_count,
		       coalesce(error_code, ''), created_at, started_at, finished_at
		  from tasks `+where+`
		 order by created_at desc
		 limit `+limitArg+` offset `+offsetArg,
		append(args, p.Size, p.Offset)...)
	if err != nil {
		slog.Error("failed to query tasks", "error", err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to query tasks")
		return
	}
	defer rows.Close()

	items := make([]taskListItem, 0)
	for rows.Next() {
		var it taskListItem
		var started, finished pgtype.Timestamptz
		if err := rows.Scan(&it.ID, &it.Type, &it.ClusterID, &it.Status,
			&it.AttemptCount, &it.ErrorCode, &it.CreatedAt, &started, &finished); err != nil {
			slog.Error("failed to scan task row", "error", err)
			fail(c, http.StatusInternalServerError, codeInternal, "failed to query tasks")
			return
		}
		it.StartedAt = timestamptzPtr(started)
		it.FinishedAt = timestamptzPtr(finished)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		slog.Error("failed to iterate task rows", "error", err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to query tasks")
		return
	}
	c.JSON(http.StatusOK, pageResult(items, total, p))
}

// getTask 处理 GET /v1/tasks/:id：返回任务详情（含参数原文与租约信息）。
//
// 参数：c —— gin 上下文，URL 参数 id 为任务 UUID。返回值：无——写响应。
// 响应：200 + taskDetail；id 非法 → 400；任务不存在 → 404；查询失败 → 500（详情只进日志）。
//
// 实现：单条 QueryRow 查 tasks 表；params::text 存进 json.RawMessage 保留原文；
//
//	started_at/finished_at 用 pgtype.Timestamptz 接收后经 timestamptzPtr 转指针，
//	NULL 时输出 null 而非零值时间。
//
// 副作用：只读查询，不修改数据。
func (s *Server) getTask(c *gin.Context) {
	id := c.Param("id")
	if _, err := uuid.Parse(id); err != nil {
		fail(c, http.StatusBadRequest, codeBadRequest, "task id is not a valid UUID")
		return
	}

	var it taskDetail
	var params []byte
	var started, finished pgtype.Timestamptz
	err := s.db.Pool.QueryRow(c, `
		select id::text, type, coalesce(cluster_id::text, ''), params::text, status,
		       attempt_count, coalesce(error_code, ''), coalesce(error_message, ''),
		       coalesce(lease_owner, ''), created_at, started_at, finished_at, next_retry_at
		  from tasks where id = $1::uuid`, id).Scan(
		&it.ID, &it.Type, &it.ClusterID, &params, &it.Status, &it.AttemptCount,
		&it.ErrorCode, &it.ErrorMessage, &it.LeaseOwner,
		&it.CreatedAt, &started, &finished, &it.NextRetryAt)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, http.StatusNotFound, codeNotFound, "task not found")
		return
	}
	if err != nil {
		slog.Error("failed to query task detail", "error", err, "task_id", id)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to query tasks")
		return
	}
	it.Params = json.RawMessage(params)
	it.StartedAt = timestamptzPtr(started)
	it.FinishedAt = timestamptzPtr(finished)
	c.JSON(http.StatusOK, it)
}

// timestamptzPtr 把 pgtype.Timestamptz 转换为 *time.Time（UTC）。
//
// 参数：v —— pgx 的 timestamptz 值（Valid=false 表示数据库 NULL）。
// 返回值：NULL → nil；否则返回指向 UTC 时间的指针（转成 UTC 保证前后端时区一致）。
// 副作用：无——纯转换。
// 注意事项：返回的是局部变量地址，每次调用生成独立指针，调用方可安全持有。
func timestamptzPtr(v pgtype.Timestamptz) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time.UTC()
	return &t
}
