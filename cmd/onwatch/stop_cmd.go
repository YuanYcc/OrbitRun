package main

import (
	"fmt"
	"net"
	"os"
	"runtime"
	"time"
)

// runStop stops any running onwatch instance.
// In test mode, only the test PID file is used (no port scanning) to avoid killing production.
func runStop(testMode bool) error {
	myPID := os.Getpid()
	stopped := false
	label := "onwatch"
	if testMode {
		label = "onwatch (test)"
	}

	if productionPIDFileOffLimits() {
		fmt.Printf("No running %s instance found\n", label)
		return nil
	}

	if runtime.GOOS == "darwin" && !testMode && autostartInstalled() {
		loaded, err := probeLaunchAgent()
		if err != nil {
			return fmt.Errorf("stop via launchd: %w", err)
		}
		if loaded {
			if err := stopLaunchAgent(); err != nil {
				return fmt.Errorf("stop via launchd: %w", err)
			}
			fmt.Println("Stopped onwatch via launchd")
			// A standalone instance started outside launchd can run next to a
			// loaded but idle job. Bootout leaves it alone, so stop it too.
			if pid, running := orphanDaemonPID(); running {
				if !stopOrphanDaemon(pid) {
					return fmt.Errorf("could not stop standalone onwatch (PID %d)", pid)
				}
				fmt.Printf("Stopped standalone onwatch (PID %d)\n", pid)
			}
		} else if pid, running := orphanDaemonPID(); running {
			if !stopOrphanDaemon(pid) {
				return fmt.Errorf("could not stop standalone onwatch (PID %d)", pid)
			}
			fmt.Printf("Stopped standalone onwatch (PID %d)\n", pid)
		} else {
			fmt.Println("No running onwatch instance found")
		}
		return nil
	}

	// End the Windows auto-start supervisor first: a stop that lands while it
	// waits to restart a crashed daemon would otherwise be undone.
	if !testMode {
		if err := autostartStopSupervisor(); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not end the auto-start task: %v\n", err)
		}
	}

	// Method 1: PID file (handles both "PID" and "PID:PORT" formats)
	if data, err := os.ReadFile(pidFile); err == nil {
		pid, port := parsePIDRecord(data)
		if pid > 0 && pid != myPID {
			if stopProcess(pid) {
				if port > 0 {
					fmt.Printf("Stopped %s (PID %d) on port %d\n", label, pid, port)
				} else {
					fmt.Printf("Stopped %s (PID %d)\n", label, pid)
				}
				stopped = true
			} else {
				fmt.Printf("Process %d not running (stale PID file)\n", pid)
			}
		}
		os.Remove(pidFile)

		// If we have a port from PID file, try port-based detection on that specific port first
		// Skip in test mode to avoid killing production instances
		if !testMode && !stopped && port > 0 {
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 500*time.Millisecond)
			if err == nil {
				conn.Close()
				if pids := findOnwatchOnPortFn(port); len(pids) > 0 {
					for _, foundPID := range pids {
						if foundPID == myPID {
							continue
						}
						if stopProcess(foundPID) {
							fmt.Printf("Stopped %s (PID %d) on port %d\n", label, foundPID, port)
							stopped = true
						}
					}
				}
			}
		}
	}

	// Method 2: Port-based fallback - check default ports
	// Skip in test mode to avoid killing production instances
	if !testMode && !stopped && scanningDefaultPortsAllowed() {
		// Check both old (8932) and new (9211) default ports for backwards compatibility
		for _, port := range []int{9211, 8932} {
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 500*time.Millisecond)
			if err != nil {
				continue
			}
			conn.Close()
			if pids := findOnwatchOnPortFn(port); len(pids) > 0 {
				for _, pid := range pids {
					if pid == myPID {
						continue
					}
					if stopProcess(pid) {
						fmt.Printf("Stopped %s (PID %d) on port %d\n", label, pid, port)
						stopped = true
					}
				}
			}
		}
	}

	if !stopped {
		fmt.Printf("No running %s instance found\n", label)
	}
	if menubarPID := readRuntimePID(menubarPIDPath(testMode)); menubarPID > 0 {
		if err := stopMenubarProcess(testMode); err != nil {
			return fmt.Errorf("stop menubar companion: %w", err)
		}
		fmt.Printf("Stopped %s menubar companion (PID %d)\n", label, menubarPID)
	}
	// The agent stays stopped now (KeepAlive only covers crashes), but launchd
	// starts it again at the next login - say so rather than surprise the user.
	if stopped && !testMode && autostartSupported() && autostartInstalled() {
		fmt.Println("Auto-start is enabled: OrbitRun will start again at your next login.")
		fmt.Println("  Disable with: onwatch service uninstall")
	}
	return nil
}
