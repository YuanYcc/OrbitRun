package main

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/service"
)

// version is stamped at build time via -ldflags "-X main.version=...".
// The root VERSION file remains the single source of truth: app.sh, flake.nix,
// the Dockerfile and the release workflows all read it and pass it through.
// A bare `go build ./cmd/onwatch` with no ldflags reports "dev".
var version = "dev"

func main() {
	if runStandaloneCommand() {
		return
	}
	if len(os.Args) == 1 && launchDesktopIfBuilt() {
		return
	}
	if err := runWithCrashCapture(); err != nil {
		if !errors.Is(err, errCodexProfileRefreshAborted) {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}

		// On Windows, if the error is about missing configuration and we're likely
		// running from a double-click (no arguments), show installation instructions
		// and wait for user input before closing the window.
		if runtime.GOOS == "windows" && len(os.Args) == 1 {
			if strings.Contains(err.Error(), "provider must be configured") {
				fmt.Fprintln(os.Stderr, "")
				fmt.Fprintln(os.Stderr, "To set up OrbitRun, run the PowerShell installer:")
				fmt.Fprintln(os.Stderr, "  irm https://raw.githubusercontent.com/YuanYcc/OrbitRun/main/install.ps1 | iex")
				fmt.Fprintln(os.Stderr, "")
				fmt.Fprintln(os.Stderr, "Or download install.bat from GitHub releases and double-click it.")
				fmt.Fprintln(os.Stderr, "")
				fmt.Fprint(os.Stderr, "Press Enter to exit...")
				bufio.NewReader(os.Stdin).ReadBytes('\n')
			}
		}
		os.Exit(1)
	}
}

func runWithCrashCapture() (err error) {
	defer func() {
		if r := recover(); r != nil {
			stack := string(debug.Stack())
			slog.Error("Fatal panic", "panic", r, "stack", stack)
			fmt.Fprintf(os.Stderr, "Fatal panic: %v\n%s\n", r, stack)
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return run()
}

func run() error {
	// Detect test mode early and configure PID file for isolation
	testMode := hasFlag("--test")
	if testMode {
		pidFile = filepath.Join(pidDir, "onwatch-test.pid")
	}

	if handled, err := dispatchCommand(testMode); handled {
		return err
	}
	// Before loading provider credentials or taking over the PID file, hand
	// production starts to the installed LaunchAgent. The launchd job itself
	// still takes over from a previous standalone instance.
	underLaunchd := service.UnderSupervisor()
	if desktopRun == nil && shouldHandOffToLaunchd(testMode, underLaunchd) {
		if err := loadLaunchAgent(); err != nil {
			return fmt.Errorf("start via launchd: %w", err)
		}
		fmt.Println("OrbitRun is running (managed by launchd)")
		return nil
	}

	// Memory tuning: GOMEMLIMIT triggers MADV_DONTNEED which actually shrinks RSS.
	// Without this, Go uses MADV_FREE on macOS - pages are reclaimable but still
	// counted in RSS, causing a permanent ratchet effect.
	debug.SetMemoryLimit(40 * 1024 * 1024) // 40 MiB soft limit
	debug.SetGCPercent(50)                 // GC at 50% heap growth (default 100)

	cfg, err := loadRuntimeConfig()
	if err != nil {
		return err
	}
	profiles := detectProviderProfiles(cfg)
	isDaemonChild := prepareProcess(cfg, testMode)
	detectLocalProviders(cfg)

	// Daemonize: if not in debug mode, not already the daemon child, not
	// supervised by launchd, and NOT in Docker, fork.
	// Docker containers should always run in foreground mode (logs to stdout)
	if shouldDaemonize(cfg.DebugMode, isDaemonChild, underLaunchd, cfg.IsDockerEnvironment()) {
		printBanner(cfg, version)
		return daemonize(cfg)
	}

	// From here on, we are either the daemon child or running in --debug mode.

	// In daemon mode, the parent already wrote the PID file with our PID.
	// In debug mode - and under launchd, where there is no parent - we write
	// our own, so `onwatch status`, `onwatch stop` and `onwatch update` can
	// find the running instance.
	if desktopRun == nil && shouldWriteOwnPIDFile(cfg.DebugMode, underLaunchd) {
		if err := writePIDFile(cfg.Port); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not write PID file: %v\n", err)
		}
	}
	if desktopRun == nil {
		defer removePIDFile()
	}

	logger, closeLogs, err := configureLogging(cfg)
	if err != nil {
		return err
	}
	defer closeLogs()

	// Print startup banner (only in debug/foreground mode)
	if cfg.DebugMode {
		printBanner(cfg, version)
	}

	db, err := openRuntimeStore(cfg, logger)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("Database close error", "error", err)
		}

		logger.Info("Shutdown complete")
	}()
	if err := configureDashboardAuth(cfg, db, logger); err != nil {
		return err
	}
	restoreRuntimeSettings(cfg, db, logger)

	providers := newProviderRuntime(cfg, db, logger, profiles)
	handler := providers.dashboardHandler()
	server, limiter, err := newDashboardServer(cfg, handler, logger)
	if err != nil {
		return err
	}
	return serve(providers, server, limiter)
}
