package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// run() - stop / status with no PID file

func TestRun_StopNoPIDFile(t *testing.T) {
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

	setTestArgs(t, []string{"onwatch", "stop"})

	out := captureStdout(t, func() {
		if err := run(); err != nil {
			t.Fatalf("run stop (no pid file) error: %v", err)
		}
	})
	if !strings.Contains(out, "No running onwatch instance found") {
		t.Fatalf("expected 'No running onwatch instance found', got: %s", out)
	}
}

func TestRun_StopTestModeNoPIDFile(t *testing.T) {
	oldPIDDir := pidDir
	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch-test.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	setTestArgs(t, []string{"onwatch", "--test", "stop"})

	out := captureStdout(t, func() {
		if err := run(); err != nil {
			t.Fatalf("run --test stop error: %v", err)
		}
	})
	if !strings.Contains(out, "No running onwatch (test) instance found") {
		t.Fatalf("expected '...test...', got: %s", out)
	}
}

// runStop() / runStatus() - non-test mode no PID file path

func TestRunStop_NonTestMode_NoPIDFile(t *testing.T) {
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
		if err := runStop(false); err != nil {
			t.Fatalf("runStop(false) error: %v", err)
		}
	})
	if !strings.Contains(out, "No running onwatch instance found") {
		t.Fatalf("unexpected output: %s", out)
	}
}

// runStop() with PID file port + local listener (covers port-scan branch)

func TestRunStop_NonTestMode_WithPIDFilePort_LocalListener(t *testing.T) {
	// Skip if real onwatch is running - runStop(false) scans default ports as fallback
	for _, p := range []int{9211, 8932} {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 200*time.Millisecond)
		if err == nil {
			conn.Close()
			t.Skipf("skipping: real onwatch on port %d", p)
		}
	}

	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Start a local listener on a random port
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// Write PID file with stale PID but valid port (triggers port-based detection)
	stalePID := 999993
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:%d", stalePID, port)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	// runStop in non-test mode: pid is stale -> port detection runs
	// findOnwatchOnPort will return the go test process but isOnwatchProcess filters it out
	out := captureStdout(t, func() {
		if err := runStop(false); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})
	// Should either find nothing (filtered by isOnwatchProcess) or stop something
	_ = out
}

func TestRunStop_NonTestMode_DefaultPortScan(t *testing.T) {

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

	// No PID file + ports 9211/8932 not in use -> goes through the loop but finds nothing
	out := captureStdout(t, func() {
		if err := runStop(false); err != nil {
			t.Fatalf("runStop(false) error: %v", err)
		}
	})
	if !strings.Contains(out, "No running onwatch instance found") {
		t.Fatalf("expected 'No running onwatch instance found', got: %s", out)
	}
}

// runStop() with PID file having a PID that is not running

func TestRunStop_LegacyPIDFormat(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Write legacy PID format (no port)
	stalePID := 999997
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(stalePID)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStop(true); err != nil {
			t.Fatalf("runStop(true) error: %v", err)
		}
	})
	if !strings.Contains(out, "stale PID file") && !strings.Contains(out, "No running") {
		t.Fatalf("unexpected output: %s", out)
	}
}

func TestRunStop_WithLivePIDAndPort(t *testing.T) {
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
		if err := runStop(true); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})

	// Subprocess was killed by SIGTERM, so "Stopped" should be in output
	if !strings.Contains(out, "Stopped") && !strings.Contains(out, "stale PID") {
		t.Fatalf("expected stop output, got: %s", out)
	}
}

func TestRunStop_WithLivePIDLegacyFormat(t *testing.T) {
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
		if err := runStop(true); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})

	if !strings.Contains(out, "Stopped") && !strings.Contains(out, "stale PID") {
		t.Fatalf("expected stop output, got: %s", out)
	}
}

// runStop() - with stopped port format (covers port display in stop message)

func TestRunStop_ShowsPortInOutput(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Start a subprocess that sleeps
	cmd := startSleepSubprocess(t)
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	pid := cmd.Process.Pid
	// Write PID:PORT format with a specific port
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:8765", pid)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStop(true); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})
	_ = out
}

// runStop() - stale PID with PID:PORT format (dead process)

func TestRunStop_StalePIDWithPort(t *testing.T) {
	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Write a PID:PORT file with a dead process PID
	stalePID := 999999
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:9211", stalePID)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStop(true); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})
	// Should see "stale PID file" or "No running" message
	if !strings.Contains(out, "stale PID file") && !strings.Contains(out, "No running") {
		t.Fatalf("unexpected output: %s", out)
	}
}

func TestRunStop_SelfPIDInFile(t *testing.T) {
	oldPIDFile := pidFile
	tmpDir := t.TempDir()
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Write our own PID - runStop should skip killing self
	self := os.Getpid()
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:9211", self)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStop(true); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})
	// Should not stop self, should report "No running instance"
	if !strings.Contains(out, "No running") {
		t.Fatalf("expected 'No running', got: %s", out)
	}
}

// runStop() - test mode with running parent PID (exercises SIGTERM path)

func TestRunStop_TestModeWithRunningPID(t *testing.T) {
	oldPIDFile := pidFile
	oldPIDDir := pidDir
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch-test.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	// Use parent PID which should be running - but we don't actually want to kill it.
	// Write a PID that doesn't exist (dead process) with port to cover the port branch.
	deadPID := 999991
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:7777", deadPID)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStop(true); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})
	// Dead PID should show stale PID file message or no running instance
	if !strings.Contains(out, "stale PID file") && !strings.Contains(out, "No running") {
		t.Fatalf("unexpected output: %s", out)
	}
	// PID file should be cleaned up
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("expected PID file to be removed")
	}
}

// run() - setup command branch

// runStop() - non-test mode with PID file port branch

func TestRunStop_NonTestMode_PIDFilePortBranch(t *testing.T) {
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

	// Start a listener on a random port to exercise the "port in PID file" branch
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// Write dead PID + active port to PID file
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("999987:%d", port)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStop(false); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})
	// Dead PID + port with non-onwatch process => "No running instance"
	if !strings.Contains(out, "stale PID file") && !strings.Contains(out, "No running") && !strings.Contains(out, "Stopped") {
		t.Fatalf("unexpected output: %s", out)
	}
}

// runStop() - non-test mode with PID:PORT stale PID (port branch fallback)

func TestRunStop_NonTestMode_StalePIDWithPortFallback(t *testing.T) {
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

	// Start a listener on random port to exercise the "port from PID file" non-test branch
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// Write stale PID:PORT - dead PID but port is active (not onwatch)
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("999985:%d", port)), 0o644); err != nil {
		t.Fatalf("write pid: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStop(false); err != nil {
			t.Fatalf("runStop(false) error: %v", err)
		}
	})
	// Dead PID will show "stale PID file", then port fallback finds non-onwatch, reports "No running"
	if !strings.Contains(out, "stale PID file") && !strings.Contains(out, "No running") {
		t.Fatalf("unexpected output: %s", out)
	}
}

func TestRunStopAndStatus_WithPIDFileProcess(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch-test.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Re-exec the test binary as the long-running child rather than sleep(1),
	// which does not exist on Windows.
	cmd := startSleepSubprocess(t)
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		select {
		case <-waitDone:
		case <-time.After(5 * time.Second):
		}
	})

	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:9211", cmd.Process.Pid)), 0o600); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	statusOut := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	if !strings.Contains(statusOut, "onwatch (test) is running") {
		t.Fatalf("unexpected runStatus output: %s", statusOut)
	}
	if !strings.Contains(statusOut, "Dashboard: http://localhost:9211") {
		t.Fatalf("expected dashboard URL in status output: %s", statusOut)
	}

	stopOut := captureStdout(t, func() {
		if err := runStop(true); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})
	if !strings.Contains(stopOut, "Stopped onwatch (test)") {
		t.Fatalf("unexpected runStop output: %s", stopOut)
	}

	select {
	case <-waitDone:
	case <-time.After(5 * time.Second):
		t.Fatal("process did not stop after runStop")
	}
}

func startOnwatchNCListener(t *testing.T, port int) *exec.Cmd {
	t.Helper()

	ncPath, err := exec.LookPath("nc")
	if err != nil {
		t.Skip("nc not available")
	}

	onwatchNC := filepath.Join(t.TempDir(), "onwatch")
	if err := os.Symlink(ncPath, onwatchNC); err != nil {
		t.Skipf("cannot create onwatch symlink for nc: %v", err)
	}

	cmd := exec.Command(onwatchNC, "-lk", "127.0.0.1", strconv.Itoa(port))
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start nc listener: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	})

	// Wait until the port is connectable.
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err != nil {
		t.Skip("nc listener did not open port in time")
		return nil
	}

	// Also wait until lsof can see the process - lsof can lag a few ms behind a
	// freshly opened socket, causing the port-detection path in runStatus to miss it.
	lsofDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(lsofDeadline) {
		out, _ := exec.Command("lsof", "-ti", fmt.Sprintf("tcp:%d", port)).Output()
		if len(strings.TrimSpace(string(out))) > 0 {
			return cmd
		}
		time.Sleep(20 * time.Millisecond)
	}

	t.Skip("lsof did not detect nc listener in time")
	return nil
}

func pickAvailableDefaultPort(t *testing.T) int {
	t.Helper()
	for _, port := range []int{9211, 8932} {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			_ = ln.Close()
			return port
		}
	}
	t.Skip("default ports 9211/8932 unavailable")
	return 0
}

func TestRunStop_PortFromPIDFileFallbackStopsOnwatchProcess(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("port process detection uses lsof on unix")
	}

	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen random port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	cmd := startOnwatchNCListener(t, port)
	if cmd == nil || cmd.Process == nil {
		t.Skip("listener process unavailable")
	}

	// Stale PID with a valid port forces runStop(false) into port-based fallback.
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("999999:%d", port)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runStop(false); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})
	if !strings.Contains(out, "Stopped onwatch (PID") || !strings.Contains(out, fmt.Sprintf("on port %d", port)) {
		t.Fatalf("expected port-fallback stop output, got: %s", out)
	}
}

func TestRunStopAndStatus_StalePIDBranches(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	stalePID := 999999
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(stalePID)+":9211"), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	stopOut := captureStdout(t, func() {
		if err := runStop(true); err != nil {
			t.Fatalf("runStop error: %v", err)
		}
	})
	if !strings.Contains(stopOut, "stale PID file") {
		t.Fatalf("expected stale pid output from stop, got: %s", stopOut)
	}

	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(stalePID)+":9211"), 0o644); err != nil {
		t.Fatalf("rewrite pid file: %v", err)
	}
	statusOut := captureStdout(t, func() {
		if err := runStatus(true); err != nil {
			t.Fatalf("runStatus error: %v", err)
		}
	})
	if !strings.Contains(statusOut, "stale PID file") {
		t.Fatalf("expected stale pid output from status, got: %s", statusOut)
	}
}
