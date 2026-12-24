package main

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"

	"github.com/onllm-dev/onwatch/v2/internal/update"
)

type cliUpdater interface {
	Check() (update.UpdateInfo, error)
	Apply() error
}

var newCLIUpdater = func(v string, logger *slog.Logger) cliUpdater {
	return update.NewUpdater(v, logger)
}

func runUpdate() error {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	u := newCLIUpdater(version, logger)

	fmt.Printf("OrbitRun v%s - checking for updates...\n", version)

	info, err := u.Check()
	if err != nil {
		return fmt.Errorf("update check failed: %w", err)
	}

	if !info.Available {
		fmt.Printf("Already at the latest version (v%s)\n", version)
		return nil
	}

	fmt.Printf("Update available: v%s → v%s\n", info.CurrentVersion, info.LatestVersion)
	fmt.Printf("Downloading from %s\n", info.DownloadURL)

	if err := u.Apply(); err != nil {
		return fmt.Errorf("update failed: %w", err)
	}

	fmt.Printf("Updated successfully to v%s\n", info.LatestVersion)

	// Always leave onWatch running the new binary - including when it was not
	// running before, which is the common case after a reboot.
	if err := restartAfterUpdate(); err != nil {
		return fmt.Errorf("update installed, but restart failed: %w", err)
	}

	// An update is also the moment to notice that nothing would have brought
	// onWatch back after that reboot.
	offerAutostart(bufio.NewReader(os.Stdin))

	return nil
}
