package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// findOnwatchOnPort() - test with local listener and non-responding port

func TestFindOnwatchOnPort_NonRespondingPort(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("lsof only available on macOS/Linux")
	}

	// Use a port that's not in use - lsof will return nothing
	pids := findOnwatchOnPort(1) // port 1 requires root, lsof will fail
	// Result can be nil or empty - both are valid
	if len(pids) > 0 {
		t.Logf("unexpectedly got pids %v for port 1 (may be running as root)", pids)
	}
}

func TestFindOnwatchOnPort_WithLocalListener(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("lsof only available on macOS/Linux")
	}

	// Start a local listener on a random port
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	addr := ln.Addr().(*net.TCPAddr)
	port := addr.Port

	// findOnwatchOnPort may return 0 or more pids - the process is "go test" not "onwatch"
	// so isOnwatchProcess will filter it out. We just verify no panic.
	pids := findOnwatchOnPort(port)
	t.Logf("findOnwatchOnPort(%d) = %v (expected empty since process is 'go test')", port, pids)
	// The result is valid whether empty or not
}

func TestFindOnwatchOnPort_WindowsReturnsNil(t *testing.T) {
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		t.Skip("windows-only test")
	}
	pids := findOnwatchOnPort(9211)
	if pids != nil {
		t.Fatalf("expected nil on non-darwin/linux, got %v", pids)
	}
}

// defaultPIDDir() - verify it returns a valid directory path

func TestDefaultPIDDir_ReturnsNonEmpty(t *testing.T) {
	dir := defaultPIDDir()
	if dir == "" {
		t.Fatal("defaultPIDDir should return non-empty path")
	}
}

// writePIDFile() - ensure error is returned if mkdir fails

func TestWritePIDFile_InvalidDir(t *testing.T) {
	oldPIDDir := pidDir
	oldPIDFile := pidFile
	// Use a file as the PID directory (will cause MkdirAll to fail)
	tmpFile, err := os.CreateTemp(t.TempDir(), "notadir")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	tmpFile.Close()

	pidDir = tmpFile.Name()
	pidFile = filepath.Join(pidDir, "onwatch.pid")
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	if err := writePIDFile(9211); err == nil {
		t.Fatal("expected error when PID dir is a file")
	}
}

// runStop() - successfully stops a live subprocess via SIGTERM

// startSleepSubprocess starts a long-running subprocess and returns its PID.
// The caller must call proc.Kill() when done.
func startSleepSubprocess(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestSleepHelperProcess_NeverRun")
	cmd.Env = append(os.Environ(), "GO_SLEEP_HELPER=1")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sleep subprocess: %v", err)
	}
	return cmd
}

// TestSleepHelperProcess_NeverRun is a helper that just sleeps.
// It exits immediately unless GO_SLEEP_HELPER=1.
func TestSleepHelperProcess_NeverRun(t *testing.T) {
	if os.Getenv("GO_SLEEP_HELPER") != "1" {
		return
	}
	// Just sleep indefinitely until killed
	time.Sleep(60 * time.Second)
	os.Exit(0)
}

func TestPIDFileLifecycle(t *testing.T) {
	oldPIDDir := pidDir
	oldPIDFile := pidFile
	t.Cleanup(func() {
		pidDir = oldPIDDir
		pidFile = oldPIDFile
	})

	pidDir = filepath.Join(t.TempDir(), "pid")
	pidFile = filepath.Join(pidDir, "onwatch.pid")

	if err := ensurePIDDir(); err != nil {
		t.Fatalf("ensurePIDDir error: %v", err)
	}
	if _, err := os.Stat(pidDir); err != nil {
		t.Fatalf("pid dir should exist: %v", err)
	}

	if err := writePIDFile(9211); err != nil {
		t.Fatalf("writePIDFile error: %v", err)
	}

	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("read pid file: %v", err)
	}
	if !strings.Contains(string(data), ":9211") {
		t.Fatalf("unexpected pid file content: %q", string(data))
	}

	removePIDFile()
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("pid file should be removed, err=%v", err)
	}
}
