// Package api 是管理面对外的 HTTP 层：路由、鉴权中间件与 REST 处理函数。
//
// 对外由 Nginx 把 /api/ 反代到本进程（proxy_pass 带尾斜杠，剥掉 /api 前缀），
// 因此这里的路径是 /v1/... 与 /healthz。
// 本文件定义统一错误响应体与两个辅助函数（写错误、读 trace_id）。
package api

import "github.com/gin-gonic/gin"

// APIError 是《API 与数据模型设计》§1 约定的统一错误响应体。
//
// 字段含义：
//   - Code：业务码（如 UNAUTHORIZED），与 HTTP 状态码分离，便于前端按语义处理；
//   - Message：英文错误描述（遵守 §4.1 日志/错误英文规则）；
//   - TraceID：审计链 ID，让调用方能反查审计记录；omitempty 表示无则不输出；
//   - Details：可选的附加信息（如字段校验错误），omitempty 同上。
//
// 副作用：无——纯数据结构，由 gin 序列化为 JSON。
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	TraceID string `json:"trace_id,omitempty"`
	Details any    `json:"details,omitempty"`
}

const (
	codeBadRequest   = "BAD_REQUEST"
	codeUnauthorized = "UNAUTHORIZED"
	codeForbidden    = "FORBIDDEN"
	codeNotFound     = "NOT_FOUND"
	codeInternal     = "INTERNAL_ERROR"
	codeUnavailable  = "SERVICE_UNAVAILABLE"
)

// fail 中止请求并返回统一格式的 APIError JSON 响应。
//
// 参数：
//   - c：gin 上下文；
//   - status：HTTP 状态码（如 401、403、503）；
//   - code：业务码常量（本文件顶部的 code* 常量）；
//   - message：英文错误描述。
//
// 返回值：无——响应直接写入 c；调用方通常在 fail 后立即 return。
// 关键副作用：调用 c.AbortWithStatusJSON 中止后续 handler 链并写响应；
//
//	若 context 中存在 trace_id（审计中间件写入），自动带上以便串联审计链。
//
// 注意事项：message 必须是英文且不含敏感信息（见 §4.1）——它会暴露给客户端。
func fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, APIError{
		Code:    code,
		Message: message,
		TraceID: traceID(c),
	})
}

// traceID 取审计中间件写入的值；未落 intent 的请求（如登录失败）为空。
// traceID 从 gin.Context 中读取审计中间件写入的 trace_id。
// 参数：c —— 当前请求上下文。返回值：trace_id 字符串；不存在时返回 ""。
// 副作用：无——纯读取。
// 注意事项：未经过 auditMutatingActions 的读请求没有 trace_id，属正常情况。
func traceID(c *gin.Context) string {
	v, _ := c.Get("trace_id")
	s, _ := v.(string)
	return s
}
