// Package logging wires zap as the structured logging backend while keeping
// the standard log/slog API at call sites. This lets existing slog.Info/Error
// calls flow through zap without touching business code, and gives one place
// to configure level, format and future VictoriaLogs shipping.
package logging

import (
	"log/slog"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"
	"go.uber.org/zap/zapcore"
)

// Init builds the global logger and installs it as slog's default.
// env=prod uses JSON on stderr (machine-readable, ready for log shipping);
// otherwise a human-friendly console encoder is used for local development.
func Init(env string) (*zap.Logger, error) {
	level := zapcore.InfoLevel
	if env == "dev" {
		level = zapcore.DebugLevel
	}

	cfg := zap.NewProductionEncoderConfig()
	cfg.TimeKey = "time"
	cfg.EncodeTime = zapcore.ISO8601TimeEncoder

	var encoder zapcore.Encoder
	if env == "prod" {
		encoder = zapcore.NewJSONEncoder(cfg)
	} else {
		encoder = zapcore.NewConsoleEncoder(cfg)
	}

	core := zapcore.NewCore(
		encoder,
		zapcore.Lock(os.Stderr),
		level,
	)
	zapLogger := zap.New(core)

	// Bridge: every slog.* call now goes through zap. Caller info is added by
	// zapslog (not zap.New/AddCaller) so the PC lands on the slog call site.
	// NewHandler takes variadic HandlerOptions; passing nil would panic.
	slog.SetDefault(slog.New(zapslog.NewHandler(zapLogger.Core(), zapslog.WithCaller(true))))
	return zapLogger, nil
}
