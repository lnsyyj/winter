// Package api 的会话 Cookie 与 CSRF 防护实现（ADR-34）。
// 设计：access/refresh 走 HttpOnly Cookie（浏览器 JS 不可读），CSRF 用双提交模式
// （服务端写一个可读 Cookie，写操作要求请求头带同值）；Bearer 客户端不适用 CSRF。
package api

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ADR-34 约定：access 与 refresh 通过 HttpOnly + Secure + SameSite=Lax Cookie 传递，
// 绝不进 localStorage；CSRF 用双提交：服务端设置一个可读 Cookie，
// 写操作要求 X-CSRF-Token 头携带相同值。
//
// 以下常量是 Cookie 名与请求头名，属于前后端契约：修改必须前后端同步，
// 且会导致既有会话失效——不要随意改名。
const (
	accessCookie  = "winter_access"  // access token Cookie（HttpOnly）
	refreshCookie = "winter_refresh" // refresh token Cookie（HttpOnly）
	csrfCookie    = "winter_csrf"    // CSRF 双提交 Cookie（非 HttpOnly，JS 可读）
	csrfHeader    = "X-CSRF-Token"   // 写操作携带 CSRF 值的请求头
)

// setAuthCookies 把会话写成 HttpOnly Cookie（ADR-34）。
//
// 参数：
//   - c：gin 上下文，用于 SetCookie 写响应头；
//   - access：已签发的 access token（JWT）；
//   - refresh：已签发的 refresh token 明文。
//
// 返回值：无——通过响应头 Set-Cookie 输出。
//
// 关键行为：
//   - prod 环境 Cookie 名加 __Host- 前缀，强制 Secure + Path=/ + 无 Domain，
//     防止子域注入会话 Cookie；dev 下不加前缀（HTTP 无法带 Secure）。
//   - access/refresh 的 MaxAge 分别取 cfg.AccessTTL / cfg.RefreshTTL 秒数。
//   - CSRF Cookie 保持 HttpOnly=false 供 JS 读取；已有值则复用（刷新 token 时
//     不能让页面持有的 CSRF 值突然失配），没有则生成新的。
//
// 副作用：写 3 个 Set-Cookie 响应头；不写数据库。
func (s *Server) setAuthCookies(c *gin.Context, access, refresh string) {
	secure := s.cfg.Env == "prod"
	prefix := ""
	if secure {
		prefix = "__Host-"
	}
	// Browser JS cannot read these two.
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(prefix+accessCookie, access, int(s.cfg.AccessTTL.Seconds()), "/", "", secure, true)
	c.SetCookie(prefix+refreshCookie, refresh, int(s.cfg.RefreshTTL.Seconds()), "/", "", secure, true)
	// CSRF token must be readable by JS (HttpOnly=false) but is useless to an
	// attacker on another origin because they cannot read the cookie.
	// Login generates a fresh one; refresh reuses the existing value so a
	// token held by the page does not suddenly stop matching.
	csrf := cookieValue(c, prefix+csrfCookie)
	if csrf == "" {
		csrf = cookieValue(c, csrfCookie)
	}
	if csrf == "" {
		csrf = newCSRFToken()
	}
	c.SetCookie(prefix+csrfCookie, csrf, int(s.cfg.RefreshTTL.Seconds()), "/", "", secure, false)
}

// clearAuthCookies 在登出时让所有会话 Cookie 过期（MaxAge=-1）。
//
// 参数：c —— gin 上下文。返回值：无——通过 Set-Cookie 输出。
// 关键行为：必须同时清除 access/refresh/CSRF 三个 Cookie——CSRF 虽非 HttpOnly，
//
//	但残留的旧值会造成双提交状态不一致。prod 下同样使用 __Host- 前缀。
//
// 副作用：写 3 个 Set-Cookie 响应头；不撤销数据库中的 refresh token
//
//	（撤销由 logout handler 单独处理）。
func (s *Server) clearAuthCookies(c *gin.Context) {
	secure := s.cfg.Env == "prod"
	prefix := ""
	if secure {
		prefix = "__Host-"
	}
	for _, name := range []string{accessCookie, refreshCookie, csrfCookie} {
		c.SetCookie(prefix+name, "", -1, "/", "", secure, name != csrfCookie)
	}
}

// newCSRFToken 生成 256 位随机值作为双提交 CSRF token（base64url 编码）。
//
// 参数：无。返回值：URL 安全的 token 字符串。
// 关键行为：优先用 crypto/rand；仅当系统熵源故障时才退化为时间戳编码——
//
//	这是最后的兜底，保证请求不中断，但安全性会降低，运维应关注此类事件。
//
// 副作用：读取系统随机源；无其他副作用。
func newCSRFToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failure is fatal for security; a random-looking value
		// from time is a last-resort fallback so the request still completes.
		return base64.RawURLEncoding.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// cookieValue 按名字读取请求中的 Cookie。
//
// 参数：
//   - c：gin 上下文；
//   - name：Cookie 全名（调用方负责拼接 __Host- 前缀，如需）。
//
// 返回值：Cookie 值；不存在或读取出错时返回 ""（不区分两者）。
// 副作用：无——纯读取。
// 注意事项：调用方需同时尝试带前缀与不带前缀的名字以兼容 dev/prod；
//
//	本函数不根据传输头推断前缀，因为 TLS 可能在上游终结。
func cookieValue(c *gin.Context, name string) string {
	v, err := c.Cookie(name)
	if err != nil {
		return ""
	}
	return v
}

// cookieOrBearer 按优先级提取 access token：先 Authorization: Bearer，
// 再 __Host- 前缀 Cookie，最后普通 Cookie。
//
// 参数：c —— gin 上下文。返回值：token 字符串；都没有时返回 ""。
// 副作用：无——纯读取请求头与 Cookie。
// 注意事项：Bearer 优先使 Agent / API 客户端无需浏览器 Cookie；
//
//	兼容读取两种 Cookie 名，不依赖 TLS/代理头判断环境（健康检查与测试可能绕过 Nginx）。
func cookieOrBearer(c *gin.Context) string {
	if h := c.GetHeader("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	// Try both names: the server sets __Host- in prod, but reading must not
	// depend on TLS/proxy headers (direct health checks and tests bypass nginx).
	if v := cookieValue(c, "__Host-"+accessCookie); v != "" {
		return v
	}
	return cookieValue(c, accessCookie)
}

// refreshTokenFrom 提取 refresh token：优先 HttpOnly Cookie（浏览器），
// 找不到再读 JSON body 的 refresh_token 字段（非浏览器旧客户端）。
//
// 参数：c —— gin 上下文。返回值：refresh token 字符串；都没有时返回 ""。
// 副作用：会尝试绑定 JSON body（ShouldBindJSON），其错误被刻意忽略——
//
//	因为仅有 Cookie 的请求本就无 body，这是正常的无副作用失败。
//
// 注意事项：与 cookieOrBearer 一样不根据传输头推断 Cookie 名，兼容两种前缀。
func refreshTokenFrom(c *gin.Context) string {
	// Same dual-name lookup as cookieOrBearer; never infer cookie name from
	// transport headers (TLS may be terminated upstream).
	if v := cookieValue(c, "__Host-"+refreshCookie); v != "" {
		return v
	}
	if v := cookieValue(c, refreshCookie); v != "" {
		return v
	}
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = c.ShouldBindJSON(&req) // optional: body is the legacy client path
	return req.RefreshToken
}

// requireCSRF 返回双提交 CSRF 防护中间件，仅保护基于 Cookie 的写请求。
//
// 参数：无。返回值：gin.HandlerFunc，注册在 requireAuth 之后。
//
// 放行条件（任一满足即 c.Next()）：
//   - GET/HEAD/OPTIONS：不修改状态，无需 CSRF；
//   - 请求带 Authorization 头：Bearer 客户端不依赖浏览器环境凭据，CSRF 不适用。
//
// 校验逻辑：从 Cookie 读 CSRF 值（兼容 __Host- 前缀），要求 X-CSRF-Token 头与之
//
//	完全相等；缺失或不等 → 403 FORBIDDEN 并中止，后续 handler 不执行。
//
// 副作用：失败时写 403 响应；成功时不改 context 或响应。
// 注意事项：CSRF Cookie 非 HttpOnly 是双提交的必要条件（JS 要能读到并放进头）。
func requireCSRF() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// Double-submit is only needed for state-changing requests; GET/HEAD/OPTIONS
		// cannot mutate state and must work with just the ambient cookie.
		switch ctx.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			ctx.Next()
			return
		}
		// Bearer callers (Agent / API clients) are not browser-credential based.
		if ctx.GetHeader("Authorization") != "" {
			ctx.Next()
			return
		}
		want := cookieValue(ctx, "__Host-"+csrfCookie)
		if want == "" {
			want = cookieValue(ctx, csrfCookie)
		}
		if want == "" || ctx.GetHeader(csrfHeader) != want {
			fail(ctx, http.StatusForbidden, codeForbidden, "CSRF validation failed")
			return
		}
		ctx.Next()
	}
}
