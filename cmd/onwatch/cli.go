package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/onllm-dev/onwatch/v2/internal/localcodinglab"
)

func runStandaloneCommand() bool {
	if len(os.Args) > 1 && os.Args[1] == "local-coding-lab" {
		ctx, end := signal.NotifyContext(context.Background(), os.Interrupt)
		defer end()
		if e := localcodinglab.CLI(ctx, os.Args[2:], os.Stdout); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		return true
	}
	if len(os.Args) > 1 && os.Args[1] == "desktop-pet" {
		if err := runDesktopPetCLI(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "Desktop pet: %v\n", err)
			os.Exit(1)
		}
		return true
	}
	return false
}

// hasFlag checks if a flag exists anywhere in os.Args[1:].
func hasFlag(flag string) bool {
	for _, arg := range os.Args[1:] {
		if arg == flag {
			return true
		}
	}
	return false
}

// hasCommand checks if any of the given commands/flags exist in os.Args[1:].
func hasCommand(cmds ...string) bool {
	for _, arg := range os.Args[1:] {
		for _, cmd := range cmds {
			if arg == cmd {
				return true
			}
		}
	}
	return false
}

func printMenubarHelp() {
	fmt.Print(menubarHelpText())
}

func menubarHelpText() string {
	return "" +
		"OrbitRun Menubar Companion\n\n" +
		"Native tray icon for macOS, Linux (StatusNotifierItem) and Windows.\n" +
		"The daemon starts it automatically in a desktop session; run it by\n" +
		"hand when the daemon runs as a system service or on another host.\n\n" +
		"Usage: onwatch menubar [OPTIONS]\n\n" +
		"Options:\n" +
		"  --port PORT    Dashboard port to connect to (default: 9211)\n" +
		"  --debug        Run in foreground (logs to file, stdout gets warn/error)\n" +
		"  --debugstdout  Run in foreground with all logs to stdout\n" +
		"  --help         Show this help message\n"
}

func dispatchCommand(testMode bool) (bool, error) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "sounding", "agents", "handoff", "vault", "backup", "restore", "doctor", "queue", "price":
			return true, runPhase1(os.Args[1:])
		}
	}

	// Phase 2: Handle subcommands (both with and without -- prefix)
	// Note: "codex" must be checked before "status" because "codex profile status" contains "status"
	if hasCommand("codex") {
		return true, runCodexCommand()
	}
	if hasCommand("menubar") {
		if hasFlag("--help") || hasFlag("-h") {
			printMenubarHelp()
			return true, nil
		}
		return true, runMenubarCommand()
	}
	if hasCommand("service", "--service", "autostart") {
		return true, runService()
	}
	if hasCommand("stop", "--stop") {
		return true, runStop(testMode)
	}
	if hasCommand("status", "--status") {
		return true, runStatus(testMode)
	}
	if hasCommand("--version", "-v", "version") {
		fmt.Printf("OrbitRun v%s\n", version)
		fmt.Println("github.com/YuanYcc/OrbitRun")
		return true, nil
	}
	if hasCommand("update", "--update") {
		return true, runUpdate()
	}
	if hasCommand("setup", "--setup") {
		return true, runSetup()
	}
	if hasCommand("--help", "-h") {
		printHelp()
		return true, nil
	}
	return false, nil
}
