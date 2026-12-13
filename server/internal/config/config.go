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

	AccessTTL    time.Duration
	RefreshTTL   time.Duration
	JWTClockSkew time.Duration

	// Connection pool sizing (ADR-37). Defaults match the previous
	// hard-coded values so existing deployments keep the same behaviour.
	DBMaxConns        int
	DBMinConns        int
	DBMaxConnLifetime time.Duration
	DBMaxConnIdleTime time.Duration

	// Logging. Output target: "stderr" or a file path.
	LogLevel  string
	LogFormat string
	LogOutput string

	// HTTP server timeouts and header limit.
	HTTPReadHeaderTimeout time.Duration
	HTTPReadTimeout       time.Duration
	HTTPWriteTimeout      time.Duration
	HTTPIdleTimeout       time.Duration
	HTTPMaxHeaderBytes    int
	ShutdownTimeout       time.Duration

	// Task queue: lease window, retry ceiling and per-attempt backoff steps.
	TaskLease    time.Duration
	TaskMaxTries int
	TaskBackoffs []time.Duration

	// List endpoint pagination bounds.
	DefaultPageSize int
	MaxPageSize     int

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

// durations parses a comma-separated list of durations. An empty value returns
// the supplied default; any malformed element is rejected at startup.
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

// int resolves a value through the same precedence and parses it as a base-10
// integer. Non-numeric values are rejected at startup rather than silently
// falling back, so a typo cannot go unnoticed.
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
