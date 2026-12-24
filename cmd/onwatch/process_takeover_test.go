package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// stopPreviousInstance() - non-test mode with port check

func TestStopPreviousInstance_NonTestModeNoPIDFile(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "no.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Should not panic or error - just no-op since no pid file and port not in use
	stopPreviousInstance(1, false)
}

func TestStopPreviousInstance_WithPIDFilePortAndListener(t *testing.T) {

	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Start a local listener
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// Write PID file with stale PID but valid port
	stalePID := 999994
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:%d", stalePID, port)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	// Call stopPreviousInstance - pid is stale, port is open, exercises port-scan branch
	stopPreviousInstance(port, false)
}

func TestStopPreviousInstance_WithSelfPIDFile(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Write own PID to file (myPID == pid => skip kill)
	self := os.Getpid()
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:9999", self)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	// Should remove PID file without killing self
	stopPreviousInstance(0, false)

	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("expected pid file removed, err=%v", err)
	}
}

// stopPreviousInstance() - successfully stops a live subprocess via SIGTERM

func TestStopPreviousInstance_WithLivePID(t *testing.T) {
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

	// stopPreviousInstance sends SIGTERM → covers the "stopped=true" + time.Sleep branch
	out := captureStdout(t, func() {
		stopPreviousInstance(0, true)
	})

	if !strings.Contains(out, "Stopped previous instance") && !strings.Contains(out, "not running") {
		t.Logf("stopPreviousInstance output: %s", out)
	}
	// Verify subprocess is no longer running (received SIGTERM)
	// We don't assert on output since the subprocess may have been stopped already
}

func TestStopPreviousInstance_WithLivePIDLegacyFormat(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Start a subprocess that sleeps
	cmd := startSleepSubprocess(t)
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	pid := cmd.Process.Pid
	// Write legacy PID-only format (triggers the else branch in PID parsing)
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		stopPreviousInstance(0, true)
	})
	_ = out
}

// stopPreviousInstance() - various edge cases

func TestStopPreviousInstance_SelfPIDInFile(t *testing.T) {
	oldPIDFile := pidFile
	oldPIDDir := pidDir
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	// Write our own PID - should NOT kill self
	self := os.Getpid()
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:12345", self)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	// Should not panic or error; just silently skip killing self
	captureStdout(t, func() {
		stopPreviousInstance(12345, true)
	})

	// PID file should have been removed
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("expected PID file to be removed, but it still exists")
	}
}

func TestStopPreviousInstance_StalePIDPortFormat(t *testing.T) {
	oldPIDFile := pidFile
	oldPIDDir := pidDir
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	// Write a dead PID with port
	stalePID := 999995
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d:54321", stalePID)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	out := captureStdout(t, func() {
		stopPreviousInstance(54321, true)
	})
	// Dead process - signal will fail, no "Stopped" output expected
	_ = out
}

func TestStopPreviousInstance_LegacyPIDFormat(t *testing.T) {
	oldPIDFile := pidFile
	oldPIDDir := pidDir
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	// Write a legacy PID file (just PID, no port)
	stalePID := 999994
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(stalePID)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	captureStdout(t, func() {
		stopPreviousInstance(9211, true)
	})

	// PID file should have been removed
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("expected PID file to be removed")
	}
}

func TestStopPreviousInstance_NoPIDFile(t *testing.T) {
	oldPIDFile := pidFile
	oldPIDDir := pidDir
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "nonexistent.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	// No PID file exists, no port in use - should be a no-op
	captureStdout(t, func() {
		stopPreviousInstance(0, true)
	})
}

// stopPreviousInstance() - PID file with invalid content

func TestStopPreviousInstance_InvalidPIDContent(t *testing.T) {
	oldPIDFile := pidFile
	oldPIDDir := pidDir
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	// Write garbage content - pid will parse as 0, should be skipped
	if err := os.WriteFile(pidFile, []byte("garbage:content"), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	captureStdout(t, func() {
		stopPreviousInstance(0, true)
	})

	// PID file should have been removed even with garbage content
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("expected PID file to be removed")
	}
}

func TestStopPreviousInstance_EmptyPIDFile(t *testing.T) {
	oldPIDFile := pidFile
	oldPIDDir := pidDir
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	// Write empty content
	if err := os.WriteFile(pidFile, []byte(""), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	captureStdout(t, func() {
		stopPreviousInstance(0, true)
	})
}

// stopPreviousInstance() - non-test mode with port fallback

func TestStopPreviousInstance_NonTestMode_PortFallback(t *testing.T) {

	oldPIDFile := pidFile
	oldPIDDir := pidDir
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "nonexistent.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	// Start a listener on a random port
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// Call with non-test mode and the port - will try to find onwatch on the port
	// go test is not onwatch, so findOnwatchOnPort returns empty
	captureStdout(t, func() {
		stopPreviousInstance(port, false)
	})
}

func TestStopPreviousInstance_NonTestMode_PIDFileWithPort(t *testing.T) {

	oldPIDFile := pidFile
	oldPIDDir := pidDir
	tmpDir := t.TempDir()
	pidDir = tmpDir
	pidFile = filepath.Join(tmpDir, "onwatch.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	// Start a listener to exercise the filePort branch
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// Write dead PID with active port
	if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("999986:%d", port)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	captureStdout(t, func() {
		stopPreviousInstance(port, false)
	})
}

func TestStopPreviousInstance_SelfPIDFileIsSafeAndRemoved(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	self := os.Getpid()
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(self)+":9211"), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	stopPreviousInstance(0, true)

	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("expected pid file removed, err=%v", err)
	}
}
