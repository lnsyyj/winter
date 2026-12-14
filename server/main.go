// Command winter-server 是管理面的唯一 HTTP 入口进程。
//
// 职责：按固定顺序装配各层——配置 → 日志 → 连接池 → 迁移 → 本地管理员 → HTTP 监听，
// 并负责优雅关闭（收到 SIGINT/SIGTERM 后停止接收新请求、等待在途请求完成）。
//
// 启动顺序刻意固定且不可调整：任何一步失败都不进入监听状态，
// 避免出现「接口可访问但表不存在」或「日志未就绪丢失启动信息」的半成品实例。
//
// 副作用：占用 TCP 端口（cfg.ListenAddr）、写日志（stderr 或文件）、
//
//	首次启动可能创建 break-glass 管理员、执行数据库 DDL 迁移。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/lnsyyj/winter/server/internal/api"
	"github.com/lnsyyj/winter/server/internal/config"
	"github.com/lnsyyj/winter/server/internal/db"
	"github.com/lnsyyj/winter/server/internal/logging"
)

// main 是进程入口：调用 run 执行全部启动与运行逻辑，
// 任何错误都以 slog 记录（若日志已初始化）并以退出码 1 结束进程。
// 返回值：无；错误通过 os.Exit(1) 终止，由 systemd 的 Restart=always 拉起。
// 副作用：进程退出码、日志输出。
func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

// run 执行完整的启动 → 运行 → 优雅关闭生命周期。
//
// 参数：无——全部输入来自 config.Load（三级优先级配置）。
// 返回值：error——启动任一步失败、监听失败或优雅关闭失败；成功正常关闭返回 nil。
//
// 关键副作用与顺序（不可调换）：
//  1. config.Load：读取配置；此时日志未初始化，错误只返回给 main。
//  2. logging.Init：按配置设置日志等级/格式/输出，之后所有 slog 调用走 zap。
//  3. db.Open：建业务库与审计库连接池并 Ping。
//  4. database.Migrate：执行嵌入的迁移 SQL（幂等）。
//  5. EnsureAdmin：口令非空时创建本地管理员（已存在则跳过）。
//  6. http.Server.ListenAndServe：在独立 goroutine 中监听；主线程 select 等待错误或信号。
//  7. 收到退出信号后 srv.Shutdown 等待在途请求（上限 cfg.ShutdownTimeout）。
//
// 注意事项：日志初始化放在 config 之后是为了让日志本身也享受三级配置；
//
//	closeLog 必须在返回前调用以 flush/关闭日志文件。
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// Logging is initialised after config so level/format/output also honour
	// the three-tier precedence. Startup errors before this point go to stderr.
	logger, closeLog, err := logging.Init(logging.Config{
		Level:  cfg.LogLevel,
		Format: cfg.LogFormat,
		Output: cfg.LogOutput,
	})
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer func() { _ = logger.Sync(); closeLog() }()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	database, err := db.Open(ctx, cfg.DatabaseURL, cfg.AuditDBURL, db.PoolConfig{
		MaxConns:        cfg.DBMaxConns,
		MinConns:        cfg.DBMinConns,
		MaxConnLifetime: cfg.DBMaxConnLifetime,
		MaxConnIdleTime: cfg.DBMaxConnIdleTime,
	})
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer database.Close()

	if err := database.Migrate(ctx); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	// break-glass 本地管理员（ADR-34）：只在首次启动时创建，不覆盖已有口令。
	if cfg.AdminPassword == "" {
		slog.Warn("ADMIN_PASSWORD not set, skipping local admin init")
	} else if err := database.EnsureAdmin(ctx, cfg.AdminUser, cfg.AdminPassword); err != nil {
		return fmt.Errorf("init local admin: %w", err)
	}

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           api.New(cfg, database).Router(),
		ReadHeaderTimeout: cfg.HTTPReadHeaderTimeout,
		ReadTimeout:       cfg.HTTPReadTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
		MaxHeaderBytes:    cfg.HTTPMaxHeaderBytes,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("server starting", "addr", cfg.ListenAddr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("listen failed: %w", err)
	case <-ctx.Done():
		slog.Info("shutdown signal received, graceful shutdown started")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	slog.Info("server stopped")
	return nil
}
