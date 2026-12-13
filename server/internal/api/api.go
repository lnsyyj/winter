package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lnsyyj/winter/server/internal/audit"
	"github.com/lnsyyj/winter/server/internal/auth"
	"github.com/lnsyyj/winter/server/internal/config"
	"github.com/lnsyyj/winter/server/internal/db"
	"github.com/lnsyyj/winter/server/internal/task"
)

type Server struct {
	cfg   *config.Config
	db    *db.DB
	audit *audit.Recorder
	queue *task.Queue
}

func New(cfg *config.Config, database *db.DB) *Server {
	return &Server{
		cfg:   cfg,
		db:    database,
		audit: audit.New(database.Audit),
		queue: task.NewWithPolicy(database.Pool, task.Policy{
			Lease:    cfg.TaskLease,
			MaxTries: cfg.TaskMaxTries,
			Backoffs: cfg.TaskBackoffs,
		}),
	}
}

// Router 组装路由。
// 对外由 Nginx 的 /api/ 反代到这里，proxy_pass 带尾斜杠已剥掉 /api 前缀，
// 所以这里挂的是 /v1/... 与 /healthz。
func (s *Server) Router() *gin.Engine {
	if s.cfg.Env == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), requestLog(), cors(s.cfg.Env))

	r.GET("/healthz", s.health)

	v1 := r.Group("/v1")
	{
		a := v1.Group("/auth")
		a.POST("/login", s.login)
		a.POST("/refresh", s.refresh)
		a.POST("/logout", s.logout)

		// Agent pull-mode: separate credential, outside the browser CSRF/auth stack.
		ag := v1.Group("/agent")
		ag.Use(s.requireAgent())
		{
			ag.POST("/tasks/claim", s.agentClaim)
			ag.POST("/tasks/:id/renew", s.agentRenew)
			ag.POST("/tasks/:id/finish", s.agentFinish)
		}

		// 以下都需要 access token
		priv := v1.Group("")
		priv.Use(s.requireAuth())
		priv.Use(requireCSRF())
		priv.Use(s.auditMutatingActions())
		{
			priv.GET("/me", s.me)

			priv.GET("/tasks", s.listTasks)
			priv.POST("/tasks", s.requireRole("operator"), s.createTask)
			priv.GET("/tasks/:id", s.getTask)

			priv.GET("/clusters", s.listClusters)
			priv.POST("/clusters", s.requireRole("operator"), s.createCluster)

			priv.GET("/system/queue", s.queueStats)
		}
	}
	return r
}

// ---------- 中间件 ----------

// requestLog emits one structured JSON line per request. trace_id is injected
// by auditMutatingActions during c.Next(), so read it afterwards.
func requestLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		trace, _ := c.Get("trace_id")
		traceID, _ := trace.(string)
		slog.Info("http request",
			"method", c.Request.Method,
			"path", c.FullPath(),
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"trace_id", traceID,
			"client_ip", c.ClientIP(),
		)
	}
}

// devOrigins are the only cross-origin callers we tolerate, and only in dev.
// Production is same-origin behind nginx and must never emit CORS headers.
var devOrigins = map[string]bool{
	"http://localhost:5173": true,
	"http://127.0.0.1:5173": true,
}

func cors(env string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if env != "prod" {
			// Exact match only: HasSuffix(":5173") would also allow evil.com:5173.
			if devOrigins[c.GetHeader("Origin")] {
				c.Header("Access-Control-Allow-Origin", c.GetHeader("Origin"))
				c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,Idempotency-Key,X-CSRF-Token")
				c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
				c.Header("Vary", "Origin")
			}
		}
		if env != "prod" && c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

type currentUser struct {
	ID       string
	Username string
	Role     string
	Ver      int
}

func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := cookieOrBearer(c)
		if token == "" {
			fail(c, http.StatusUnauthorized, codeUnauthorized, "missing access token")
			return
		}
		claims, err := auth.ParseAccessToken(s.cfg.JWTSecret, token)
		if err != nil {
			fail(c, http.StatusUnauthorized, codeUnauthorized, "token invalid or expired")
			return
		}

		// token_version 校验：改角色/踢人时 +1，旧 token 立刻失效（ADR-34）
		var ver int
		var disabled bool
		err = s.db.Pool.QueryRow(c, `select token_version, disabled from users where id = $1::uuid`, claims.Subject).
			Scan(&ver, &disabled)
		if err != nil || disabled || ver != claims.Ver {
			fail(c, http.StatusUnauthorized, codeUnauthorized, "session expired, please sign in again")
			return
		}

		c.Set("user", currentUser{ID: claims.Subject, Username: claims.Username, Role: claims.Role, Ver: claims.Ver})
		c.Next()
	}
}

func (s *Server) requireRole(min string) gin.HandlerFunc {
	rank := map[string]int{"viewer": 1, "operator": 2, "admin": 3}
	return func(c *gin.Context) {
		u := mustUser(c)
		if rank[u.Role] < rank[min] {
			fail(c, http.StatusForbidden, codeForbidden, "insufficient permission, requires "+min)
			return
		}
		c.Next()
	}
}

// auditMutatingActions：写操作先落 intent，失败即拒绝执行（fail-closed，ADR-29）
func (s *Server) auditMutatingActions() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			c.Next()
			return
		}

		u := mustUser(c)
		trace, err := s.audit.Intent(c, u.ID, u.Username,
			c.Request.Method+" "+c.FullPath(), c.Param("id"), nil)
		if err != nil {
			fail(c, http.StatusServiceUnavailable, codeUnavailable, "audit unavailable, operation rejected")
			return
		}
		c.Set("trace_id", trace)
		c.Next()

		status := "ok"
		if c.Writer.Status() >= 400 {
			status = "error"
		}
		// 用 Background：即使客户端断开也要把结果补上。
		// 不能再静默吞错：intent 是 fail-closed，result 写失败会留下
		// 「有意图无结果」的审计断链，必须打点让运维发现。
		if err := s.audit.Result(context.Background(), trace, status, map[string]any{
			"http_status": c.Writer.Status(),
		}); err != nil {
			slog.Error("failed to backfill audit result", "trace_id", trace, "status", status, "error", err)
		}
	}
}

func mustUser(c *gin.Context) currentUser {
	v, _ := c.Get("user")
	u, _ := v.(currentUser)
	return u
}
