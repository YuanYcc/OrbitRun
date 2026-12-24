package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/config"
)

// TestDaemonize_ViaSubprocess exercises the daemonize() function by running
// without _ONWATCH_DAEMON=1 and without --debug, which triggers daemonize().
func TestDaemonize_ViaSubprocess(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping daemonize subprocess test in short mode")
	}

	home := t.TempDir()
	dbDir := filepath.Join(home, ".onwatch", "data")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatalf("mkdir db dir: %v", err)
	}
	dbPath := filepath.Join(dbDir, "onwatch.db")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	cmd := exec.Command(os.Args[0], "-test.run=TestDaemonChildRun_HelperProcess")
	cmd.Env = append(os.Environ(),
		"GO_DAEMON_HELPER=1",
		"DAEMON_HELPER_MODE=daemonize_test",
		// No _ONWATCH_DAEMON=1 -> triggers daemonize()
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
	)

	if err := cmd.Start(); err != nil {
		t.Fatalf("start subprocess: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		// Subprocess should exit after spawning daemon child
		_ = err
	case <-time.After(10 * time.Second):
		cmd.Process.Kill()
		<-done
		t.Log("subprocess timed out - daemon may have started but took too long")
	}

	// Kill any spawned daemon children. The PID file goes to the child's
	// defaultPIDDir (not dbDir): $HOME/.onwatch on Unix, %LOCALAPPDATA%\onwatch
	// on Windows.
	pidPath := filepath.Join(home, ".onwatch", "onwatch.pid")
	if runtime.GOOS == "windows" {
		pidPath = filepath.Join(home, "onwatch", "onwatch.pid")
	}
	if data, err := os.ReadFile(pidPath); err == nil {
		if pid, err := strconv.Atoi(strings.Split(strings.TrimSpace(string(data)), ":")[0]); err == nil && pid > 0 {
			if proc, err := os.FindProcess(pid); err == nil {
				proc.Kill()
			}
			// The daemon holds its log file (inside home) open as stdout, and
			// Windows cannot delete an open file, so wait for it to exit before
			// t.TempDir cleanup. It is not our child, so poll instead of Wait.
			deadline := time.Now().Add(5 * time.Second)
			for processAlive(pid) && time.Now().Before(deadline) {
				time.Sleep(50 * time.Millisecond)
			}
		}
	}
	cleanupDaemonSandbox(t, cmd.Env)
}

func TestDaemonize_SuccessAndLogOpenError(t *testing.T) {
	oldPIDFile := pidFile
	oldArgs := os.Args
	pidFile = filepath.Join(t.TempDir(), "onwatch-daemon.pid")
	t.Cleanup(func() {
		pidFile = oldPIDFile
		os.Args = oldArgs
	})

	t.Run("success", func(t *testing.T) {
		tmp := t.TempDir()
		dbPath := filepath.Join(tmp, "data", "onwatch.db")
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			t.Fatalf("mkdir db dir: %v", err)
		}

		t.Setenv("GO_WANT_DAEMON_HELPER", "1")
		os.Args = []string{oldArgs[0], "-test.run=TestDaemonizeHelperProcess"}

		cfg := &config.Config{
			DBPath:    dbPath,
			Port:      9211,
			TestMode:  true,
			AdminUser: "admin",
			AdminPass: "test",
		}

		out := captureStdout(t, func() {
			if err := daemonize(cfg); err != nil {
				t.Fatalf("daemonize error: %v", err)
			}
		})
		if !strings.Contains(out, "Daemon started (PID") {
			t.Fatalf("unexpected daemonize output: %s", out)
		}

		// Reap the spawned child. It is confined to scratch state, but without
		// this it outlives the test run as a stray process.
		t.Cleanup(func() {
			data, err := os.ReadFile(pidFile)
			if err != nil {
				return
			}
			if pid := parsePIDContent(string(data)); pid > 0 && pid != os.Getpid() {
				// stopProcess, not SIGTERM: Windows cannot deliver signals.
				// The child holds the log in tmp open as stdout and Windows
				// cannot delete an open file, so wait for it to exit before
				// tmp is removed. It is not our child, so poll instead of Wait.
				stopProcess(pid)
				deadline := time.Now().Add(5 * time.Second)
				for processAlive(pid) && time.Now().Before(deadline) {
					time.Sleep(50 * time.Millisecond)
				}
			}
		})

		if _, err := os.Stat(pidFile); err != nil {
			t.Fatalf("pid file should exist: %v", err)
		}
		logPath := filepath.Join(filepath.Dir(dbPath), ".onwatch-test.log")
		if _, err := os.Stat(logPath); err != nil {
			t.Fatalf("daemon log file should exist: %v", err)
		}
	})

	t.Run("open log file error", func(t *testing.T) {
		t.Setenv("GO_WANT_DAEMON_HELPER", "1")
		os.Args = []string{oldArgs[0], "-test.run=TestDaemonizeHelperProcess"}

		// The log directory is created on demand now; a regular file in its
		// place is the one thing that still makes opening the log fail.
		blocker := filepath.Join(t.TempDir(), "blocker")
		if err := os.WriteFile(blocker, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		cfg := &config.Config{
			DBPath:   filepath.Join(blocker, "nested", "onwatch.db"),
			Port:     9211,
			TestMode: true,
		}

		err := daemonize(cfg)
		if err == nil || !strings.Contains(err.Error(), "failed to open log file for daemon") {
			t.Fatalf("expected log open error, got %v", err)
		}
	})
}

func TestDaemonizeHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_DAEMON_HELPER") != "1" {
		return
	}
	os.Exit(0)
}
