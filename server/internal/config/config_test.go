// Package config 的单元测试与三级优先级回归测试。
//
// 测试隔离策略：所有环境变量通过 t.Setenv 设置并在用例结束后自动恢复；
// 配置文件统一写入 t.TempDir（每个用例独立目录），避免污染真实的 /etc/winter/config.toml。
// 每个用例先用 clearConfigEnv 把所有受管键置空，再只设置本用例关心的键，
// 保证用例之间互不影响、可任意顺序执行。
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// managedEnvKeys 是 config 包读取的全部环境变量键名。
// 用途：clearConfigEnv 用它批量清空，确保每个用例从「所有键都未设置」的干净状态开始。
// 新增配置项时必须同步把新键加入此列表，否则用例间会互相泄漏环境变量。
var managedEnvKeys = []string{
	"DATABASE_URL", "AUDIT_DATABASE_URL", "JWT_SECRET", "LISTEN_ADDR",
	"ADMIN_USER", "ADMIN_PASSWORD", "APP_ENV", "ACCESS_TTL", "REFRESH_TTL", "JWT_CLOCK_SKEW",
	"DB_MAX_CONNS", "DB_MIN_CONNS", "DB_MAX_CONN_LIFETIME", "DB_MAX_CONN_IDLE_TIME",
	"LOG_LEVEL", "LOG_FORMAT", "LOG_OUTPUT",
	"HTTP_READ_HEADER_TIMEOUT", "HTTP_READ_TIMEOUT", "HTTP_WRITE_TIMEOUT", "HTTP_IDLE_TIMEOUT",
	"HTTP_MAX_HEADER_BYTES", "SHUTDOWN_TIMEOUT",
	"TASK_LEASE", "TASK_MAX_TRIES", "TASK_BACKOFFS",
	"DEFAULT_PAGE_SIZE", "MAX_PAGE_SIZE",
}

// TestLoad 验证 Load 的核心契约（表驱动）：必填项缺失、JWT 过短、默认值正确、
// 全量覆盖生效、非法 TTL 拒绝启动。每个子用例只设置自己的环境变量，
// 用 managedEnvKeys 清空其余键以保证隔离。
func TestLoad(t *testing.T) {
	secret := strings.Repeat("s", 32)
	cases := []struct {
		name    string
		env     map[string]string
		wantErr bool
		check   func(*testing.T, *Config)
	}{
		{
			// 必填项缺失：DATABASE_URL 为空必须拒绝启动（fail-fast）。
			name:    "missing DATABASE_URL must fail startup",
			env:     map[string]string{"JWT_SECRET": secret},
			wantErr: true,
		},
		{
			// 密钥过短：<32 字节的 JWT_SECRET 必须拒绝，防弱签名密钥。
			name:    "short JWT_SECRET must fail startup",
			env:     map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": "short"},
			wantErr: true,
		},
		{
			// 最小配置：只给必填项，其余必须回退到内置默认值。
			name: "minimal config uses defaults",
			env:  map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": secret},
			check: func(t *testing.T, c *Config) {
				if c.ListenAddr != "127.0.0.1:8081" {
					t.Fatalf("default listen address = %q", c.ListenAddr)
				}
				if c.AccessTTL != 15*time.Minute || c.RefreshTTL != 7*24*time.Hour {
					t.Fatalf("default TTLs incorrect: %s / %s", c.AccessTTL, c.RefreshTTL)
				}
				if c.AuditDBURL != c.DatabaseURL {
					t.Fatal("audit DB should reuse business DB when unset")
				}
				if c.Env != "dev" || c.AdminUser != "admin" {
					t.Fatalf("default env/admin incorrect: %s / %s", c.Env, c.AdminUser)
				}
			},
		},
		{
			// 全量覆盖：每个配置项都从环境变量取值，验证解析（含秒数/Go duration 两种写法）。
			name: "all overridden",
			env: map[string]string{
				"DATABASE_URL":       "postgres://biz",
				"AUDIT_DATABASE_URL": "postgres://audit",
				"JWT_SECRET":         secret,
				"LISTEN_ADDR":        "0.0.0.0:9000",
				"ADMIN_USER":         "root",
				"ADMIN_PASSWORD":     "pw",
				"APP_ENV":            "prod",
				"ACCESS_TTL":         "30",
				"REFRESH_TTL":        "48h",
			},
			check: func(t *testing.T, c *Config) {
				if c.AuditDBURL != "postgres://audit" || c.Env != "prod" ||
					c.AdminUser != "root" || c.AdminPassword != "pw" ||
					c.ListenAddr != "0.0.0.0:9000" {
					t.Fatalf("override did not take effect: %+v", c)
				}
				if c.AccessTTL != 30*time.Second || c.RefreshTTL != 48*time.Hour {
					t.Fatalf("TTL parsing incorrect: %s / %s", c.AccessTTL, c.RefreshTTL)
				}
			},
		},
		{
			// 非法 TTL：不可解析的时长必须报错，不能静默用默认值。
			name: "invalid TTL must fail startup",
			env: map[string]string{
				"DATABASE_URL": "postgres://x", "JWT_SECRET": secret, "ACCESS_TTL": "not-a-duration",
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range managedEnvKeys {
				t.Setenv(k, "")
			}
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error but succeeded")
				}
				return
			}
			if err != nil {
				t.Fatalf("load config failed: %v", err)
			}
			if tc.check != nil {
				tc.check(t, cfg)
			}
		})
	}
}

// TestDurationEnv 表驱动验证时长解析的两种语法：空值取默认、纯秒数、"Go duration"
// 以及非法输入报错。这锁住了 duration 的向后兼容行为（纯整数=秒）。
func TestDurationEnv(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		def     time.Duration
		want    time.Duration
		wantErr bool
	}{
		{"empty uses default", "", time.Minute, time.Minute, false},
		{"plain seconds", "45", time.Minute, 45 * time.Second, false},
		{"Go duration", "2m30s", time.Minute, 150 * time.Second, false},
		{"invalid value", "abc", time.Minute, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TEST_TTL", tc.value)
			got, err := durationEnv("TEST_TTL", tc.def)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error but succeeded")
				}
				return
			}
			if err != nil {
				t.Fatalf("parse failed: %v", err)
			}
			if got != tc.want {
				t.Fatalf("= %s, want %s", got, tc.want)
			}
		})
	}
}

// writeConfigFile 在 t.TempDir 下写入一个临时 TOML 配置文件并返回其绝对路径。
//
// 参数：
//   - t：测试句柄，用于失败时报错并申请临时目录。
//   - content：文件正文（TOML 格式）；测试按用例自行拼装。
//
// 返回值：临时文件路径，配合 t.Setenv(configPathEnv, path) 让 Load 读取它。
// 副作用：写临时文件；目录由 t.TempDir 管理，测试结束后自动清理，无需手动删除。
// 权限设为 0600，模拟生产配置文件的保密要求。
func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write config file failed: %v", err)
	}
	return p
}

// clearConfigEnv 把所有受管环境变量与 WINTER_CONFIG 置空，建立干净的测试起点。
//
// 参数：t —— 测试句柄；内部用 t.Setenv 注册清理，测试结束后自动恢复原值。
// 返回值：无。
// 副作用：仅修改当前测试进程的环境变量，不触碰文件系统与真实配置文件；
//
//	Go 会禁止在并行测试（t.Parallel）中使用 t.Setenv，故本包用例均串行执行。
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, k := range managedEnvKeys {
		t.Setenv(k, "")
	}
	t.Setenv(configPathEnv, "")
}

// TestConfigFileAndPrecedence 验证「配置文件供值、环境变量覆盖、文件缺失回退、
// 文件损坏拒绝启动」四个三级优先级核心场景。
//
// 每个子用例先 clearConfigEnv 建立干净状态，再用 writeConfigFile 提供独立的临时配置，
// 通过 t.Setenv 注入需要覆盖的环境变量。这样既覆盖 happy path 也覆盖 fail-fast 路径，
// 是「配置文件模式」的行为契约测试。
func TestConfigFileAndPrecedence(t *testing.T) {
	secret := strings.Repeat("s", 32)
	fileContent := fmt.Sprintf(`LISTEN_ADDR = "0.0.0.0:9000"
DATABASE_URL = "postgres://from-file"
JWT_SECRET = "%s"
APP_ENV = "prod"
ACCESS_TTL = "20"
ADMIN_USER = "fileadmin"
`, secret)

	// 场景 1：配置文件能提供值，且未配置的 TTL 用默认值、审计库 URL 回退到业务库。
	t.Run("config file supplies values", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv(configPathEnv, writeConfigFile(t, fileContent))
		c, err := Load()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		if c.ListenAddr != "0.0.0.0:9000" || c.DatabaseURL != "postgres://from-file" ||
			c.Env != "prod" || c.AdminUser != "fileadmin" {
			t.Fatalf("config file values not loaded: %+v", c)
		}
		if c.AuditDBURL != c.DatabaseURL {
			t.Fatal("audit URL should fall back to file DATABASE_URL")
		}
		if c.AccessTTL != 20*time.Second || c.RefreshTTL != 7*24*time.Hour {
			t.Fatalf("file/default TTL mix incorrect: %s / %s", c.AccessTTL, c.RefreshTTL)
		}
	})

	// 场景 2：同名项环境变量必须压过配置文件，未被覆盖的键仍取自文件。
	t.Run("environment overrides config file", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv(configPathEnv, writeConfigFile(t, fileContent))
		t.Setenv("LISTEN_ADDR", "127.0.0.1:7777")
		t.Setenv("DATABASE_URL", "postgres://from-env")
		c, err := Load()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		if c.ListenAddr != "127.0.0.1:7777" || c.DatabaseURL != "postgres://from-env" {
			t.Fatalf("env must win over file: %+v", c)
		}
		if c.Env != "prod" || c.AdminUser != "fileadmin" {
			t.Fatalf("non-overridden keys must still come from file: %+v", c)
		}
	})

	// 场景 3：配置文件不存在时静默退化为纯环境变量模式（兼容既有部署）。
	t.Run("missing file falls back to env and defaults", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv(configPathEnv, filepath.Join(t.TempDir(), "not-exist.toml"))
		t.Setenv("DATABASE_URL", "postgres://x")
		t.Setenv("JWT_SECRET", secret)
		c, err := Load()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		if c.ListenAddr != "127.0.0.1:8081" || c.Env != "dev" {
			t.Fatalf("defaults should apply when file absent: %+v", c)
		}
	})

	// 场景 4：文件存在但 TOML 语法错误必须拒绝启动，不能静默吞错。
	t.Run("malformed file must fail", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv(configPathEnv, writeConfigFile(t, "this is not valid toml = ="))
		if _, err := Load(); err == nil {
			t.Fatal("expected parse error but succeeded")
		}
	})
}

// TestPoolConfigPrecedence 专门验证连接池四项参数（DB_MAX_CONNS/DB_MIN_CONNS/
// DB_MAX_CONN_LIFETIME/DB_MAX_CONN_IDLE_TIME）的默认值、配置文件供值、环境变量覆盖，
// 以及无效值（非数字、越界）必须在启动时被拒绝。
//
// 这些参数是 ADR-37 的关键容量约束，回归测试防止改动解析逻辑时静默改变池大小。
func TestPoolConfigPrecedence(t *testing.T) {
	secret := strings.Repeat("s", 32)
	base := fmt.Sprintf("DATABASE_URL = \"postgres://x\"\nJWT_SECRET = \"%s\"\n", secret)

	// 场景 1：连接池参数默认值必须与改造前硬编码值一致（20/2/1h/15m）。
	t.Run("defaults", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv(configPathEnv, writeConfigFile(t, base))
		t.Setenv("DATABASE_URL", "postgres://x")
		t.Setenv("JWT_SECRET", secret)
		c, err := Load()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		if c.DBMaxConns != 20 || c.DBMinConns != 2 ||
			c.DBMaxConnLifetime != time.Hour || c.DBMaxConnIdleTime != 15*time.Minute {
			t.Fatalf("pool defaults incorrect: %+v", c)
		}
	})

	// 场景 2：配置文件提供的池参数逐项生效（含整数与 duration 解析）。
	t.Run("file supplies pool values", func(t *testing.T) {
		clearConfigEnv(t)
		content := base + `DB_MAX_CONNS = "8"
DB_MIN_CONNS = "1"
DB_MAX_CONN_LIFETIME = "30m"
DB_MAX_CONN_IDLE_TIME = "5m"
`
		t.Setenv(configPathEnv, writeConfigFile(t, content))
		c, err := Load()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		if c.DBMaxConns != 8 || c.DBMinConns != 1 ||
			c.DBMaxConnLifetime != 30*time.Minute || c.DBMaxConnIdleTime != 5*time.Minute {
			t.Fatalf("pool file values incorrect: %+v", c)
		}
	})

	// 场景 3：环境变量覆盖配置文件中的池参数。
	t.Run("env overrides file", func(t *testing.T) {
		clearConfigEnv(t)
		content := base + `DB_MAX_CONNS = "8"
`
		t.Setenv(configPathEnv, writeConfigFile(t, content))
		t.Setenv("DB_MAX_CONNS", "12")
		c, err := Load()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		if c.DBMaxConns != 12 {
			t.Fatalf("env should win: got %d", c.DBMaxConns)
		}
	})

	// 场景 4：逐项验证非法值被拒绝——非数字、越界、不可解析的 duration。
	t.Run("invalid values rejected", func(t *testing.T) {
		for _, tc := range []struct{ key, value string }{
			{"DB_MAX_CONNS", "abc"},           // 非整数
			{"DB_MAX_CONNS", "0"},             // 小于下限 1
			{"DB_MIN_CONNS", "99"},            // 超过 DB_MAX_CONNS 默认 20
			{"DB_MAX_CONN_LIFETIME", "bogus"}, // 不可解析的 duration
		} {
			t.Run(tc.key+"="+tc.value, func(t *testing.T) {
				clearConfigEnv(t)
				t.Setenv(configPathEnv, writeConfigFile(t, base))
				t.Setenv("DATABASE_URL", "postgres://x")
				t.Setenv("JWT_SECRET", secret)
				t.Setenv(tc.key, tc.value)
				if _, err := Load(); err == nil {
					t.Fatalf("expected error for %s=%s", tc.key, tc.value)
				}
			})
		}
	})
}

// TestOperationalConfig 验证日志、HTTP 超时、任务队列、分页等运维参数的三级优先级：
// 默认值与旧硬编码一致、配置文件能供值、环境变量能覆盖、非法枚举与边界值拒绝启动。
//
// 这是「全量可配置」改造的回归测试——任何把参数改回硬编码的改动都会在这里失败。
func TestOperationalConfig(t *testing.T) {
	base := "DATABASE_URL = \"postgres://x\"\nJWT_SECRET = \"" + strings.Repeat("s", 32) + "\"\n"

	// 场景 1：所有运维参数默认值与旧硬编码一致（日志/HTTP/任务/分页）。
	t.Run("defaults match previous hard-coded values", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv(configPathEnv, writeConfigFile(t, base))
		t.Setenv("DATABASE_URL", "postgres://x")
		t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
		c, err := Load()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		if c.LogLevel != "info" || c.LogFormat != "console" {
			t.Fatalf("log defaults incorrect: level=%s format=%s", c.LogLevel, c.LogFormat)
		}
		if c.LogOutput != "stderr" {
			t.Fatalf("log output default = %s", c.LogOutput)
		}
		if c.HTTPReadHeaderTimeout != 5*time.Second || c.HTTPReadTimeout != 15*time.Second ||
			c.HTTPWriteTimeout != 30*time.Second || c.HTTPIdleTimeout != 60*time.Second ||
			c.HTTPMaxHeaderBytes != 1<<20 || c.ShutdownTimeout != 10*time.Second {
			t.Fatalf("http defaults incorrect: %+v", c)
		}
		if c.TaskLease != 30*time.Second || c.TaskMaxTries != 5 || len(c.TaskBackoffs) != 5 {
			t.Fatalf("task defaults incorrect: %+v", c)
		}
		if c.DefaultPageSize != 20 || c.MaxPageSize != 100 {
			t.Fatalf("pagination defaults incorrect: %d/%d", c.DefaultPageSize, c.MaxPageSize)
		}
	})

	// 场景 2：配置文件提供全部运维参数，逐项验证解析结果（含退避序列切片）。
	t.Run("config file supplies all operational values", func(t *testing.T) {
		clearConfigEnv(t)
		content := base + `LOG_LEVEL = "debug"
LOG_FORMAT = "json"
LOG_OUTPUT = "/var/log/winter/server.log"
HTTP_READ_TIMEOUT = "20s"
HTTP_WRITE_TIMEOUT = "45"
HTTP_MAX_HEADER_BYTES = "2097152"
SHUTDOWN_TIMEOUT = "5s"
TASK_LEASE = "45s"
TASK_MAX_TRIES = "3"
TASK_BACKOFFS = "1s,2s,5s"
DEFAULT_PAGE_SIZE = "10"
MAX_PAGE_SIZE = "50"
`
		t.Setenv(configPathEnv, writeConfigFile(t, content))
		c, err := Load()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		if c.LogLevel != "debug" || c.LogFormat != "json" || c.LogOutput != "/var/log/winter/server.log" {
			t.Fatalf("log file values incorrect: %+v", c)
		}
		if c.HTTPReadTimeout != 20*time.Second || c.HTTPWriteTimeout != 45*time.Second ||
			c.HTTPMaxHeaderBytes != 2097152 || c.ShutdownTimeout != 5*time.Second {
			t.Fatalf("http file values incorrect: %+v", c)
		}
		if c.TaskLease != 45*time.Second || c.TaskMaxTries != 3 || len(c.TaskBackoffs) != 3 ||
			c.TaskBackoffs[2] != 5*time.Second {
			t.Fatalf("task file values incorrect: %+v", c)
		}
		if c.DefaultPageSize != 10 || c.MaxPageSize != 50 {
			t.Fatalf("pagination file values incorrect: %d/%d", c.DefaultPageSize, c.MaxPageSize)
		}
	})

	// 场景 3：环境变量覆盖文件中的日志等级与重试次数。
	t.Run("env overrides file for operational values", func(t *testing.T) {
		clearConfigEnv(t)
		content := base + "LOG_LEVEL = \"warn\"\nTASK_MAX_TRIES = \"3\"\n"
		t.Setenv(configPathEnv, writeConfigFile(t, content))
		t.Setenv("LOG_LEVEL", "error")
		t.Setenv("TASK_MAX_TRIES", "7")
		c, err := Load()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		if c.LogLevel != "error" || c.TaskMaxTries != 7 {
			t.Fatalf("env should win: level=%s tries=%d", c.LogLevel, c.TaskMaxTries)
		}
	})

	// 场景 4：逐项验证非法枚举与越界值被拒绝（枚举拼写、退避非法元素、页大小等）。
	t.Run("invalid enums and bounds rejected", func(t *testing.T) {
		for _, tc := range []struct{ key, value string }{
			{"LOG_LEVEL", "verbose"},       // 非法日志等级枚举
			{"LOG_FORMAT", "xml"},          // 非法日志格式枚举
			{"TASK_LEASE", "0"},            // 租约必须 > 0
			{"TASK_MAX_TRIES", "0"},        // 重试次数必须 >= 1
			{"TASK_BACKOFFS", "1s,bogus"},  // 退避序列含非法元素
			{"DEFAULT_PAGE_SIZE", "200"},   // 超过 MAX_PAGE_SIZE 默认 100
			{"HTTP_MAX_HEADER_BYTES", "0"}, // 请求头上限必须 >= 1
		} {
			t.Run(tc.key+"="+tc.value, func(t *testing.T) {
				clearConfigEnv(t)
				t.Setenv(configPathEnv, writeConfigFile(t, base))
				t.Setenv("DATABASE_URL", "postgres://x")
				t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
				t.Setenv(tc.key, tc.value)
				if _, err := Load(); err == nil {
					t.Fatalf("expected error for %s=%s", tc.key, tc.value)
				}
			})
		}
	})
}
