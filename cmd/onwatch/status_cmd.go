package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// runStatus reports the status of any running onwatch instance.
// In test mode, only the test PID file is checked (no port scanning).
func statusLogCandidates(dbPath string, names ...string) []string {
	if len(names) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(names)*3)
	paths := make([]string, 0, len(names)*3)
	appendPath := func(path string) {
		if path == "" {
			return
		}
		if _, ok := seen[path]; ok {
			return
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}

	if dbPath != "" {
		dir := filepath.Dir(dbPath)
		for _, name := range names {
			appendPath(filepath.Join(dir, name))
		}
	}

	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		for _, name := range names {
			appendPath(filepath.Join(home, ".onwatch", name))
		}
	}

	if dbPath == "" {
		for _, name := range names {
			appendPath(filepath.Join(pidDir, name))
		}
	}

	for _, name := range names {
		appendPath(filepath.Join(".", name))
	}

	return paths
}

func firstExistingFile(paths []string) (string, int64, bool) {
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil {
			return path, info.Size(), true
		}
	}
	return "", 0, false
}

func runStatus(testMode bool) error {
	myPID := os.Getpid()
	label := "onwatch"
	if testMode {
		label = "onwatch (test)"
	}

	// Check PID file (handles both "PID" and "PID:PORT" formats)
	if data, err := os.ReadFile(pidFile); err == nil {
		pid, port := parsePIDRecord(data)
		if pid > 0 && pid != myPID {
			// processAlive is per platform: signal 0 on Unix, an open process
			// handle on Windows (where Go cannot send signals at all).
			if processAlive(pid) {
				fmt.Printf("%s is running (PID %d)\n", label, pid)

				// If we have port from PID file, show it directly
				if port > 0 {
					fmt.Printf("  Dashboard: http://localhost:%d\n", port)
				} else if !testMode {
					// Check which port it's listening on (skip in test mode)
					for _, checkPort := range []int{9211, 8932, 8080, 9000} {
						if pids := findOnwatchOnPortFn(checkPort); len(pids) > 0 {
							for _, p := range pids {
								if p == pid {
									fmt.Printf("  Dashboard: http://localhost:%d\n", checkPort)
									break
								}
							}
						}
					}
				}

				fmt.Printf("  PID file:  %s\n", pidFile)
				menubarPID := readRuntimePID(menubarPIDPath(testMode))
				if processRunning(menubarPID) {
					fmt.Printf("  Menubar:   running (PID %d)\n", menubarPID)
				}

				home, _ := os.UserHomeDir()
				dbCandidates := []string{}
				if home != "" {
					dbCandidates = append(dbCandidates, filepath.Join(home, ".onwatch", "data", "onwatch.db"))
				}
				dbCandidates = append(dbCandidates, "./onwatch.db")
				dbPath := ""
				var dbSize int64
				for _, candidate := range dbCandidates {
					if info, err := os.Stat(candidate); err == nil {
						dbPath = candidate
						dbSize = info.Size()
						break
					}
				}

				mainLogName := ".onwatch.log"
				menubarNames := menubarLogNames(false)
				if testMode {
					mainLogName = ".onwatch-test.log"
					menubarNames = menubarLogNames(true)
				}
				if logPath, logSize, ok := firstExistingFile(statusLogCandidates(dbPath, mainLogName)); ok {
					fmt.Printf("  Log file:  %s (%s)\n", logPath, humanSize(logSize))
				}
				if logPath, logSize, ok := firstExistingFile(statusLogCandidates(dbPath, menubarNames...)); ok {
					fmt.Printf("  Menubar log: %s (%s)\n", logPath, humanSize(logSize))
				}
				if dbPath != "" {
					fmt.Printf("  Database:  %s (%s)\n", dbPath, humanSize(dbSize))
				}
				printAutostartLine()

				return nil
			}
			// Stale PID file
			fmt.Printf("%s is not running (stale PID file for PID %d)\n", label, pid)
			printAutostartLine()
			return nil
		}
	}

	// No PID file - try port check (skip in test mode to avoid confusion with production)
	if !testMode {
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
					fmt.Printf("%s is running (PID %d) on port %d\n", label, pid, port)
					fmt.Printf("  Dashboard: http://localhost:%d\n", port)
					return nil
				}
			}
		}
	}

	fmt.Printf("%s is not running\n", label)
	printAutostartLine()
	return nil
}

// printAutostartLine reports whether anything will bring onWatch back after a
// reboot. Only meaningful where auto-start is managed by onWatch (macOS).
func printAutostartLine() {
	if !autostartSupported() {
		return
	}
	if autostartInstalled() {
		fmt.Println("  Auto-start: enabled (launchd, starts at login)")
		return
	}
	fmt.Println("  Auto-start: disabled - OrbitRun will not return after a reboot")
	fmt.Println("              enable with: onwatch service install")
}

// humanSize returns a human-readable file size.
func humanSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%dB", bytes)
	}
	if bytes < 1024*1024 {
		return fmt.Sprintf("%.1fKB", float64(bytes)/1024)
	}
	return fmt.Sprintf("%.1fMB", float64(bytes)/(1024*1024))
}
