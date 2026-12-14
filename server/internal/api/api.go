// Package api 是管理面对外的 HTTP 层：路由装配、鉴权中间件与 REST handler。
//
// 职责与位置：由 server/main.go 调用 New 构造，Router 返回的 gin.Engine 挂到 http.Server；
// 依赖 config（配置）、db（连接池）、audit（两段式审计）、task（队列）、auth（令牌）。
//
// 边界约定：对外路径是 /v1/... 与 /healthz——Nginx 把 /api/ 反代过来并剥掉前缀，
// 因此本包不感知 /api 前缀。前端不直连本服务，一律经 Nginx 反代。
//
// 鉴权分层：/auth/* 公开；/agent/* 用独立 Agent 凭据（在浏览器 CSRF/auth 栈之外）；
// 其余 /v1/* 需 access token + CSRF 校验，写操作额外先落审计 intent（fail-closed）。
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

// Server 是 HTTP 层的唯一状态容器，持有配置、数据库句柄、审计记录器与任务队列。
// 并发安全：所有字段只读引用，可被 gin 的多个 handler goroutine 共享；无需加锁。
// 副作用：本身不启动监听，由 main.go 把 Router() 交给 http.Server。
type Server struct {
	cfg   *config.Config  // 已解析并校验的运行时配置
	db    *db.DB          // 业务库与审计库连接池
	audit *audit.Recorder // 审计记录器
	queue *task.Queue     // 任务队列操作封装
}

// New 用配置与数据库句柄构造 Server 及其依赖组件。
//
// 参数：
//   - cfg：config.Load 的返回值；任务队列策略从其中的 Task* 字段读取。
//   - database：db.Open 的返回值；其 Audit 池用于审计，Pool 用于任务队列。
//
// 返回值：*Server，可直接调用 Router 装配路由。
// 副作用：仅构造对象、不建连、不写库；audit.New 与 task.NewWithPolicy 都只是赋值引用。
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

// Router 组装全部路由与中间件，返回可直接交给 http.Server 的 gin.Engine。
//
// 对外由 Nginx 的 /api/ 反代到这里，proxy_pass 带尾斜杠已剥掉 /api 前缀，
// 所以这里挂的是 /v1/... 与 /healthz。
//
// 返回值：*gin.Engine——已完成路由注册；调用方不得再次修改其路由。
// 副作用：prod 环境下调用 gin.SetMode(ReleaseMode)（全局副作用，进程内只需一次）。
//
// 中间件分层（由外到内）：
//   - 全局：Recovery（panic 兜底）+ requestLog（结构化访问日志）+ cors（仅 dev）。
//   - /agent/*：requireAgent——独立凭据，不走浏览器 Cookie/CSRF 栈。
//   - 其余 /v1/*：requireAuth（JWT + token_version）→ requireCSRF（双提交）→
//     auditMutatingActions（写操作先落 intent）；部分端点再叠加 requireRole。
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

// requestLog 返回一个 gin 中间件，为每个请求输出一条结构化访问日志。
//
// 参数：无。返回值：gin.HandlerFunc，可在 Router 中通过 r.Use 注册。
//
// 关键实现：先记录 start 时间，再 c.Next() 执行后续 handler，结束后读 trace_id——
// 该值由内层的 auditMutatingActions 在 c.Next() 期间写入 context，所以必须在之后读取，
// 否则永远拿到空值。
// 日志字段：method / path（路由模板而非真实路径，避免基数爆炸）/ status /
// duration_ms / trace_id / client_ip。
//
// 副作用：输出一条 slog.Info 日志；不修改响应。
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

// devOrigins 是 dev 环境下唯一允许的跨域来源（Vite 开发服务器），精确匹配。
// 生产环境同源部署在 Nginx 之后，绝不输出 CORS 头——这是安全边界。
// 并发安全：只读 map，初始化后不修改。
var devOrigins = map[string]bool{
	"http://localhost:5173": true,
	"http://127.0.0.1:5173": true,
}

// cors 返回 CORS 中间件：仅在非 prod 环境对精确匹配的 dev 来源放行。
//
// 参数：env —— 运行环境名（cfg.Env）；prod 时完全不设置 CORS 头。
// 返回值：gin.HandlerFunc。
//
// 关键实现：用 devOrigins 做精确匹配（而非 HasSuffix(":5173")——后者会误放
// evil.com:5173）；dev 下对 OPTIONS 预检直接回 204 并中止。
// 副作用：在 dev 且来源匹配时写 Access-Control-* 与 Vary 响应头；不修改业务数据。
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

// currentUser 是鉴权成功后写入 gin.Context 的用户身份快照，供下游 handler 读取。
// 字段来自 JWT 声明（经数据库 token_version 校验）：
//   - ID：用户 UUID；Username：用户名；Role：角色；Ver：token_version。
//
// 副作用：无——纯数据载体。
type currentUser struct {
	ID       string
	Username string
	Role     string
	Ver      int
}

// requireAuth 返回鉴权中间件：校验 access token 并查库确认会话仍有效。
//
// 参数：无（方法接收者 s 提供 cfg 与 db）。返回值：gin.HandlerFunc。
//
// 校验流程：
//  1. cookieOrBearer 取 token；为空 → 401 missing access token；
//  2. auth.ParseAccessToken 验签名、Issuer/Audience 与时间窗；失败 → 401；
//  3. 查 users 表取 token_version/disabled：用户被禁用或版本不匹配 → 401
//     （改角色/踢人时递增版本，旧 token 立刻失效，ADR-34）；
//  4. 校验通过把 currentUser 写入 c.Set("user")，再 c.Next()。
//
// 副作用：一次数据库只读查询；在 context 中写入 "user"。
// 注意事项：失败时用 fail() 统一返回 401 UNAUTHORIZED 并 Abort，后续 handler 不会执行。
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

// requireRole 返回基于角色的授权中间件，必须在 requireAuth 之后使用。
//
// 参数：min —— 所需最低角色（"viewer" < "operator" < "admin"，由内部 rank map 定义）。
// 返回值：gin.HandlerFunc。
//
// 实现：从 context 取 currentUser（mustUser），比较 rank[用户角色] 与 rank[min]；
//
//	不足则 403 FORBIDDEN 并中止，否则放行。
//
// 副作用：无数据库访问；失败时写 403 响应。
// 注意事项：未知角色在 rank 中取到 0，会被所有级别拒绝——这是安全的默认行为。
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

// auditMutatingActions 返回审计中间件：写操作先落 intent（失败即拒绝，fail-closed），
// handler 执行后补写 result（ADR-29）。
//
// 参数：无。返回值：gin.HandlerFunc，必须注册在 requireAuth 之后（需要 currentUser）。
//
// 流程：
//  1. 仅对 POST/PUT/PATCH/DELETE 生效；读操作直接 c.Next()；
//  2. 调 audit.Intent 写意图，失败 → 503 SERVICE_UNAVAILABLE 并中止（不执行业务操作）；
//  3. trace_id 写入 context，供 requestLog 与 handler 读取；
//  4. c.Next() 执行 handler；
//  5. 按响应状态码判定 ok/error，用 context.Background() 补写 result——
//     即使客户端断连也要补上；result 失败只记 error 日志，不影响已完成的业务响应。
//
// 副作用：写审计库两条记录（intent + result）；在 context 中写入 "trace_id"。
// 注意事项：用 Background 而非 c.Request.Context() 是为了避免断连取消导致断链；
//
//	result 写失败会留下「有意图无结果」，必须靠日志告警发现（不可静默吞错）。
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

// mustUser 从 gin.Context 中取出鉴权中间件写入的 currentUser。
//
// 参数：c —— 当前请求上下文（必须已经过 requireAuth）。
// 返回值：currentUser；若 context 中没有或类型不对，返回零值（ID/Username/Role 为空、
//
//	Ver=0）。因此调用方必须保证中间件顺序，不能对未鉴权路由使用本函数。
//
// 副作用：无——纯读取。
func mustUser(c *gin.Context) currentUser {
	v, _ := c.Get("user")
	u, _ := v.(currentUser)
	return u
}
