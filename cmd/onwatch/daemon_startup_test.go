package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

// run() - _ONWATCH_DAEMON=1 startup error path

func TestRun_DaemonChildStartupError(t *testing.T) {
	t.Setenv("_ONWATCH_DAEMON", "1")
	t.Setenv("SYNTHETIC_API_KEY", "")
	t.Setenv("ZAI_API_KEY", "")
	t.Setenv("ANTHROPIC_TOKEN", "")
	t.Setenv("COPILOT_TOKEN", "")
	t.Setenv("CODEX_TOKEN", "")
	t.Setenv("ANTIGRAVITY_ENABLED", "")
	t.Setenv("ANTIGRAVITY_BASE_URL", "")
	t.Setenv("ANTIGRAVITY_CSRF_TOKEN", "")
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	// The data directory is created on demand now, so block it with a regular
	// file to keep exercising the "logging setup fails" path.
	if err := os.MkdirAll(filepath.Join(home, ".onwatch"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".onwatch", "data"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	setTestArgs(t, []string{"onwatch"})

	err := run()
	if err == nil {
		t.Fatal("expected error when daemon child startup fails")
	}
	if !strings.Contains(err.Error(), "failed to setup logging") && !strings.Contains(err.Error(), "server error") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// Subprocess-based tests for run() daemon child path

// TestDaemonChildRun_HelperProcess is a helper subprocess entry point.
// The actual test drives it via TestDaemonChildRun_DebugMode*.
func TestDaemonChildRun_HelperProcess(t *testing.T) {
	if os.Getenv("GO_DAEMON_HELPER") != "1" {
		return
	}

	mode := os.Getenv("DAEMON_HELPER_MODE")
	switch mode {
	case "debug_antigravity":
		// Run in debug mode with antigravity enabled - exercises daemon child path
		os.Args = []string{"onwatch", "--debug", "--test"}
		main()
		os.Exit(0)
	case "debug_synthetic":
		// Run in debug mode with synthetic key configured
		os.Args = []string{"onwatch", "--debug", "--test"}
		main()
		os.Exit(0)
	case "debug_all_providers":
		// Run with all providers to cover all agent init branches
		os.Args = []string{"onwatch", "--debug", "--test"}
		main()
		os.Exit(0)
	case "run_update_check":
		// Run update with an old version string so GitHub returns "update available"
		// Apply() will likely fail (binary not writable in test env) -> covers error path
		os.Args = []string{"onwatch", "update"}
		main() // This will try to apply update and likely fail
		os.Exit(0)
	case "run_update_error":
		// Run update command that will fail (non-dev version + bad network)
		os.Args = []string{"onwatch", "update"}
		main()
		os.Exit(0)
	case "debug_default_password":
		// Run with default password to trigger the warning branch
		os.Args = []string{"onwatch", "--debug", "--test"}
		main()
		os.Exit(0)
	case "debug_with_stored_password":
		// Run with pre-built DB that has stored password hash
		os.Args = []string{"onwatch", "--debug", "--test"}
		main()
		os.Exit(0)
	case "daemonize_test":
		// Run without _ONWATCH_DAEMON=1, without --debug -> triggers daemonize()
		// The parent will spawn a child and exit
		os.Args = []string{"onwatch"}
		main()
		os.Exit(0)
	case "debug_auto_tokens":
		// Run in debug mode with empty tokens but with credential files present
		// so auto-detection paths are hit
		os.Args = []string{"onwatch", "--debug", "--test"}
		main()
		os.Exit(0)
	case "server_error_test":
		// Bind a port first, then try to start run() on the same port.
		// The web server will fail to bind → serverErr path in run() is covered.
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			os.Exit(3)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		// Keep ln open so server can't bind - set the env var BEFORE calling main()
		_ = os.Setenv("ONWATCH_PORT", strconv.Itoa(port))
		// Bind the server to the exact address held above. The default
		// 0.0.0.0 would still succeed on Windows, which lets a wildcard bind
		// coexist with a 127.0.0.1 listener on the same port.
		_ = os.Setenv("ONWATCH_HOST", "127.0.0.1")
		os.Args = []string{"onwatch", "--debug", "--test"}
		main() // server fails to bind → serverErr → run() logs error and exits
		ln.Close()
		os.Exit(0)
	default:
		os.Exit(127)
	}
}

// runDaemonSubprocess starts a test subprocess in daemon/debug mode,
// waits briefly, then sends SIGINT and waits for exit.
//
// Callers sandbox the child with HOME, USERPROFILE and LOCALAPPDATA all set to
// a temp dir: os.UserHomeDir reads USERPROFILE on Windows and the Windows PID
// directory lives under LOCALAPPDATA, so HOME alone would leave a Windows
// child writing PID files into the real profile.
func runDaemonSubprocess(t *testing.T, env []string, waitMs int) {
	t.Helper()

	cmd := exec.Command(os.Args[0], "-test.run=TestDaemonChildRun_HelperProcess")
	cmd.Env = env

	if err := cmd.Start(); err != nil {
		t.Fatalf("start subprocess: %v", err)
	}

	time.Sleep(time.Duration(waitMs) * time.Millisecond)
	// Windows cannot deliver os.Interrupt to another process; stop it the way
	// onWatch itself does there (terminateProcess) instead of waiting out the
	// timeout below.
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		_ = cmd.Process.Kill()
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		cmd.Process.Kill()
		<-done
	}
	// The child is gone, but on Windows a terminated process can still have a
	// write in flight into its sandbox home. Empty that home here with retries
	// so t.TempDir's cleanup does not fail with "directory is not empty".
	cleanupDaemonSandbox(t, env)
}

// TestDaemonChildRun_DebugModeAntigravity starts a real daemon in debug mode
// using a subprocess, waits for it to start, then sends SIGTERM.
// This covers the large daemon startup path in run().
func TestDaemonChildRun_DebugModeAntigravity(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemon subprocess test in short mode")
	}

	home := t.TempDir()
	dbPath := filepath.Join(home, "onwatch.db")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	runDaemonSubprocess(t, append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=debug_antigravity",
		"_ONWATCH_DAEMON=1",
		"ANTIGRAVITY_ENABLED=true",
		"SYNTHETIC_API_KEY=",
		"ZAI_API_KEY=",
		"ANTHROPIC_TOKEN=",
		"COPILOT_TOKEN=",
		"CODEX_TOKEN=",
		"HOME="+home,
		"USERPROFILE="+home,
		"LOCALAPPDATA="+home,
		fmt.Sprintf("ONWATCH_PORT=%d", port),
		"ONWATCH_DB_PATH="+dbPath,
		"ONWATCH_ADMIN_PASS=testpass",
	), 500)
}

// TestDaemonChildRun_DebugModeSyntheticProvider covers the synthetic agent init branch.
func TestDaemonChildRun_DebugModeSyntheticProvider(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemon subprocess test in short mode")
	}

	home := t.TempDir()
	dbPath := filepath.Join(home, "onwatch.db")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	runDaemonSubprocess(t, append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=debug_synthetic",
		"_ONWATCH_DAEMON=1",
		"SYNTHETIC_API_KEY=syn_test_fake_key_1234567890",
		"ZAI_API_KEY=",
		"ANTHROPIC_TOKEN=",
		"COPILOT_TOKEN=",
		"CODEX_TOKEN=",
		"ANTIGRAVITY_ENABLED=",
		"HOME="+home,
		"USERPROFILE="+home,
		"LOCALAPPDATA="+home,
		fmt.Sprintf("ONWATCH_PORT=%d", port),
		"ONWATCH_DB_PATH="+dbPath,
		"ONWATCH_ADMIN_PASS=testpass",
	), 500)
}

// TestDaemonChildRun_DebugModeAllProviders covers all agent/tracker init branches.
func TestDaemonChildRun_DebugModeAllProviders(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemon subprocess test in short mode")
	}

	home := t.TempDir()
	dbPath := filepath.Join(home, "onwatch.db")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	runDaemonSubprocess(t, append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=debug_all_providers",
		"_ONWATCH_DAEMON=1",
		"SYNTHETIC_API_KEY=syn_test_fake_key_1234567890",
		"ZAI_API_KEY=zai-fake-key-for-testing",
		"ZAI_BASE_URL=https://api.z.ai/api",
		"ANTHROPIC_TOKEN=fake-anthropic-token",
		"COPILOT_TOKEN=fake-copilot-token",
		"CODEX_TOKEN=fake-codex-token",
		"ANTIGRAVITY_ENABLED=true",
		"HOME="+home,
		"USERPROFILE="+home,
		"LOCALAPPDATA="+home,
		fmt.Sprintf("ONWATCH_PORT=%d", port),
		"ONWATCH_DB_PATH="+dbPath,
		"ONWATCH_ADMIN_PASS=testpass",
		"ONWATCH_LOG_LEVEL=warn",
	), 800)
}

// run() daemon mode with different log levels to cover switch branches

func TestDaemonChildRun_DebugModeLogLevels(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemon subprocess test in short mode")
	}

	home := t.TempDir()
	dbPath := filepath.Join(home, "onwatch.db")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	for _, logLevel := range []string{"debug", "warn", "error"} {
		logLevel := logLevel
		t.Run("log_level_"+logLevel, func(t *testing.T) {
			runDaemonSubprocess(t, append(os.Environ(),
				"GO_DAEMON_HELPER=1",
				"DAEMON_HELPER_MODE=debug_antigravity",
				"_ONWATCH_DAEMON=1",
				"ANTIGRAVITY_ENABLED=true",
				"SYNTHETIC_API_KEY=",
				"ZAI_API_KEY=",
				"ANTHROPIC_TOKEN=",
				"COPILOT_TOKEN=",
				"CODEX_TOKEN=",
				"HOME="+home,
				"USERPROFILE="+home,
				"LOCALAPPDATA="+home,
				fmt.Sprintf("ONWATCH_PORT=%d", port),
				"ONWATCH_DB_PATH="+dbPath,
				"ONWATCH_ADMIN_PASS=testpass",
				"ONWATCH_LOG_LEVEL="+logLevel,
			), 400)
		})
	}
}

// TestDaemonChildRun_AutoTokenDetection covers the AnthropicAutoToken and
// CodexAutoToken detection paths in run() by providing credential files but
// NOT setting the token env vars.
func TestDaemonChildRun_AutoTokenDetection(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemon subprocess test in short mode")
	}

	home := t.TempDir()
	dbPath := filepath.Join(home, "onwatch.db")

	// Create .claude/.credentials.json for anthropic auto-detect
	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o700); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}
	credsJSON := `{"claudeAiOauth":{"accessToken":"auto-detected-for-test"}}`
	if err := os.WriteFile(filepath.Join(claudeDir, ".credentials.json"), []byte(credsJSON), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	// Create CODEX_HOME/auth.json for codex auto-detect
	codexHome := filepath.Join(home, "codex")
	if err := os.MkdirAll(codexHome, 0o755); err != nil {
		t.Fatalf("mkdir codex: %v", err)
	}
	authJSON := `{"tokens":{"access_token":"codex-auto-for-test"}}`
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	runDaemonSubprocess(t, append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=debug_auto_tokens",
		"_ONWATCH_DAEMON=1",
		// Empty token vars -> triggers auto-detection
		"ANTHROPIC_TOKEN=",
		"CODEX_TOKEN=",
		"SYNTHETIC_API_KEY=",
		"ZAI_API_KEY=",
		"COPILOT_TOKEN=",
		"ANTIGRAVITY_ENABLED=true", // Need at least one provider
		"HOME="+home,
		"USERPROFILE="+home,
		"LOCALAPPDATA="+home,
		"CODEX_HOME="+codexHome,
		fmt.Sprintf("ONWATCH_PORT=%d", port),
		"ONWATCH_DB_PATH="+dbPath,
		"ONWATCH_ADMIN_PASS=testpass",
		// Disable keychain lookup (empty PATH for this test)
		// Note: Can't set PATH="" in subprocess as it breaks exec
	), 500)
}

// TestDaemonChildRun_MigrateDBPath exercises the migrateDBLocation path (no explicit DB).
func TestDaemonChildRun_MigrateDBPath(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemon subprocess test in short mode")
	}

	home := t.TempDir()
	// Do NOT set ONWATCH_DB_PATH -> DBPathExplicit=false -> migrateDBLocation is called

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	runDaemonSubprocess(t, append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=debug_antigravity",
		"_ONWATCH_DAEMON=1",
		"ANTIGRAVITY_ENABLED=true",
		"SYNTHETIC_API_KEY=",
		"ZAI_API_KEY=",
		"ANTHROPIC_TOKEN=",
		"COPILOT_TOKEN=",
		"CODEX_TOKEN=",
		"HOME="+home,
		"USERPROFILE="+home,
		"LOCALAPPDATA="+home,
		fmt.Sprintf("ONWATCH_PORT=%d", port),
		"ONWATCH_ADMIN_PASS=testpass",
		// No ONWATCH_DB_PATH -> uses default -> DBPathExplicit=false -> migrateDBLocation
	), 500)
}

// TestDaemonChildRun_DefaultPassword exercises the IsDefaultPassword warning branch.
func TestDaemonChildRun_DefaultPassword(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemon subprocess test in short mode")
	}

	home := t.TempDir()
	dbPath := filepath.Join(home, "onwatch.db")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	// Don't set ONWATCH_ADMIN_PASS -> uses default password -> triggers warning
	runDaemonSubprocess(t, append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=debug_default_password",
		"_ONWATCH_DAEMON=1",
		"ANTIGRAVITY_ENABLED=true",
		"SYNTHETIC_API_KEY=",
		"ZAI_API_KEY=",
		"ANTHROPIC_TOKEN=",
		"COPILOT_TOKEN=",
		"CODEX_TOKEN=",
		"HOME="+home,
		"USERPROFILE="+home,
		"LOCALAPPDATA="+home,
		fmt.Sprintf("ONWATCH_PORT=%d", port),
		"ONWATCH_DB_PATH="+dbPath,
		// No ONWATCH_ADMIN_PASS -> default password
	), 400)
}

// TestDaemonChildRun_WithAntigravityManualURL exercises the manual Antigravity config path.
func TestDaemonChildRun_WithAntigravityManualURL(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemon subprocess test in short mode")
	}

	home := t.TempDir()
	dbPath := filepath.Join(home, "onwatch.db")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	runDaemonSubprocess(t, append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=debug_antigravity",
		"_ONWATCH_DAEMON=1",
		"ANTIGRAVITY_ENABLED=true",
		"ANTIGRAVITY_BASE_URL=https://localhost:9999",
		"ANTIGRAVITY_CSRF_TOKEN=fake-csrf-token",
		"SYNTHETIC_API_KEY=",
		"ZAI_API_KEY=",
		"ANTHROPIC_TOKEN=",
		"COPILOT_TOKEN=",
		"CODEX_TOKEN=",
		"HOME="+home,
		"USERPROFILE="+home,
		"LOCALAPPDATA="+home,
		fmt.Sprintf("ONWATCH_PORT=%d", port),
		"ONWATCH_DB_PATH="+dbPath,
		"ONWATCH_ADMIN_PASS=testpass",
	), 400)
}

// initEncryptionSalt() - coverage via subprocess (salt generation path)

// TestDaemonChildRun_DebugModeAllProvidersWithCopilot covers copilot agent init.
func TestDaemonChildRun_DebugModeAllProvidersWithCopilot(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemon subprocess test in short mode")
	}

	home := t.TempDir()
	dbPath := filepath.Join(home, "onwatch.db")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	runDaemonSubprocess(t, append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=debug_all_providers",
		"_ONWATCH_DAEMON=1",
		"SYNTHETIC_API_KEY=syn_test_fake_key_12345",
		"ZAI_API_KEY=zai-test-key",
		"ANTHROPIC_TOKEN=anth-test-token",
		"COPILOT_TOKEN=copilot-test-token",
		"CODEX_TOKEN=codex-test-token",
		"ANTIGRAVITY_ENABLED=true",
		"HOME="+home,
		"USERPROFILE="+home,
		"LOCALAPPDATA="+home,
		fmt.Sprintf("ONWATCH_PORT=%d", port),
		"ONWATCH_DB_PATH="+dbPath,
		"ONWATCH_ADMIN_PASS=testpass",
		"ONWATCH_LOG_LEVEL=debug",
	), 800)
}

// run() - server error path via subprocess (server can't bind to busy port)

// TestDaemonChildRun_ServerError starts a daemon subprocess where the port
// is already in use, causing the web server to fail immediately.
// This covers the serverErr channel path in run().
func TestDaemonChildRun_ServerError(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping server error subprocess test in short mode")
	}

	home := t.TempDir()
	dbPath := filepath.Join(home, "onwatch.db")

	// The subprocess will bind the port itself (via server_error_test mode)
	// and then send SIGTERM to itself after server fails - we use runDaemonSubprocess
	// which sends SIGINT to trigger graceful shutdown.
	runDaemonSubprocess(t, append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=server_error_test",
		"_ONWATCH_DAEMON=1",
		"ANTIGRAVITY_ENABLED=true",
		"SYNTHETIC_API_KEY=",
		"ZAI_API_KEY=",
		"ANTHROPIC_TOKEN=",
		"COPILOT_TOKEN=",
		"CODEX_TOKEN=",
		"HOME="+home,
		"USERPROFILE="+home,
		"LOCALAPPDATA="+home,
		"ONWATCH_DB_PATH="+dbPath,
		"ONWATCH_ADMIN_PASS=testpass",
		// ONWATCH_PORT is set by the subprocess itself (server_error_test mode)
	), 2000) // wait 2s for server to fail, then send SIGINT
}

// run() - coverage for "fixExplicitDBPath" redirect branch (explicit path
//         smaller than canonical -> redirect to canonical)

func TestDaemonChildRun_FixExplicitDBPath(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemon subprocess test in short mode")
	}

	home := t.TempDir()

	// Create canonical DB with data
	canonicalDir := filepath.Join(home, ".onwatch", "data")
	if err := os.MkdirAll(canonicalDir, 0o755); err != nil {
		t.Fatalf("mkdir canonical: %v", err)
	}
	canonicalDB := filepath.Join(canonicalDir, "onwatch.db")
	// Write some non-trivial data so canonical is "larger"
	if err := os.WriteFile(canonicalDB, make([]byte, 1024), 0o600); err != nil {
		t.Fatalf("write canonical db: %v", err)
	}

	// Create explicit DB path with less data (triggers redirect)
	explicitDB := filepath.Join(home, "explicit.db")
	if err := os.WriteFile(explicitDB, []byte("small"), 0o600); err != nil {
		t.Fatalf("write explicit db: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	runDaemonSubprocess(t, append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=debug_antigravity",
		"_ONWATCH_DAEMON=1",
		"ANTIGRAVITY_ENABLED=true",
		"SYNTHETIC_API_KEY=",
		"ZAI_API_KEY=",
		"ANTHROPIC_TOKEN=",
		"COPILOT_TOKEN=",
		"CODEX_TOKEN=",
		"HOME="+home,
		"USERPROFILE="+home,
		"LOCALAPPDATA="+home,
		fmt.Sprintf("ONWATCH_PORT=%d", port),
		"ONWATCH_DB_PATH="+explicitDB, // explicit path → DBPathExplicit=true → fixExplicitDBPath
		"ONWATCH_ADMIN_PASS=testpass",
	), 600)
}

// run() - in-process daemon child that fails on server bind
// This covers database setup, agent creation, and server error path.

func TestRun_InProcessDaemonChild_ServerBindFails(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	// Occupy a port on 0.0.0.0 so the server (which binds 0.0.0.0:port) fails
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// Set up env for daemon child mode with antigravity only (no API keys needed)
	t.Setenv("_ONWATCH_DAEMON", "1")
	t.Setenv("ANTIGRAVITY_ENABLED", "true")
	t.Setenv("ANTIGRAVITY_BASE_URL", "")
	t.Setenv("ANTIGRAVITY_CSRF_TOKEN", "")
	t.Setenv("SYNTHETIC_API_KEY", "")
	t.Setenv("ZAI_API_KEY", "")
	t.Setenv("ANTHROPIC_TOKEN", "")
	t.Setenv("COPILOT_TOKEN", "")
	t.Setenv("CODEX_TOKEN", "")
	t.Setenv("ONWATCH_DB_PATH", dbPath)
	t.Setenv("ONWATCH_ADMIN_PASS", "testpass123")
	t.Setenv("ONWATCH_PORT", strconv.Itoa(port))
	t.Setenv("ONWATCH_LOG_LEVEL", "error")
	testhome.SetTestHome(t, tmpDir)

	oldPIDFile := pidFile
	oldPIDDir := pidDir
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch-test.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	setTestArgs(t, []string{"onwatch", "--debug", "--test"})

	// run() should start, create DB, create agents, then fail on server bind
	// The server error triggers the select case, then graceful shutdown occurs.
	// Use a goroutine with timeout since run() blocks.
	done := make(chan error, 1)
	go func() {
		done <- run()
	}()

	select {
	case err := <-done:
		// run() returned - either due to server error or other error
		if err != nil {
			t.Logf("run() returned error (expected for port conflict): %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("run() did not complete within 10 seconds")
	}
}

// run() - in-process daemon child with all providers configured
// This exercises more agent/tracker creation branches.

func TestRun_InProcessDaemonChild_AllProviders(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	// Occupy a port on 0.0.0.0 so the server fails to bind
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	t.Setenv("_ONWATCH_DAEMON", "1")
	t.Setenv("SYNTHETIC_API_KEY", "syn_test123")
	t.Setenv("ZAI_API_KEY", "zai_test123")
	t.Setenv("ANTHROPIC_TOKEN", "anth_test123")
	t.Setenv("COPILOT_TOKEN", "cop_test123")
	t.Setenv("CODEX_TOKEN", "codex_test123")
	t.Setenv("ANTIGRAVITY_ENABLED", "true")
	t.Setenv("ANTIGRAVITY_BASE_URL", "")
	t.Setenv("ANTIGRAVITY_CSRF_TOKEN", "")
	t.Setenv("ONWATCH_DB_PATH", dbPath)
	t.Setenv("ONWATCH_ADMIN_PASS", "testpass456")
	t.Setenv("ONWATCH_PORT", strconv.Itoa(port))
	t.Setenv("ONWATCH_LOG_LEVEL", "error")
	testhome.SetTestHome(t, tmpDir)

	oldPIDFile := pidFile
	oldPIDDir := pidDir
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch-test.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	setTestArgs(t, []string{"onwatch", "--debug", "--test"})

	done := make(chan error, 1)
	go func() {
		done <- run()
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Logf("run() returned error (expected): %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("run() did not complete within 10 seconds")
	}
}
