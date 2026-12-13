package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var managedEnvKeys = []string{
	"DATABASE_URL", "AUDIT_DATABASE_URL", "JWT_SECRET", "LISTEN_ADDR",
	"ADMIN_USER", "ADMIN_PASSWORD", "APP_ENV", "ACCESS_TTL", "REFRESH_TTL",
	"DB_MAX_CONNS", "DB_MIN_CONNS", "DB_MAX_CONN_LIFETIME", "DB_MAX_CONN_IDLE_TIME",
}

func TestLoad(t *testing.T) {
	secret := strings.Repeat("s", 32)
	cases := []struct {
		name    string
		env     map[string]string
		wantErr bool
		check   func(*testing.T, *Config)
	}{
		{
			name:    "missing DATABASE_URL must fail startup",
			env:     map[string]string{"JWT_SECRET": secret},
			wantErr: true,
		},
		{
			name:    "short JWT_SECRET must fail startup",
			env:     map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": "short"},
			wantErr: true,
		},
		{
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

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write config file failed: %v", err)
	}
	return p
}

func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, k := range managedEnvKeys {
		t.Setenv(k, "")
	}
	t.Setenv(configPathEnv, "")
}

func TestConfigFileAndPrecedence(t *testing.T) {
	secret := strings.Repeat("s", 32)
	fileContent := fmt.Sprintf(`LISTEN_ADDR = "0.0.0.0:9000"
DATABASE_URL = "postgres://from-file"
JWT_SECRET = "%s"
APP_ENV = "prod"
ACCESS_TTL = "20"
ADMIN_USER = "fileadmin"
`, secret)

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

	t.Run("malformed file must fail", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv(configPathEnv, writeConfigFile(t, "this is not valid toml = ="))
		if _, err := Load(); err == nil {
			t.Fatal("expected parse error but succeeded")
		}
	})
}

func TestPoolConfigPrecedence(t *testing.T) {
	secret := strings.Repeat("s", 32)
	base := fmt.Sprintf("DATABASE_URL = \"postgres://x\"\nJWT_SECRET = \"%s\"\n", secret)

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

	t.Run("invalid values rejected", func(t *testing.T) {
		for _, tc := range []struct{ key, value string }{
			{"DB_MAX_CONNS", "abc"},
			{"DB_MAX_CONNS", "0"},
			{"DB_MIN_CONNS", "99"},
			{"DB_MAX_CONN_LIFETIME", "bogus"},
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
