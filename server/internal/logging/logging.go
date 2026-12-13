// Package logging wires zap as the structured logging backend while keeping
// the standard log/slog API at call sites. This lets existing slog.Info/Error
// calls flow through zap without touching business code, and gives one place
// to configure level, format and output.
package logging

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"
	"go.uber.org/zap/zapcore"
)

// Config is supplied by the config layer. Output accepts "stderr" or a file
// path; the parent directory is created when a path is given.
type Config struct {
	Level  string
	Format string
	Output string
}

// Init builds the global logger from cfg and installs it as slog's default.
// It returns a cleanup function that callers should defer so a log file is
// flushed and closed on shutdown.
func Init(cfg Config) (*zap.Logger, func(), error) {
	level, err := parseLevel(cfg.Level)
	if err != nil {
		return nil, nil, err
	}

	encCfg := zap.NewProductionEncoderConfig()
	encCfg.TimeKey = "time"
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder

	var encoder zapcore.Encoder
	switch strings.ToLower(cfg.Format) {
	case "json":
		encoder = zapcore.NewJSONEncoder(encCfg)
	case "console":
		encoder = zapcore.NewConsoleEncoder(encCfg)
	default:
		return nil, nil, fmt.Errorf("unsupported log format %q", cfg.Format)
	}

	var sink zapcore.WriteSyncer
	closeFn := func() {}
	out := cfg.Output
	if out == "" || out == "stderr" {
		sink = zapcore.Lock(os.Stderr)
	} else {
		if err := os.MkdirAll(filepath.Dir(out), 0o750); err != nil {
			return nil, nil, fmt.Errorf("create log directory: %w", err)
		}
		f, err := os.OpenFile(out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, nil, fmt.Errorf("open log file %s: %w", out, err)
		}
		sink = zapcore.Lock(f)
		closeFn = func() { _ = f.Close() }
	}

	core := zapcore.NewCore(encoder, sink, level)
	zapLogger := zap.New(core)

	// Bridge: every slog.* call goes through zap. WithCaller(true) puts the PC
	// on the original slog call site rather than inside this package.
	slog.SetDefault(slog.New(zapslog.NewHandler(zapLogger.Core(), zapslog.WithCaller(true))))
	return zapLogger, closeFn, nil
}

func parseLevel(s string) (zapcore.Level, error) {
	switch strings.ToLower(s) {
	case "debug":
		return zapcore.DebugLevel, nil
	case "info":
		return zapcore.InfoLevel, nil
	case "warn", "warning":
		return zapcore.WarnLevel, nil
	case "error":
		return zapcore.ErrorLevel, nil
	default:
		return zapcore.InfoLevel, fmt.Errorf("unsupported log level %q", s)
	}
}
