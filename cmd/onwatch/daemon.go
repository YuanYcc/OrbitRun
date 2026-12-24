package main

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/update"
)

// shouldHandOffToLaunchd reports whether a CLI start on macOS should go through
// the installed LaunchAgent instead of starting a daemon of its own. The
// launchd job itself and foreground runs (--debug, --debugstdout) start
// normally: a foreground run is an explicit request for a process attached to
// this terminal.
func shouldHandOffToLaunchd(testMode, underLaunchd bool) bool {
	if runtime.GOOS != "darwin" || testMode || underLaunchd {
		return false
	}
	if hasFlag("--debug") || hasFlag("--debugstdout") {
		return false
	}
	return autostartInstalled()
}

func shouldDaemonize(debugMode, isDaemonChild, underLaunchd, inDocker bool) bool {
	return !debugMode && !isDaemonChild && !underLaunchd && !inDocker
}

// shouldWriteOwnPIDFile reports whether this process writes its own PID file.
// The daemonize parent writes it for its child; a launchd job has no such
// parent, so without this `onwatch status`/`stop`/`update` would not find it.
func shouldWriteOwnPIDFile(debugMode, underLaunchd bool) bool {
	return debugMode || underLaunchd
}

// testDaemonIsolationEnv returns environment overrides that confine a spawned
// test-binary daemon to throwaway state. It is empty for real onWatch builds,
// so production behaviour is unchanged.
func testDaemonIsolationEnv(exe string) []string {
	if !isTestBinary(exe) {
		return nil
	}
	dir, err := os.MkdirTemp("", "onwatch-test-daemon")
	if err != nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(dir, ".onwatch", "data"), 0o755); err != nil {
		slog.Warn("Cannot prepare isolated test data directory", "error", err)
	}
	// HOME is the home directory on Unix, USERPROFILE on Windows, and
	// LOCALAPPDATA holds the Windows PID directory.
	env := []string{
		"HOME=" + dir,
		"USERPROFILE=" + dir,
		"LOCALAPPDATA=" + dir,
		"ONWATCH_DB_PATH=" + filepath.Join(dir, "onwatch.db"),
	}
	if port, err := freeLocalPort(); err == nil {
		env = append(env, fmt.Sprintf("ONWATCH_PORT=%d", port))
	}
	return env
}

// freeLocalPort reserves and releases an ephemeral port, returning its number.
func freeLocalPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// scanningDefaultPortsAllowed gates the "kill whatever onwatch listens on the
// default port" fallbacks.
//
// Under `go test` that fallback SIGTERMs the developer's real running onWatch,
// because the production binary passes isOnwatchProcess. Tests that need the
// fallback bind their own random port and reach it through the PID-file path,
// which stays available. Always true for real onWatch builds.
var scanningDefaultPortsAllowed = func() bool {
	exe, err := os.Executable()
	if err != nil {
		return true
	}
	return !isTestBinary(exe)
}

// usingProductionPIDFile reports whether the PID file in effect is the real
// installation's. Tests that isolate pidFile into a temp dir are unaffected.
func usingProductionPIDFile() bool {
	return pidFile == initialPIDFilePath || pidFile == filepath.Join(defaultPIDDir(), "onwatch.pid")
}

// productionPIDFileOffLimits reports whether this process must ignore the real
// PID file.
//
// Under `go test`, a test that calls runStop/stopPreviousInstance without
// overriding the pidFile global reads the developer's real PID file and
// SIGTERMs their running onWatch. Always false for real onWatch builds.
var productionPIDFileOffLimits = func() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return isTestBinary(exe) && usingProductionPIDFile()
}

// isTestBinary reports whether the executable is a `go test` binary rather than
// a real onWatch build.
func isTestBinary(exe string) bool {
	base := filepath.Base(exe)
	return strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".test.exe")
}

// daemonize re-executes the current binary as a detached background process.
// The parent writes the child's PID to .onwatch.pid and exits.
func daemonize(cfg *config.Config) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path: %w", err)
	}

	// Resolve symlinks so re-exec works correctly
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return fmt.Errorf("failed to resolve executable path: %w", err)
	}

	// Open log file for child's stdout/stderr
	logName := ".onwatch.log"
	if cfg.TestMode {
		logName = ".onwatch-test.log"
	}
	logPath := filepath.Join(filepath.Dir(cfg.DBPath), logName)
	logFile, err := config.OpenRotatingLogFile(logPath)
	if err != nil {
		return fmt.Errorf("failed to open log file for daemon: %w", err)
	}

	// Build child command with same args
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = append(os.Environ(), "_ONWATCH_DAEMON=1")
	// Under `go test` os.Executable() is the test binary, and the child is
	// re-executed with the process-global os.Args that tests mutate. Such a
	// child has been observed reaching full daemon startup against the real
	// installation - production .env, port 9211, the production database, a
	// menubar companion - replacing the developer's running onWatch with a
	// stale test binary. Pin it to a scratch home, database and port so it
	// cannot reach production no matter which test spawned it. Duplicate keys
	// resolve to the last value, so these override the inherited ones.
	cmd.Env = append(cmd.Env, testDaemonIsolationEnv(exe)...)
	cmd.SysProcAttr = daemonSysProcAttr()

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return fmt.Errorf("failed to start daemon: %w", err)
	}

	// Write child PID and port
	childPID := cmd.Process.Pid
	if err := ensurePIDDir(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not create PID directory: %v\n", err)
	}
	pidContent := fmt.Sprintf("%d:%d", childPID, cfg.Port)
	if err := os.WriteFile(pidFile, []byte(pidContent), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not write PID file: %v\n", err)
	}

	logFile.Close()

	fmt.Printf("Daemon started (PID %d), logs: %s\n", childPID, logPath)
	fmt.Printf("Dashboard: http://localhost:%d\n", cfg.Port)
	_, dbErr := os.Stat(cfg.DBPath)
	for _, line := range startupNotices(cfg.IsDefaultPassword(), dbErr == nil, cfg.AdminUser, cfg.Host) {
		fmt.Println(line)
	}
	return nil
}

func prepareProcess(cfg *config.Config, testMode bool) bool {
	isDaemonChild := os.Getenv("_ONWATCH_DAEMON") == "1"
	// Write early diagnostic to stderr (inherited log file fd) BEFORE slog is configured.
	// If the daemon child crashes during init, this ensures the log file isn't empty.
	if isDaemonChild {
		fmt.Fprintf(os.Stderr, "daemon child started (PID %d)\n", os.Getpid())
	}

	// Auto-fix systemd unit file BEFORE stopping the previous instance.
	// When a post-update child runs this, the daemon-reload completes while
	// the parent is still alive (systemd tracks it). After the child kills
	// the parent below, systemd sees Restart=always and auto-starts the new binary.
	// No-op if not under systemd or already up to date.
	if desktopRun == nil {
		update.MigrateSystemdUnit(slog.Default())
	}

	// Stop any previous instance (parent does this, daemon child skips it).
	if desktopRun == nil && !isDaemonChild {
		stopPreviousInstance(cfg.Port, testMode)
		if err := stopMenubarProcess(testMode); err != nil {
			slog.Default().Warn("Failed to stop menubar companion", "error", err)
		}
	}

	return isDaemonChild
}
