package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/redact"
)

// dualHandler fans out log records to two slog handlers:
// a file handler (full verbosity) and a stdout handler (warn/error only).
// Used in --debug mode so systemd/journald stays clean while .onwatch.log gets everything.
type dualHandler struct {
	file   slog.Handler
	stdout slog.Handler
}

func (d dualHandler) Enabled(_ context.Context, level slog.Level) bool {
	return d.file.Enabled(context.Background(), level) || d.stdout.Enabled(context.Background(), level)
}

func (d dualHandler) Handle(ctx context.Context, r slog.Record) error {
	var fileErr, stdoutErr error
	if d.file.Enabled(ctx, r.Level) {
		fileErr = d.file.Handle(ctx, r.Clone())
	}
	if d.stdout.Enabled(ctx, r.Level) {
		stdoutErr = d.stdout.Handle(ctx, r)
	}
	return errors.Join(fileErr, stdoutErr)
}

func (d dualHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return dualHandler{file: d.file.WithAttrs(attrs), stdout: d.stdout.WithAttrs(attrs)}
}

func (d dualHandler) WithGroup(name string) slog.Handler {
	return dualHandler{file: d.file.WithGroup(name), stdout: d.stdout.WithGroup(name)}
}

func configureLogging(cfg *config.Config) (*slog.Logger, func(), error) {
	logWriter, err := cfg.LogWriter()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to setup logging: %w", err)
	}
	previous := slog.Default()
	closeLogs := func() {
		slog.SetDefault(previous)
		if closer, ok := logWriter.(interface{ Close() error }); ok && logWriter != os.Stdout && logWriter != os.Stderr {
			if err := closer.Close(); err != nil {
				previous.Warn("Failed to close log file", "error", err)
			}
		}
	}

	// Parse log level
	var logLevel slog.Level
	switch cfg.LogLevel {
	case "debug":
		logLevel = slog.LevelDebug
	case "warn":
		logLevel = slog.LevelWarn
	case "error":
		logLevel = slog.LevelError
	default:
		logLevel = slog.LevelInfo
	}

	// Primary handler: writes to log file (or stdout for --debugstdout/Docker)
	handlerOpts := &slog.HandlerOptions{Level: logLevel}
	var fileHandler slog.Handler
	if cfg.LogFormat == "json" {
		fileHandler = slog.NewJSONHandler(logWriter, handlerOpts)
	} else {
		fileHandler = slog.NewTextHandler(logWriter, handlerOpts)
	}
	fileHandler = redact.Wrap(fileHandler)

	var logger *slog.Logger
	if cfg.DebugMode && !cfg.DebugStdout && !cfg.IsDockerEnvironment() {
		// --debug mode: file gets full logs, stdout gets only warn/error
		stdoutOpts := &slog.HandlerOptions{Level: slog.LevelWarn}
		var stdoutHandler slog.Handler
		if cfg.LogFormat == "json" {
			stdoutHandler = slog.NewJSONHandler(os.Stdout, stdoutOpts)
		} else {
			stdoutHandler = slog.NewTextHandler(os.Stdout, stdoutOpts)
		}
		stdoutHandler = redact.Wrap(stdoutHandler)
		logger = slog.New(dualHandler{file: fileHandler, stdout: stdoutHandler})
	} else {
		logger = slog.New(fileHandler)
	}
	slog.SetDefault(logger)

	logger.Info("Runtime startup",
		"pid", os.Getpid(),
		"port", cfg.Port,
		"db_path", cfg.DBPath,
		"debug", cfg.DebugMode,
		"test_mode", cfg.TestMode,
		"log_format", cfg.LogFormat,
	)

	return logger, closeLogs, nil
}
