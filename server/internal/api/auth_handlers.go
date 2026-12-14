// Package api 的会话端点实现：登录、刷新、登出、当前用户（ADR-34）。
// 这些端点公开或在鉴权保护下运行，负责令牌签发、Cookie 写入与 refresh token 撤销。
package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lnsyyj/winter/server/internal/auth"
)

// loginReq 是登录请求体；username/password 均必填（binding:"required"）。
// 副作用：无——纯请求体结构，由 gin 绑定填充。
type loginReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// login 处理 POST /v1/auth/login：校验用户名口令，签发 access + refresh 令牌。
//
// 参数：c —— gin 上下文，JSON 请求体为 loginReq。返回值：无——写响应。
//
// 流程：
//  1. 绑定请求体，缺字段 → 400；
//  2. 查 users 表取 password_hash/role/token_version/disabled；
//  3. 用 auth.CheckPassword 校验 bcrypt 哈希；用户不存在、被禁用、口令错
//     统一返回 401 "invalid username or password"——不区分以避免用户名枚举；
//  4. 签发 access JWT（含当前 token_version），生成 refresh 明文+哈希，
//     把哈希与过期时间写入 refresh_tokens 表；
//  5. setAuthCookies 写 HttpOnly Cookie，同时在 JSON body 返回 token
//     （供非浏览器客户端使用）。
//
// 关键副作用：写 refresh_tokens 表一行；写 3 个 Set-Cookie 响应头。
// 注意事项：口令 never 落日志或响应；refresh 明文只返回一次，库里只存哈希。
func (s *Server) login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, codeBadRequest, "username and password are required")
		return
	}

	var (
		id, hash, role string
		ver            int
		disabled       bool
	)
	err := s.db.Pool.QueryRow(c,
		`select id::text, password_hash, role, token_version, disabled from users where username = $1`,
		req.Username).Scan(&id, &hash, &role, &ver, &disabled)
	if err != nil || disabled || !auth.CheckPassword(hash, req.Password) {
		// 不区分「用户不存在」与「口令错」，避免枚举
		fail(c, http.StatusUnauthorized, codeUnauthorized, "invalid username or password")
		return
	}

	access, err := auth.NewAccessToken(s.cfg.JWTSecret, s.cfg.AccessTTL, s.cfg.JWTClockSkew, id, req.Username, role, ver)
	if err != nil {
		fail(c, http.StatusInternalServerError, codeInternal, "failed to sign access token")
		return
	}

	plain, digest, err := auth.NewRefreshToken()
	if err != nil {
		fail(c, http.StatusInternalServerError, codeInternal, "failed to generate refresh token")
		return
	}
	expires := time.Now().Add(s.cfg.RefreshTTL)
	if _, err := s.db.Pool.Exec(c,
		`insert into refresh_tokens (user_id, token_hash, expires_at) values ($1::uuid, $2, $3)`,
		id, digest, expires); err != nil {
		fail(c, http.StatusInternalServerError, codeInternal, "failed to store refresh token")
		return
	}

	// ADR-34: set HttpOnly cookies; JSON body is kept for non-browser clients.
	s.setAuthCookies(c, access, plain)
	c.JSON(http.StatusOK, gin.H{
		"access_token":  access,
		"refresh_token": plain,
		"token_type":    "Bearer",
		"expires_in":    int(s.cfg.AccessTTL.Seconds()),
		"user":          gin.H{"id": id, "username": req.Username, "role": role},
	})
}

// refresh 处理 POST /v1/auth/refresh：用有效 refresh token 换发新的 access token。
//
// 参数：c —— gin 上下文；refresh token 从 Cookie 或 JSON body 读取（refreshTokenFrom）。
// 返回值：无——写响应。
//
// 流程：
//  1. 取不到 refresh token → 401；
//  2. SHA-256 哈希后查 refresh_tokens JOIN users，要求未撤销、未过期、用户未禁用；
//  3. 用查到的用户最新 token_version 签发新 access JWT；
//  4. setAuthCookies 重设 Cookie——只轮换 access，沿用传入的 refresh 值，
//     保证页面持有的 CSRF 值不会突然失配（__Host- Cookie 也得以保留）。
//
// 副作用：无数据库写入（不轮换 refresh token）；写 Set-Cookie 响应头。
// 注意事项：refresh token 不轮换是新刻意设计——降低复杂度；如需轮换须同时更新
//
//	数据库行、Cookie 与 CSRF 值，否则会造成会话中断。
func (s *Server) refresh(c *gin.Context) {
	refreshToken := refreshTokenFrom(c)
	if refreshToken == "" {
		fail(c, http.StatusUnauthorized, codeUnauthorized, "missing refresh token")
		return
	}
	digest := auth.HashRefreshToken(refreshToken)

	var (
		id, username, role string
		ver                int
	)
	err := s.db.Pool.QueryRow(c, `
		select u.id::text, u.username, u.role, u.token_version
		from refresh_tokens rt
		join users u on u.id = rt.user_id
		where rt.token_hash = $1 and rt.revoked_at is null and rt.expires_at > now() and u.disabled = false`,
		digest).Scan(&id, &username, &role, &ver)
	if err != nil {
		fail(c, http.StatusUnauthorized, codeUnauthorized, "refresh token invalid or expired")
		return
	}

	access, err := auth.NewAccessToken(s.cfg.JWTSecret, s.cfg.AccessTTL, s.cfg.JWTClockSkew, id, username, role, ver)
	if err != nil {
		fail(c, http.StatusInternalServerError, codeInternal, "failed to sign access token")
		return
	}
	// Refresh rotates only the access token; keep the existing refresh cookie.
	// Re-set it below from the incoming value so __Host- cookies survive.
	s.setAuthCookies(c, access, refreshToken)
	c.JSON(http.StatusOK, gin.H{
		"access_token": access,
		"token_type":   "Bearer",
		"expires_in":   int(s.cfg.AccessTTL.Seconds()),
	})
}

// logout 处理 POST /v1/auth/logout：撤销 refresh token 并清除会话 Cookie。
//
// 参数：c —— gin 上下文；refresh token 从 Cookie/body 读取。返回值：无——写响应。
//
// 流程：
//  1. 取不到 refresh token → 直接清 Cookie 并返回 200（幂等，客户端可重复登出）；
//  2. 取到则把对应 refresh_tokens 行的 revoked_at 设为 now()（仅撤销当前会话）；
//  3. clearAuthCookies 清除 access/refresh/CSRF 三个 Cookie。
//
// 关键副作用：写 refresh_tokens.revoked_at；写 Set-Cookie 过期头。
// 注意事项：不递增 users.token_version——那是「踢所有会话」的操作，
//
//	登出只影响当前 refresh token；但已签发的 access JWT 在过期前仍有效（短命，默认 15m）。
func (s *Server) logout(c *gin.Context) {
	refreshToken := refreshTokenFrom(c)
	if refreshToken == "" {
		s.clearAuthCookies(c)
		c.JSON(http.StatusOK, gin.H{"status": "logged_out"})
		return
	}
	if _, err := s.db.Pool.Exec(c,
		`update refresh_tokens set revoked_at = now() where token_hash = $1 and revoked_at is null`,
		auth.HashRefreshToken(refreshToken)); err != nil {
		fail(c, http.StatusInternalServerError, codeInternal, "logout failed")
		return
	}
	s.clearAuthCookies(c)
	c.JSON(http.StatusOK, gin.H{"status": "logged_out"})
}

// me 处理 GET /v1/me：返回当前登录用户的身份信息。
//
// 参数：c —— gin 上下文（已经过 requireAuth，context 中有 currentUser）。
// 返回值：无——写 JSON 响应 {id, username, role}。
// 副作用：无——纯读取 context，不查库。
// 注意事项：本端点用于前端启动时确认会话有效；不返回 token 或敏感字段。
func (s *Server) me(c *gin.Context) {
	u := mustUser(c)
	c.JSON(http.StatusOK, gin.H{"id": u.ID, "username": u.Username, "role": u.Role})
}
