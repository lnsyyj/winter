// Package config loads settings with a three-tier precedence:
//
//	environment variable > config file > built-in default
//
// The config file is optional; when absent the loader falls back to pure
// environment-variable mode, keeping existing deployments working unchanged
// (ADR-17 originally mandated env-only; this extends it without breaking it).
// The file path is taken from WINTER_CONFIG, defaulting to /etc/winter/config.toml.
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

const (
	configPathEnv = "WINTER_CONFIG"
	defaultPath   = "/etc/winter/config.toml"
)

type Config struct {
	ListenAddr  string
	DatabaseURL string
	AuditDBURL  string
	JWTSecret   string

	AccessTTL  time.Duration
	RefreshTTL time.Duration

	// Break-glass local admin created on first start (ADR-34).
	AdminUser     string
	AdminPassword string

	Env string
}

// fileConfig mirrors the TOML keys. Keys match environment variable names so
// the precedence rule is easy to reason about: same key, three sources.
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
}

type loader struct {
	file fileConfig
	// hasFile is false when no config file was found; every lookup then skips
	// the file tier so behaviour matches the old env-only loader exactly.
	hasFile bool
}

// resolve applies precedence: non-empty env value, else non-empty file value,
// else the built-in default. Empty env values are treated as unset so that a
// populated config file can still supply the value.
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

// fileValue maps an environment-style key to its TOML field. Keeping this as
// one switch avoids reflection and makes the key list explicit and auditable.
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
	default:
		return ""
	}
}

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
	return c, nil
}

// duration resolves a value through the same precedence, then parses it.
// A bare integer is interpreted as seconds for backward compatibility.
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

// durationEnv parses a duration from a named environment variable. Kept as a
// small standalone helper for callers that only need the env tier.
func durationEnv(k string, def time.Duration) (time.Duration, error) {
	return (&loader{}).duration(k, def)
}
