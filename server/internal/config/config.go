// Package config 负责加载全平台配置，按「环境变量 > 配置文件 > 程序默认值」三级优先级取值。
//
// 职责与位置：本包是配置加载的唯一入口，位于 server/main.go 启动链的最前端；db、auth、
// api、logging、task 等所有下游模块都从本包返回的 *Config 读取参数，不得自行读环境变量。
//
// 边界与不变量：
//   - 配置文件可选——文件不存在（os.ErrNotExist）时静默退化为纯环境变量模式，兼容 ADR-17
//     原有的「编排层注入」部署方式；既有 server.env 无需任何改动即可继续工作。
//   - 配置文件存在但格式错误（TOML 解析失败）时拒绝启动，绝不静默吞掉配置错误——
//     否则拼错的键名会伪装成默认值，排查成本极高。
//   - 所有参数都必须有程序默认值；缺失必填项（DATABASE_URL、JWT_SECRET）时 Load 返回错误。
//   - 配置文件路径由 WINTER_CONFIG 环境变量指定，未设置时用 defaultPath。
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// 配置文件路径相关的常量。
// configPathEnv：存放配置文件路径的环境变量名；优先级高于 defaultPath，
//
//	便于测试时用临时文件、以及在同一二进制上跑多套配置。
//
// defaultPath：未设置 WINTER_CONFIG 时使用的生产默认路径；
//
//	由 Ansible role winter-server 渲染并设 0640（见 deploy/roles/winter-server）。
const (
	configPathEnv = "WINTER_CONFIG"
	defaultPath   = "/etc/winter/config.toml"
)

// Config 是加载完成后的运行时配置快照，由 Load 一次性构造，之后只读、不再变更。
//
// 所有字段都经过了三级优先级解析与合法性校验；下游模块可直接取值，无需重复判空或校验。
// 注意：本结构体含 JWT_SECRET、AdminPassword 等敏感字段，禁止整体打日志或序列化到响应体。
type Config struct {
	// ListenAddr 是 HTTP 服务监听地址，形如 "127.0.0.1:8081"（IP:端口，不含 scheme）。
	// 与 deploy/group_vars/all.yml 的 nginx.api_upstream 必须一致，否则 Nginx 反代 502。
	ListenAddr string
	// DatabaseURL 是业务库 DSN（含用户名、已 URL 编码的口令、地址、库名、sslmode）。
	// 必填：为空则 Load 返回错误。口令中的 @ / : ? # 等字符必须 URL 编码。
	DatabaseURL string
	// AuditDBURL 是审计库 DSN（ADR-29 要求独立库）。未设置时回退到 DatabaseURL，
	// 即 M0 阶段业务库与审计库可同实例；拆库时只需显式配置本项。
	AuditDBURL string
	// JWTSecret 是 HS256 签名密钥，长度必须 >= 32 字节，否则 Load 返回错误。
	// 敏感字段：来自 vault_jwt_secret，禁止落日志。
	JWTSecret string

	// AccessTTL 是 access token 有效期，默认 15m；同时决定 JWT 的 ExpiresAt。
	AccessTTL time.Duration
	// RefreshTTL 是 refresh token 有效期，默认 168h（7 天），决定 refresh Cookie 的 MaxAge。
	RefreshTTL time.Duration
	// JWTClockSkew 是签发 NotBefore 时向前回拨的容差，默认 30s，
	// 用于容忍集群节点间的时钟偏差；必须 >= 0。
	JWTClockSkew time.Duration

	// 以下四项是 pgxpool 连接池参数（ADR-37），默认值与改造前的硬编码值一致，
	// 因此既有部署行为不变；业务库与审计库两个池共用同一组参数。
	// DBMaxConns：每池最大连接数，1..2147483647（pgxpool 内部为 int32），默认 20；
	//   3 副本 × 20 远低于 PG 的 max_connections。
	// DBMinConns：最小保底连接数，0..DBMaxConns，默认 2；避免冷启动逐次建连。
	DBMaxConns int
	DBMinConns int
	// DBMaxConnLifetime：单连接最长存活时间，默认 1h，到期后由池轮换重建。
	DBMaxConnLifetime time.Duration
	// DBMaxConnIdleTime：空闲连接回收时间，默认 15m，低于此值的空闲连接会被关闭。
	DBMaxConnIdleTime time.Duration

	// 以下三项控制日志行为，由 logging.Init 消费。
	// LogLevel：debug|info|warn|error（大小写不敏感），默认 info；低于该级别的日志被丢弃。
	// LogFormat：json|console，默认随 Env（prod→json，其余→console）；
	//   json 为机器可读，便于 VictoriaLogs 采集。
	// LogOutput："stderr"（默认）或文件路径；文件模式下由 logging 自动建目录并设 0600。
	LogLevel  string
	LogFormat string
	LogOutput string

	// 以下六项控制 net/http.Server 的超时与请求头上限，默认值为改造前的硬编码值。
	// 超时均支持 Go duration（如 "15s"）或纯秒数（如 "15"）。
	// HTTPReadHeaderTimeout：读完请求头的上限，默认 5s；防慢速头攻击（Slowloris）。
	HTTPReadHeaderTimeout time.Duration
	// HTTPReadTimeout：读完整个请求的上限，默认 15s。
	HTTPReadTimeout time.Duration
	// HTTPWriteTimeout：写响应的上限，默认 30s。
	HTTPWriteTimeout time.Duration
	// HTTPIdleTimeout：keep-alive 空闲连接的上限，默认 60s。
	HTTPIdleTimeout time.Duration
	// HTTPMaxHeaderBytes：请求头字节数上限，默认 1<<20（1MiB），必须 >= 1。
	HTTPMaxHeaderBytes int
	// ShutdownTimeout：优雅关闭的最长等待时间，默认 10s；超时后强制退出未完成的请求。
	ShutdownTimeout time.Duration

	// 以下三项是任务队列策略（ADR-36），由 task.NewWithPolicy 消费。
	// TaskLease：派单租约窗口，默认 30s，必须 > 0；Agent 需在此之前心跳续租。
	TaskLease time.Duration
	// TaskMaxTries：最大尝试次数，默认 5，必须 >= 1；达到后任务进 DEAD_LETTER 不再重投。
	TaskMaxTries int
	// TaskBackoffs：逐次重试的退避序列，默认 1s,5s,30s,2m,10m；
	//   第 N 次失败取第 N 个（1-based），超出序列长度时复用最后一个。
	TaskBackoffs []time.Duration

	// 以下两项控制列表接口的分页，供 api.(*Server).parsePagination 使用。
	// DefaultPageSize：未传 size 参数时的默认页大小，默认 20，必须 >= 1。
	DefaultPageSize int
	// MaxPageSize：页大小上限，默认 100，必须 >= DefaultPageSize；超出时截断而非报错。
	MaxPageSize int

	// 以下两项是 break-glass 本地管理员（ADR-34），仅在首次启动且口令非空时创建；
	// 已存在则跳过（on conflict do nothing），不会覆盖运维改过的口令。
	// AdminUser：管理员用户名，默认 "admin"。
	// AdminPassword：管理员明文口令，敏感字段；为空则跳过初始化，不生成默认口令。
	AdminUser     string
	AdminPassword string

	// Env 是运行环境名（"dev" / "prod"），默认 "dev"；
	// 影响 Gin 模式（prod→ReleaseMode）和日志默认格式（prod→json）。
	Env string
}

// fileConfig 是配置文件（TOML）的内部镜像结构。
//
// 设计约定：每个 TOML 键名与对应的环境变量名完全一致（如 DATABASE_URL），
// 因此「同名项三级取值」的规则可直接用 fileValue(key) 表达，无需维护第二套映射表。
// 所有字段都是 string——解析与校验统一推迟到 Load 中的 duration/int/枚举函数，
// 这样配置错误一律在启动阶段暴露，且错误信息包含具体的键名。
//
// 边界：fileConfig 只在 loadFile 内部使用，不对外暴露；调用方只接触解析后的 *Config。
type fileConfig struct {
	ListenAddr    string `toml:"LISTEN_ADDR"`
	DatabaseURL   string `toml:"DATABASE_URL"`
	AuditDBURL    string `toml:"AUDIT_DATABASE_URL"`
	JWTSecret     string `toml:"JWT_SECRET"`
	AdminUser     string `toml:"ADMIN_USER"`
	AdminPassword string `toml:"ADMIN_PASSWORD"`
	Env           string `toml:"APP_ENV"`
	AccessTTL     string `toml:"ACCESS_TTL"`
	RefreshTTL    string `toml:"REFRESH_TTL"`
	JWTClockSkew  string `toml:"JWT_CLOCK_SKEW"`

	DBMaxConns        string `toml:"DB_MAX_CONNS"`
	DBMinConns        string `toml:"DB_MIN_CONNS"`
	DBMaxConnLifetime string `toml:"DB_MAX_CONN_LIFETIME"`
	DBMaxConnIdleTime string `toml:"DB_MAX_CONN_IDLE_TIME"`

	LogLevel  string `toml:"LOG_LEVEL"`
	LogFormat string `toml:"LOG_FORMAT"`
	LogOutput string `toml:"LOG_OUTPUT"`

	HTTPReadHeaderTimeout string `toml:"HTTP_READ_HEADER_TIMEOUT"`
	HTTPReadTimeout       string `toml:"HTTP_READ_TIMEOUT"`
	HTTPWriteTimeout      string `toml:"HTTP_WRITE_TIMEOUT"`
	HTTPIdleTimeout       string `toml:"HTTP_IDLE_TIMEOUT"`
	HTTPMaxHeaderBytes    string `toml:"HTTP_MAX_HEADER_BYTES"`
	ShutdownTimeout       string `toml:"SHUTDOWN_TIMEOUT"`

	TaskLease    string `toml:"TASK_LEASE"`
	TaskMaxTries string `toml:"TASK_MAX_TRIES"`
	// Backoff steps as comma-separated durations, e.g. "1s,5s,30s,2m,10m".
	TaskBackoffs string `toml:"TASK_BACKOFFS"`

	DefaultPageSize string `toml:"DEFAULT_PAGE_SIZE"`
	MaxPageSize     string `toml:"MAX_PAGE_SIZE"`
}

// loader 封装一次加载过程中的配置来源状态，供 resolve/duration/int/durations 共用。
//
// 副作用：无。loader 只读 file 与环境变量，不写文件、不改全局状态。
// 并发安全：不作为共享状态使用——每次 Load 都新建自己的 loader，故无需加锁。
type loader struct {
	// file 是已解析的配置文件镜像；hasFile=false 时内容为零值，不应读取。
	file fileConfig
	// hasFile 标记配置文件是否存在：false 表示未找到文件（os.ErrNotExist），
	// 此时所有 resolve 跳过「配置文件」这一层，行为与旧的纯环境变量模式完全一致。
	hasFile bool
}

// resolve 按「环境变量 > 配置文件 > 默认值」的优先级取出名为 key 的配置项。
//
// 参数：
//   - key：配置键名，必须与环境变量名及 TOML 键名一致（如 "DATABASE_URL"）。
//   - def：程序内置默认值；当环境变量与配置文件都未提供时返回它。
//
// 返回值：解析后的非空字符串；若三级都没有值，返回 def（可能为空字符串，
//
//	由调用方 Load 决定空值是否属于非法，如 DATABASE_URL 必填）。
//
// 关键约定：空字符串的环境变量视为「未设置」，不会因为 shell 里 export X= 就挡住
// 配置文件里的值——这是为了让编排层模板中的空占位符不误伤配置模式。
// 副作用：仅调用 os.Getenv 读取环境变量，不修改任何状态。
func (l *loader) resolve(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	if l.hasFile {
		if v := fileValue(l.file, key); v != "" {
			return v
		}
	}
	return def
}

// fileValue 把环境变量风格的键名映射到 fileConfig 的对应字段。
//
// 参数：
//   - f：已解析的配置文件镜像。
//   - key：配置键名（如 "LOG_LEVEL"）。
//
// 返回值：该键在配置文件中的字符串值；未知键或该文件未设置此项时返回 ""。
//
// 设计取舍：用一个显式 switch 而非反射，好处是（1）支持的键集合一目了然，便于审计；
// （2）新增键时编译器与 review 都会提醒同步映射；（3）零反射开销。
// 副作用：无——纯函数，只读 f。
func fileValue(f fileConfig, key string) string {
	switch key {
	case "LISTEN_ADDR":
		return f.ListenAddr
	case "DATABASE_URL":
		return f.DatabaseURL
	case "AUDIT_DATABASE_URL":
		return f.AuditDBURL
	case "JWT_SECRET":
		return f.JWTSecret
	case "ADMIN_USER":
		return f.AdminUser
	case "ADMIN_PASSWORD":
		return f.AdminPassword
	case "APP_ENV":
		return f.Env
	case "ACCESS_TTL":
		return f.AccessTTL
	case "REFRESH_TTL":
		return f.RefreshTTL
	case "JWT_CLOCK_SKEW":
		return f.JWTClockSkew
	case "DB_MAX_CONNS":
		return f.DBMaxConns
	case "DB_MIN_CONNS":
		return f.DBMinConns
	case "DB_MAX_CONN_LIFETIME":
		return f.DBMaxConnLifetime
	case "DB_MAX_CONN_IDLE_TIME":
		return f.DBMaxConnIdleTime
	case "LOG_LEVEL":
		return f.LogLevel
	case "LOG_FORMAT":
		return f.LogFormat
	case "LOG_OUTPUT":
		return f.LogOutput
	case "HTTP_READ_HEADER_TIMEOUT":
		return f.HTTPReadHeaderTimeout
	case "HTTP_READ_TIMEOUT":
		return f.HTTPReadTimeout
	case "HTTP_WRITE_TIMEOUT":
		return f.HTTPWriteTimeout
	case "HTTP_IDLE_TIMEOUT":
		return f.HTTPIdleTimeout
	case "HTTP_MAX_HEADER_BYTES":
		return f.HTTPMaxHeaderBytes
	case "SHUTDOWN_TIMEOUT":
		return f.ShutdownTimeout
	case "TASK_LEASE":
		return f.TaskLease
	case "TASK_MAX_TRIES":
		return f.TaskMaxTries
	case "TASK_BACKOFFS":
		return f.TaskBackoffs
	case "DEFAULT_PAGE_SIZE":
		return f.DefaultPageSize
	case "MAX_PAGE_SIZE":
		return f.MaxPageSize
	default:
		return ""
	}
}

// loadFile 定位并解析配置文件。
//
// 路径选择：先读环境变量 WINTER_CONFIG；为空则用 defaultPath（/etc/winter/config.toml）。
//
// 返回值：
//   - fileConfig：解析出的配置镜像；文件不存在或解析失败时返回零值结构。
//   - bool：hasFile，标记文件是否成功找到；false 时调用方应跳过配置文件层。
//   - error：文件存在但不可读（非 NotExist 错误）或 TOML 解析失败时返回包装后的错误；
//     文件不存在时返回 (零值, false, nil)——这是兼容纯环境变量模式的关键。
//
// 副作用：只读文件，不创建、不修改任何路径。
// 注意事项：本函数不校验键名与取值——未知键会被 TOML 解析器忽略，非法值留到 Load 校验；
// 这是刻意的分层，保证所有校验错误信息都带统一的键名格式。
func loadFile() (fileConfig, bool, error) {
	path := os.Getenv(configPathEnv)
	if path == "" {
		path = defaultPath
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fileConfig{}, false, nil
		}
		return fileConfig{}, false, fmt.Errorf("read config file %s: %w", path, err)
	}
	var f fileConfig
	if err := toml.Unmarshal(b, &f); err != nil {
		return fileConfig{}, false, fmt.Errorf("parse config file %s: %w", path, err)
	}
	return f, true, nil
}

// Load 是包级唯一入口：加载全部配置、按三级优先级解析、校验合法性，返回可直接使用的快照。
//
// 返回值：
//   - *Config：所有字段均已解析并校验通过的运行时配置；调用方只读，不得修改后共享。
//   - error：首个校验失败项；错误信息带具体键名与实际值，便于定位。
//
// 关键副作用：无外部副作用——不写文件、不设环境变量、不改全局状态（纯加载）。
// 依赖：调用 os.Getenv 与 os.ReadFile；不访问数据库或网络。
// 注意事项：
//   - 必填项：DATABASE_URL 非空、JWT_SECRET >= 32 字节，否则启动失败（fail-fast）。
//   - 审计库 URL 缺省回退到「已解析的」业务库 URL，确保配置文件只写 DATABASE_URL 时
//     审计层也自动指向同一实例；不要在别处重复做这个回退。
//   - 枚举与边界校验集中在末尾，任何拼写错误都会在启动时拒绝，而非静默用默认值。
func Load() (*Config, error) {
	f, hasFile, err := loadFile()
	if err != nil {
		return nil, err
	}
	l := &loader{file: f, hasFile: hasFile}

	c := &Config{
		ListenAddr:    l.resolve("LISTEN_ADDR", "127.0.0.1:8081"),
		DatabaseURL:   l.resolve("DATABASE_URL", ""),
		JWTSecret:     l.resolve("JWT_SECRET", ""),
		AdminUser:     l.resolve("ADMIN_USER", "admin"),
		AdminPassword: l.resolve("ADMIN_PASSWORD", ""),
		Env:           l.resolve("APP_ENV", "dev"),
	}
	// Audit DB falls back to the already-resolved business DB URL, so a config
	// file that sets only DATABASE_URL automatically covers the audit tier too.
	c.AuditDBURL = l.resolve("AUDIT_DATABASE_URL", c.DatabaseURL)

	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is not set")
	}
	if len(c.JWTSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters (got %d)", len(c.JWTSecret))
	}

	if c.AccessTTL, err = l.duration("ACCESS_TTL", 15*time.Minute); err != nil {
		return nil, err
	}
	if c.RefreshTTL, err = l.duration("REFRESH_TTL", 7*24*time.Hour); err != nil {
		return nil, err
	}
	if c.JWTClockSkew, err = l.duration("JWT_CLOCK_SKEW", 30*time.Second); err != nil {
		return nil, err
	}
	if c.JWTClockSkew < 0 {
		return nil, fmt.Errorf("JWT_CLOCK_SKEW must be >= 0 (got %s)", c.JWTClockSkew)
	}

	if c.DBMaxConns, err = l.int("DB_MAX_CONNS", 20); err != nil {
		return nil, err
	}
	if c.DBMinConns, err = l.int("DB_MIN_CONNS", 2); err != nil {
		return nil, err
	}
	if c.DBMaxConns < 1 || c.DBMaxConns > 1<<31-1 {
		return nil, fmt.Errorf("DB_MAX_CONNS must be between 1 and 2147483647 (got %d)", c.DBMaxConns)
	}
	if c.DBMinConns < 0 || c.DBMinConns > c.DBMaxConns {
		return nil, fmt.Errorf("DB_MIN_CONNS must be between 0 and DB_MAX_CONNS (got %d, max %d)", c.DBMinConns, c.DBMaxConns)
	}
	if c.DBMaxConnLifetime, err = l.duration("DB_MAX_CONN_LIFETIME", time.Hour); err != nil {
		return nil, err
	}
	if c.DBMaxConnIdleTime, err = l.duration("DB_MAX_CONN_IDLE_TIME", 15*time.Minute); err != nil {
		return nil, err
	}

	// Logging: validate enums so a typo cannot silently change log behaviour.
	c.LogLevel = strings.ToLower(l.resolve("LOG_LEVEL", "info"))
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return nil, fmt.Errorf("LOG_LEVEL must be debug|info|warn|error (got %q)", c.LogLevel)
	}
	c.LogFormat = strings.ToLower(l.resolve("LOG_FORMAT", ""))
	if c.LogFormat == "" {
		// Keep the original behaviour: JSON in prod, console otherwise.
		if c.Env == "prod" {
			c.LogFormat = "json"
		} else {
			c.LogFormat = "console"
		}
	}
	switch c.LogFormat {
	case "json", "console":
	default:
		return nil, fmt.Errorf("LOG_FORMAT must be json|console (got %q)", c.LogFormat)
	}
	c.LogOutput = l.resolve("LOG_OUTPUT", "stderr")

	// HTTP server timeouts.
	if c.HTTPReadHeaderTimeout, err = l.duration("HTTP_READ_HEADER_TIMEOUT", 5*time.Second); err != nil {
		return nil, err
	}
	if c.HTTPReadTimeout, err = l.duration("HTTP_READ_TIMEOUT", 15*time.Second); err != nil {
		return nil, err
	}
	if c.HTTPWriteTimeout, err = l.duration("HTTP_WRITE_TIMEOUT", 30*time.Second); err != nil {
		return nil, err
	}
	if c.HTTPIdleTimeout, err = l.duration("HTTP_IDLE_TIMEOUT", 60*time.Second); err != nil {
		return nil, err
	}
	if c.HTTPMaxHeaderBytes, err = l.int("HTTP_MAX_HEADER_BYTES", 1<<20); err != nil {
		return nil, err
	}
	if c.HTTPMaxHeaderBytes < 1 {
		return nil, fmt.Errorf("HTTP_MAX_HEADER_BYTES must be >= 1 (got %d)", c.HTTPMaxHeaderBytes)
	}
	if c.ShutdownTimeout, err = l.duration("SHUTDOWN_TIMEOUT", 10*time.Second); err != nil {
		return nil, err
	}

	// Task queue.
	if c.TaskLease, err = l.duration("TASK_LEASE", 30*time.Second); err != nil {
		return nil, err
	}
	if c.TaskLease <= 0 {
		return nil, fmt.Errorf("TASK_LEASE must be > 0 (got %s)", c.TaskLease)
	}
	if c.TaskMaxTries, err = l.int("TASK_MAX_TRIES", 5); err != nil {
		return nil, err
	}
	if c.TaskMaxTries < 1 {
		return nil, fmt.Errorf("TASK_MAX_TRIES must be >= 1 (got %d)", c.TaskMaxTries)
	}
	c.TaskBackoffs, err = l.durations("TASK_BACKOFFS", []time.Duration{
		time.Second, 5 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute,
	})
	if err != nil {
		return nil, err
	}
	if len(c.TaskBackoffs) == 0 {
		return nil, fmt.Errorf("TASK_BACKOFFS must contain at least one duration")
	}

	// Pagination.
	if c.DefaultPageSize, err = l.int("DEFAULT_PAGE_SIZE", 20); err != nil {
		return nil, err
	}
	if c.MaxPageSize, err = l.int("MAX_PAGE_SIZE", 100); err != nil {
		return nil, err
	}
	if c.DefaultPageSize < 1 || c.MaxPageSize < c.DefaultPageSize {
		return nil, fmt.Errorf("page sizes invalid: default=%d max=%d (require 1 <= default <= max)", c.DefaultPageSize, c.MaxPageSize)
	}
	return c, nil
}

// durations 按三级优先级取值后，把逗号分隔的字符串解析为 duration 切片。
//
// 参数：
//   - key：配置键名（当前仅 TASK_BACKOFFS 使用，如 "1s,5s,30s,2m,10m"）。
//   - def：未配置时返回的默认切片；直接返回其引用，调用方不应修改它。
//
// 返回值：
//   - []time.Duration：各元素均 > 0 的退避序列，顺序与配置字符串一致；
//   - error：任一元素无法用 time.ParseDuration 解析、或 <= 0、或全为空时返回。
//
// 语法：只接受 Go duration 格式（"1s" "2m" "500ms"），不接受纯秒数——
// 与 duration 不同，因为退避列表的语义要求每个元素显式带单位，避免 "1,5" 被误读。
// 副作用：无——纯解析。
func (l *loader) durations(key string, def []time.Duration) ([]time.Duration, error) {
	v := strings.TrimSpace(l.resolve(key, ""))
	if v == "" {
		return def, nil
	}
	var out []time.Duration
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		d, err := time.ParseDuration(part)
		if err != nil {
			return nil, fmt.Errorf("invalid %s element %q: %w", key, part, err)
		}
		if d <= 0 {
			return nil, fmt.Errorf("%s element %q must be > 0", key, part)
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s contains no valid durations", key)
	}
	return out, nil
}

// int 按三级优先级取值后，将其解析为十进制整数。
//
// 参数：
//   - key：配置键名（如 "DB_MAX_CONNS"）。
//   - def：未配置（三级均为空）时返回的默认值。
//
// 返回值：解析出的整数；字符串非数字时返回 error（含键名），而不是回退到默认值——
// 这样拼错的值会在启动时暴露，不会伪装成默认值造成难查的行为偏差。
//
// 语法：仅 strconv.Atoi 支持的十进制形式，不接受 "1.5" "1e3" 或带空格的数字
// （首尾空白会先被 TrimSpace 去掉）。数值范围与业务含义由 Load 中的调用点校验。
// 副作用：无——纯解析。
func (l *loader) int(key string, def int) (int, error) {
	v := strings.TrimSpace(l.resolve(key, ""))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", key, err)
	}
	return n, nil
}

// duration 按三级优先级取值后，将其解析为 time.Duration。
//
// 参数：
//   - key：配置键名（如 "HTTP_READ_TIMEOUT"）。
//   - def：未配置时返回的默认值。
//
// 返回值：解析出的时长；格式非法时返回 error（含键名与原始值）。
//
// 语法：两种写法都支持——
//   - Go duration 字符串："15m" "168h" "500ms" "1h30m"；
//   - 纯整数："900" 视为 900 秒（兼容历史配置里只写数字的写法）。
//
// 空值（三级均未提供）直接返回 def，不触发解析。
// 副作用：无——纯解析。
func (l *loader) duration(key string, def time.Duration) (time.Duration, error) {
	v := l.resolve(key, "")
	if v == "" {
		return def, nil
	}
	if n, err := strconv.Atoi(v); err == nil {
		return time.Duration(n) * time.Second, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", key, err)
	}
	return d, nil
}

// durationEnv 是只读取环境变量这一层的时长解析helper，供单元测试直接使用。
//
// 参数：
//   - k：环境变量名。
//   - def：环境变量未设置或为空时的默认值。
//
// 返回值：解析后的时长或错误，语义与 (*loader).duration 完全一致。
//
// 实现说明：内部构造一个空的 loader（hasFile=false）复用 duration，
// 保证它与主加载路径共用同一套解析规则，不会出现两份行为漂移。
// 副作用：仅读取环境变量，无其他副作用。
func durationEnv(k string, def time.Duration) (time.Duration, error) {
	return (&loader{}).duration(k, def)
}
