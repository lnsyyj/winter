// Package api 的健康检查端点实现。
// /healthz 供 Nginx、systemd、运维探针使用：只检查数据库连通性，不鉴权。
package api

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

// health 处理 GET /healthz：检查业务库与审计库连通性，返回 JSON。
//
// 参数：c —— gin 上下文。返回值：无——直接写响应。
// 响应：正常 {"status":"ok","db":"ok"}（200）；数据库不可达时 503 SERVICE_UNAVAILABLE。
//
// 关键设计：连接错误可能包含主机/账号等敏感信息，只写日志、不返回给客户端——
//
//	客户端只需知道「数据库不可用」，细节由运维从日志排查。
//
// 副作用：一次只读数据库 Ping；不修改任何状态。
// 注意事项：本端点不鉴权（供探针使用），不要在其中暴露业务数据。
func (s *Server) health(c *gin.Context) {
	if err := s.db.Healthy(c); err != nil {
		// 连接错误可能带主机/账号信息，只进日志，不回给前端
		slog.Warn("health check: database unavailable", "error", err)
		fail(c, http.StatusServiceUnavailable, codeUnavailable, "database unavailable")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "db": "ok"})
}
