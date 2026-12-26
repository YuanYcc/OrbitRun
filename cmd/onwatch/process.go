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
	"time"
)

var (
	pidDir  = defaultPIDDir()
	pidFile = filepath.Join(pidDir, "onwatch.pid")

	// initialPIDFilePath records the real installation's PID file as resolved
	// at startup. Tests move HOME around, so it must be captured once here
	// rather than recomputed later from a HOME a test has already changed.
	initialPIDFilePath = filepath.Join(defaultPIDDir(), "onwatch.pid")
)

// parsePIDRecord accepts both legacy PID files and PID:PORT records.
// A malformed field cannot select a process or a port.
func parsePIDRecord(data []byte) (int, int) {
	rawPID, rawPort, _ := strings.Cut(strings.TrimSpace(string(data)), ":")
	pid, err := strconv.Atoi(rawPID)
	if err != nil || pid < 0 {
		pid = 0
	}
	port, err := strconv.ParseUint(rawPort, 10, 16)
	if err != nil {
		return pid, 0
	}
	return pid, int(port)
}

// stopPreviousInstance stops any running onwatch instance using PID file + port check.
// In test mode, only PID file is used (no port scanning) to avoid killing production.
func stopPreviousInstance(port int, testMode bool) {
	myPID := os.Getpid()
	stopped := false
	var stoppedPIDs []int

	if productionPIDFileOffLimits() {
		return
	}

	// Method 1: PID file (handles both "PID" and "PID:PORT" formats)
	if data, err := os.ReadFile(pidFile); err == nil {
		pid, filePort := parsePIDRecord(data)
		if pid > 0 && pid != myPID {
			if stopProcess(pid) {
				fmt.Printf("Stopped previous instance (PID %d) via PID file\n", pid)
				stopped = true
				stoppedPIDs = append(stoppedPIDs, pid)
			}
		}
		os.Remove(pidFile)

		// If PID file had a port and we didn't stop it, try that specific port.
		// Skipped in test mode: this function documents that test mode uses the
		// PID file only, and without the guard a test whose PID file names port
		// 9211 scans it and SIGTERMs the developer's real running onWatch.
		if !testMode && !stopped && filePort > 0 {
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", filePort), 500*time.Millisecond)
			if err == nil {
				conn.Close()
				if pids := findOnwatchOnPortFn(filePort); len(pids) > 0 {
					for _, foundPID := range pids {
						if foundPID == myPID {
							continue
						}
						if stopProcess(foundPID) {
							fmt.Printf("Stopped previous instance (PID %d) on port %d\n", foundPID, filePort)
							stopped = true
							stoppedPIDs = append(stoppedPIDs, foundPID)
						}
					}
				}
			}
		}
	}

	// Method 2: Check if the port is in use and kill the occupying onwatch process
	// Skip in test mode to avoid accidentally killing production instances
	if !testMode && !stopped && port > 0 && scanningDefaultPortsAllowed() {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 500*time.Millisecond)
		if err == nil {
			conn.Close()
			// Port is occupied - find which process holds it
			if pids := findOnwatchOnPortFn(port); len(pids) > 0 {
				for _, pid := range pids {
					if pid == myPID {
						continue
					}
					if stopProcess(pid) {
						fmt.Printf("Stopped previous instance (PID %d) on port %d\n", pid, port)
						stopped = true
						stoppedPIDs = append(stoppedPIDs, pid)
					}
				}
			}
		}
	}

	if stopped {
		// Termination is asynchronous: on Windows the port stays bound until
		// the process is really gone, and binding it any earlier fails the
		// new daemon's startup.
		for _, pid := range stoppedPIDs {
			waitForExit(pid, 5*time.Second)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// findOnwatchOnPortFn is the seam used to observe port scanning in tests.
var findOnwatchOnPortFn = findOnwatchOnPort

// findOnwatchOnPort uses lsof (macOS/Linux) to find onwatch processes on a port.
func findOnwatchOnPort(port int) []int {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return nil
	}

	// lsof -ti :PORT gives PIDs listening on that port
	out, err := exec.Command("lsof", "-ti", fmt.Sprintf(":%d", port)).Output()
	if err != nil {
		return nil
	}

	var pids []int
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if pid, err := strconv.Atoi(line); err == nil && pid > 0 {
			// Verify it's an onwatch process by checking the command name
			if isOnwatchProcess(pid) {
				pids = append(pids, pid)
			}
		}
	}
	return pids
}

// executableBaseName returns this binary's normalized base name. It is a
// variable so tests can simulate a renamed build.
var executableBaseName = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return normalizeExecutableName(filepath.Base(exe))
}

// normalizeExecutableName lowercases a binary base name and drops the .exe
// suffix on Windows, so comparisons are case-insensitive and extension-free.
func normalizeExecutableName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if runtime.GOOS == "windows" {
		name = strings.TrimSuffix(name, ".exe")
	}
	return name
}

// isOnwatchProcess checks if a PID belongs to an onwatch (or legacy syntrack)
// binary. processCommandName is per-platform: ps on Unix, the process image
// path on Windows, which has no ps.
func isOnwatchProcess(pid int) bool {
	if pid <= 0 {
		return false
	}
	name := normalizeExecutableName(processCommandName(pid))
	if name == "" {
		return false
	}
	// A renamed build (for example a user-built binary) must still be
	// recognised, or stop and the menubar sweep never touch it.
	if own := executableBaseName(); own != "" && name == own {
		return true
	}
	return strings.Contains(name, "onwatch") || strings.Contains(name, "syntrack")
}

func ensurePIDDir() error {
	return os.MkdirAll(pidDir, 0755)
}

// stopProcess asks the process to exit: SIGTERM on Unix, TerminateProcess on
// Windows, where Go cannot deliver signals and proc.Signal(SIGTERM) always
// fails. Returns false when the process is gone or cannot be reached.
func stopProcess(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return terminateProcess(proc) == nil
}

func writePIDFile(port int) error {
	if err := ensurePIDDir(); err != nil {
		return fmt.Errorf("failed to create PID directory: %w", err)
	}
	// Store both PID and port for reliable stopping
	content := fmt.Sprintf("%d:%d", os.Getpid(), port)
	return os.WriteFile(pidFile, []byte(content), 0644)
}

// removePIDFile deletes the PID file only if it still names this process.
//
// During a takeover the new instance writes the PID file while the old one is
// still shutting down (stopPreviousInstance waits 500ms; a graceful shutdown
// takes longer). An unconditional remove there deletes the new instance's
// entry, leaving a running daemon that `onwatch update` cannot find.
func removePIDFile() {
	data, err := os.ReadFile(pidFile)
	if err != nil {
		return
	}
	if parsePIDContent(string(data)) != os.Getpid() {
		return
	}
	os.Remove(pidFile)
}

// shouldDaemonize reports whether this process must fork itself into the
// background. A launchd-supervised process must not: launchd tracks the PID it
// started, so forking and exiting looks like a crash and it relaunches in a
// loop.
