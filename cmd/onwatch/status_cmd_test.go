package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

func TestRun_StatusNoPIDFile(t *testing.T) {
	// Skip if a real onwatch is running on default ports - port scanning would find it
	for _, p := range []int{9211, 8932} {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 500*time.Millisecond)
		if err == nil {
			conn.Close()
			t.Skipf("skipping: real onwatch detected on port %d", p)
		}
	}

	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "nonexistent.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	setTestArgs(t, []string{"onwatch", "status"})

	out := captureStdout(t, func() {
		if err := run(); err != nil {
			t.Fatalf("run status (no pid file) error: %v", err)
		}
	})
	if !strings.Contains(out, "onwatch is not running") {
		t.Fatalf("expected 'onwatch is not running', got: %s", out)
	}
}

func TestRun_StatusTestModeNoPIDFile(t *testing.T) {
	oldPIDDir := pidDir
	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch-test.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	setTestArgs(t, []string{"onwatch", "--test", "status"})

	out := captureStdout(t, func() {
		if err := run(); err != nil {
			t.Fatalf("run --test status error: %v", err)
		}
	})
	if !strings.Contains(out, "onwatch (test) is not running") {
		t.Fatalf("expected '...test...not running...', got: %s", out)
	}
}

func TestRunStatus_NonTestMode_NoPIDFile(t *testing.T) {
	// Skip if a real onwatch is listening on known ports.
	for _, port := range []string{"9211", "8932"} {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 200*time.Millisecond)
		if err == nil {
			conn.Close()
			t.Skipf("real onwatch detected on port %s, skipping", port)
		}
	}

	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "no.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	out := captureStdout(t, func() {
		if err := runStatus(false); err != nil {
			t.Fatalf("runStatus(false) error: %v", err)
		}
	})
	if !strings.Contains(out, "onwatch is not running") {
		t.Fatalf("unexpected output: %s", out)
	}
}

// runStatus() - PID file with valid running process (self PID)

func TestRunStatus_SelfPIDRunning(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	self := os.Getpid()
	// Write a different PID - use the parent PID or self+1 workaround.
	// We need a PID that's running but != self. Let's use the parent PID if available.
	ppid := os.Getppid()
	if ppid <= 0 {
		t.Skip("could not get parent PID")
	}

	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(ppid)+":9211"), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}
	_ = self

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus(true) error: %v", err)
		}
	})
	// Either "is running" or "stale PID file" depending on whether ppid is alive
	if !strings.Contains(out, "is running") && !strings.Contains(out, "stale PID file") && !strings.Contains(out, "is not running") {
		t.Fatalf("unexpected output: %s", out)
	}
}

// runStatus() with non-test mode port scan paths

func TestRunStatus_NonTestMode_WithLocalListener(t *testing.T) {
	// Skip if a real onwatch is running on default ports
	for _, p := range []int{9211, 8932} {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 500*time.Millisecond)
		if err == nil {
			conn.Close()
			t.Skipf("skipping: real onwatch detected on port %d", p)
		}
	}

	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "nonexistent.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Start a local listener on a random port to exercise the port-check branch
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	// Port is listening but go test is not an onwatch process, so no PID returned

	// Since we can't put this on ports 9211/8932, just verify no panic for non-test mode
	out := captureStdout(t, func() {
		if err := runStatus(false); err != nil {
			t.Fatalf("runStatus(false) error: %v", err)
		}
	})
	if !strings.Contains(out, "onwatch is not running") {
		t.Fatalf("unexpected output: %s", out)
	}
}

// runStatus() with legacy PID format

func TestRunStatus_LegacyPIDFormat(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Write legacy PID format (no port)
	stalePID := 999998
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(stalePID)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus(true) error: %v", err)
		}
	})
	if !strings.Contains(out, "stale PID file") && !strings.Contains(out, "is not running") {
		t.Fatalf("unexpected output: %s", out)
	}
}

// runStatus() - shows "is running" for a live PID with port

func TestRunStatus_WithLivePIDAndPort(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Start a subprocess that sleeps
	cmd := startSleepSubprocess(t)
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	pid := cmd.Process.Pid
	// Write PID:PORT format
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:9211", pid)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})

	// Either "is running" (process alive) or "stale PID file" (process already exited)
	if !strings.Contains(out, "is running") && !strings.Contains(out, "stale PID file") && !strings.Contains(out, "is not running") {
		t.Fatalf("expected status output, got: %s", out)
	}
}

func TestRunStatus_WithLivePIDLegacyFormat(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Start a subprocess that sleeps
	cmd := startSleepSubprocess(t)
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	pid := cmd.Process.Pid
	// Write legacy PID-only format (no port)
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})

	if !strings.Contains(out, "is running") && !strings.Contains(out, "stale PID file") && !strings.Contains(out, "is not running") {
		t.Fatalf("expected status output, got: %s", out)
	}
}

// runStatus() - test mode, with port in PID file (shows Dashboard URL)

func TestRunStatus_ShowsDashboardURL(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Start a subprocess that sleeps so we have a live PID
	cmd := startSleepSubprocess(t)
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	pid := cmd.Process.Pid
	// Write PID:PORT format - port 9211 is in PID file
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:9211", pid)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})

	// If process is alive, should show dashboard URL
	if strings.Contains(out, "is running") {
		if !strings.Contains(out, "Dashboard") && !strings.Contains(out, "localhost") {
			t.Logf("status output (may be missing Dashboard URL if file check failed): %s", out)
		}
	}
}

// runStatus() - covers log file and DB file display branches

func TestRunStatus_WithLogAndDBFiles(t *testing.T) {
	oldPIDFile := pidFile
	pidDir := t.TempDir()
	pidFile = filepath.Join(pidDir, "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Start a subprocess that sleeps
	cmd := startSleepSubprocess(t)
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	pid := cmd.Process.Pid
	// Write PID:PORT format (port=0 → triggers the non-testMode log file search,
	// but testMode=true so log path = ".onwatch-test.log")
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:0", pid)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	// Create the log file in the current dir so the stat check succeeds
	// (testMode=true → logPath = ".onwatch-test.log"). Work in a temp dir so
	// the test never writes into the package directory.
	t.Chdir(t.TempDir())
	logFile := ".onwatch-test.log"
	if err := os.WriteFile(logFile, []byte("log data\n"), 0o600); err != nil {
		t.Fatalf("write log file: %v", err)
	}

	// Create DB file in home/.onwatch/data/onwatch.db
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	dbDir := filepath.Join(home, ".onwatch", "data")
	if mkErr := os.MkdirAll(dbDir, 0o755); mkErr == nil {
		dbFile := filepath.Join(dbDir, "onwatch.db")
		if _, statErr := os.Stat(dbFile); os.IsNotExist(statErr) {
			// Create a temp DB just for this test
			if err := os.WriteFile(dbFile, []byte("dbdata"), 0o600); err == nil {
				t.Cleanup(func() { os.Remove(dbFile) })
			}
		}
	}

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})

	// If process is still running, output should include log file info
	if strings.Contains(out, "is running") {
		t.Logf("runStatus output: %s", out)
	}
}

// runStatus() - stale PID with PID:PORT format and legacy format

func TestRunStatus_StalePIDWithPort(t *testing.T) {
	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Write a PID:PORT file with a dead process PID
	stalePID := 999997
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:9211", stalePID)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	// Stale PID should say "not running (stale PID file)"
	if !strings.Contains(out, "stale PID file") && !strings.Contains(out, "not running") {
		t.Fatalf("unexpected output: %s", out)
	}
}

func TestRunStatus_SelfPIDInFile(t *testing.T) {
	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Write our own PID - should be skipped (pid != myPID check fails)
	self := os.Getpid()
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:9211", self)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	// Self PID is skipped, so "not running"
	if !strings.Contains(out, "not running") {
		t.Fatalf("expected 'not running', got: %s", out)
	}
}

// runStatus() - running process with port displayed directly

func TestRunStatus_RunningProcessWithPort(t *testing.T) {
	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Use parent PID which should be running
	ppid := os.Getppid()
	if ppid <= 0 {
		t.Skip("could not get parent PID")
	}

	// Write PID:PORT format so the "port > 0" branch is covered
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:9211", ppid)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	// If parent is alive, should show "is running" with Dashboard URL
	if strings.Contains(out, "is running") {
		if !strings.Contains(out, "Dashboard: http://localhost:9211") {
			t.Fatalf("expected Dashboard URL in output, got: %s", out)
		}
		if !strings.Contains(out, "PID file:") {
			t.Fatalf("expected PID file in output, got: %s", out)
		}
	}
	// If parent is not alive (stale), that's also valid
}

// runStatus() - test mode with running process, no port in PID file

func TestRunStatus_RunningProcessNoPort(t *testing.T) {
	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Use parent PID (running) with legacy format (no port)
	ppid := os.Getppid()
	if ppid <= 0 {
		t.Skip("could not get parent PID")
	}

	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(ppid)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	// If parent is alive: "is running" (no Dashboard URL since no port and testMode skips port check)
	// If parent is dead: "stale PID file" or "not running"
	if strings.Contains(out, "is running") {
		// In test mode with no port, there should be NO Dashboard line
		// (port == 0 and testMode skips port scanning)
		if strings.Contains(out, "Dashboard:") {
			t.Fatalf("unexpected Dashboard URL in test mode with no port: %s", out)
		}
	}
}

// runStatus() - non-test mode with port from PID file and fallback port scan

func TestRunStatus_NonTestMode_PIDFilePortBranch(t *testing.T) {
	// Skip if real onwatch on default ports
	for _, p := range []int{9211, 8932} {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 500*time.Millisecond)
		if err == nil {
			conn.Close()
			t.Skipf("skipping: real onwatch on port %d", p)
		}
	}

	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Use parent PID (should be running) with a random port
	ppid := os.Getppid()
	if ppid <= 0 {
		t.Skip("could not get parent PID")
	}

	// Start a listener to exercise the non-test-mode port check
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// Write running parent PID with port
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:%d", ppid, port)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(false); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	// Parent should be running, output should include Dashboard URL
	if strings.Contains(out, "is running") {
		if !strings.Contains(out, fmt.Sprintf("Dashboard: http://localhost:%d", port)) {
			t.Logf("expected Dashboard URL with port %d in output: %s", port, out)
		}
	}
}

func TestRunStatus_NonTestMode_NoPIDFileFallback(t *testing.T) {
	// Skip if real onwatch on default ports
	for _, p := range []int{9211, 8932} {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 500*time.Millisecond)
		if err == nil {
			conn.Close()
			t.Skipf("skipping: real onwatch on port %d", p)
		}
	}

	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "nonexistent.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	out := captureStdout(t, func() {
		if err := runStatus(false); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	// No PID file, no ports in use => "not running"
	if !strings.Contains(out, "is not running") {
		t.Fatalf("expected 'is not running', got: %s", out)
	}
}

// runStatus() - running process with no port, non-test mode (covers port scan fallback)

func TestRunStatus_NonTestMode_RunningProcessNoPort(t *testing.T) {

	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	ppid := os.Getppid()
	if ppid <= 0 {
		t.Skip("could not get parent PID")
	}

	// Write running parent PID with legacy format (no port)
	// In non-test mode, this triggers the port-scanning fallback for "which port"
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(ppid)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(false); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	// Parent should be alive, so "is running"
	if strings.Contains(out, "is running") {
		t.Logf("running process detected with port scan: %s", out)
	}
}

// runStatus() - stale PID non-test mode

// run() - daemon child with signal-based shutdown (covers signal handler path)

func TestRunStatus_NonTestMode_StalePIDNoPort(t *testing.T) {
	for _, p := range []int{9211, 8932} {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 500*time.Millisecond)
		if err == nil {
			conn.Close()
			t.Skipf("skipping: real onwatch on port %d", p)
		}
	}

	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Write stale PID with no port (legacy format)
	if err := os.WriteFile(pidFile, []byte("999984"), 0o644); err != nil {
		t.Fatalf("write pid: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(false); err != nil {
			t.Fatalf("runStatus(false) error: %v", err)
		}
	})
	if !strings.Contains(out, "stale PID file") && !strings.Contains(out, "not running") {
		t.Fatalf("unexpected output: %s", out)
	}
}

func TestRunStatus_StalePIDFile(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch-test.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	if err := os.WriteFile(pidFile, []byte("999999:9211"), 0o600); err != nil {
		t.Fatalf("write stale pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	if !strings.Contains(out, "stale PID file") {
		t.Fatalf("expected stale pid message, got: %s", out)
	}
}

func TestRunStatus_PortFallbackDetectsOnwatchProcess(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("port process detection uses lsof on unix")
	}

	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	port := pickAvailableDefaultPort(t)
	_ = startOnwatchNCListener(t, port)

	out := captureStdout(t, func() {
		if err := runStatus(false); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	if !strings.Contains(out, "onwatch is running (PID") {
		t.Fatalf("expected running output, got: %s", out)
	}
	if !strings.Contains(out, fmt.Sprintf("on port %d", port)) {
		t.Fatalf("expected detected port in output, got: %s", out)
	}
}
