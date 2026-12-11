package config

import (
	"strings"
	"testing"
	"time"
)

var managedEnvKeys = []string{
	"DATABASE_URL", "AUDIT_DATABASE_URL", "JWT_SECRET", "LISTEN_ADDR",
	"ADMIN_USER", "ADMIN_PASSWORD", "APP_ENV", "ACCESS_TTL", "REFRESH_TTL",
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
