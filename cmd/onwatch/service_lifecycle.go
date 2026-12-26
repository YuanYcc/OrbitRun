package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/menubar"
	"github.com/onllm-dev/onwatch/v2/internal/web"
)

func serve(p *providerRuntime, server *web.Server, limiter *web.LoginRateLimiter) error {
	cfg, logger := p.cfg, p.logger
	// Setup signal handling
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	defer signal.Stop(sigChan)
	p.startAgents()
	serverErr := startDashboard(server, cfg, logger)
	companionDone := make(chan struct{})
	go func() { defer close(companionDone); startCompanionWhenReady(ctx, cfg, logger) }()
	go maintainDashboard(ctx, server, limiter)
	// Wait for signal or error
	var desktopStop <-chan struct{}
	if desktopRun != nil {
		desktopStop = desktopRun.stop
	}
	var runErr error
	select {
	case <-desktopStop:
	case sig := <-sigChan:
		logger.Info("Received signal, shutting down gracefully", "signal", sig)
	case err := <-serverErr:
		logger.Error("Server failed", "error", err)
		if desktopRun != nil {
			runErr = err
		}
	}

	// Graceful shutdown sequence
	logger.Info("Shutting down...")

	cancel()
	<-companionDone
	shutdownServices(p, server)
	return runErr
}

func startDashboard(server *web.Server, cfg *config.Config, logger *slog.Logger) <-chan error {
	// Start web server in goroutine
	serverErr := make(chan error, 1)
	go func() {
		logger.Info("Starting web server", "port", cfg.Port)
		var err error
		if desktopRun == nil {
			err = server.Start()
		} else {
			err = server.StartDesktop(desktopRun.listener, desktopRun.ticket, cfg.AdminUser, cfg.AdminPass)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- fmt.Errorf("server error: %w", err)
		}
	}()

	return serverErr
}

func startCompanionWhenReady(ctx context.Context, cfg *config.Config, logger *slog.Logger) {
	if desktopRun != nil || !waitForServerReady(ctx, cfg.Port, 10*time.Second) || ctx.Err() != nil {
		return
	}
	if !cfg.TestMode {
		if err := writePortFile(cfg.Port); err != nil {
			logger.Debug("failed to write port discovery file", "error", err)
		}
	}
	if menubar.IsSupported() && menubar.SessionAvailable() {
		if err := startMenubarCompanion(cfg, logger); err != nil {
			logger.Warn("failed to start menubar companion", "error", err)
		}
	}
}

// Periodically return freed memory to the OS. On macOS, MADV_FREE pages
// are reclaimable but still counted in RSS. FreeOSMemory forces MADV_DONTNEED.
// Also evict stale rate limiter entries and expired session tokens to prevent memory growth.
func maintainDashboard(ctx context.Context, server *web.Server, loginRateLimiter *web.LoginRateLimiter) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			debug.FreeOSMemory()
			loginRateLimiter.EvictStaleEntries(5 * time.Minute)
			// Evict expired session tokens
			if sessions := server.GetSessionStore(); sessions != nil {
				sessions.EvictExpiredTokens()
			}
		}
	}
}

func shutdownServices(p *providerRuntime, server *web.Server) {
	cfg, logger := p.cfg, p.logger
	p.manager.StopAll()
	if desktopRun == nil {
		if err := stopMenubarProcess(cfg.TestMode); err != nil {
			logger.Warn("Failed to stop menubar companion", "error", err)
		}
	}

	// Give agent a moment to clean up
	time.Sleep(100 * time.Millisecond)

	// Shutdown server with timeout
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("Server shutdown error", "error", err)
	}
}
