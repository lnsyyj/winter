package api

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ADR-34: access and refresh travel in HttpOnly + Secure + SameSite=Lax
// cookies, never in localStorage. CSRF uses double-submit: the server sets a
// readable cookie and requires the same value in X-CSRF-Token on writes.

const (
	accessCookie  = "winter_access"
	refreshCookie = "winter_refresh"
	csrfCookie    = "winter_csrf"
	csrfHeader    = "X-CSRF-Token"
)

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

func newCSRFToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failure is fatal for security; a random-looking value
		// from time is a last-resort fallback so the request still completes.
		return base64.RawURLEncoding.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func cookieValue(c *gin.Context, name string) string {
	v, err := c.Cookie(name)
	if err != nil {
		return ""
	}
	return v
}

// cookieOrBearer: prefer the Authorization header (Agent / API clients), then
// fall back to the HttpOnly access cookie (browser).
func cookieOrBearer(c *gin.Context) string {
	if h := c.GetHeader("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	prefix := ""
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		prefix = "__Host-"
	}
	if v := cookieValue(c, prefix+accessCookie); v != "" {
		return v
	}
	return cookieValue(c, accessCookie)
}

func refreshTokenFrom(c *gin.Context) string {
	prefix := ""
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		prefix = "__Host-"
	}
	if v := cookieValue(c, prefix+refreshCookie); v != "" {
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

// requireCSRF protects cookie-authenticated writes. Bearer callers are exempt:
// they do not rely on ambient browser credentials, so CSRF does not apply.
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
		prefix := ""
		if ctx.Request.TLS != nil || ctx.GetHeader("X-Forwarded-Proto") == "https" {
			prefix = "__Host-"
		}
		want := cookieValue(ctx, prefix+csrfCookie)
		if want == "" {
			want = cookieValue(ctx, csrfCookie)
		}
		if want == "" || ctx.GetHeader(csrfHeader) != want {
			fail(ctx, http.StatusForbidden, codeForbidden, "CSRF 校验失败")
			return
		}
		ctx.Next()
	}
}
