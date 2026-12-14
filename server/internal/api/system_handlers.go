// Package api 的系统运维类端点与日志辅助函数。
package api

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

// slogError 以统一格式记录一条 error 级日志（message + error 字段）。
// 参数：message —— 英文日志消息（遵守 §4.1）；err —— 原始错误对象。
// 返回值：无。副作用：输出一条结构化日志；不修改 err 或上下文。
// 注意事项：调用方应保证 message 不含敏感信息，错误对象若含凭据需先脱敏。
func slogError(message string, err error) {
	slog.Error(message, "error", err)
}

// queueStats 处理 GET /v1/system/queue，返回队列深度快照（ADR-36 §5 要求自建该指标，
// 测试用例 TC-40 用它验收）。
//
// 参数：c —— gin 上下文（已经过鉴权中间件）。返回值：无——直接写 JSON 响应。
// 响应：200 + QueueStats（pending/oldest/running/dead_letter）；
//
//	查询失败时 500 INTERNAL_ERROR，错误详情只进日志。
//
// 副作用：只读查询 tasks 表，不修改数据。
// 注意事项：需 requireAuth 保护；聚合查询全表，仅用于看板/验收轮询。
func (s *Server) queueStats(c *gin.Context) {
	stats, err := s.queue.Stats(c)
	if err != nil {
		slog.Error("failed to read queue stats", "error", err)
		fail(c, http.StatusInternalServerError, codeInternal, "failed to read queue stats")
		return
	}
	c.JSON(http.StatusOK, stats)
}
