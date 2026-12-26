package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/web"
)

// migrateDBLocation moves the database from old default locations to the new one.
// Only runs when no explicit --db or ONWATCH_DB_PATH was set.
func migrateDBLocation(newPath string, logger *slog.Logger) {
	oldPaths := []string{
		"./onwatch.db",
	}
	// os.UserHomeDir, not $HOME: Windows keeps the profile in USERPROFILE.
	if oldHome, err := os.UserHomeDir(); err == nil && oldHome != "" {
		oldPaths = append(oldPaths,
			filepath.Join(oldHome, ".onwatch", "onwatch.db"),
		)
	}

	for _, oldPath := range oldPaths {
		if oldPath == newPath {
			continue
		}
		if _, err := os.Stat(oldPath); err != nil {
			continue
		}
		if _, err := os.Stat(newPath); err == nil {
			break // new already exists, skip
		}

		// Ensure target directory exists
		if err := os.MkdirAll(filepath.Dir(newPath), 0700); err != nil {
			logger.Warn("Failed to create data directory", "path", filepath.Dir(newPath), "error", err)
			continue
		}

		// Move DB + WAL/SHM files
		if err := os.Rename(oldPath, newPath); err != nil {
			logger.Warn("Failed to migrate database", "from", oldPath, "to", newPath, "error", err)
			continue
		}
		os.Rename(oldPath+"-wal", newPath+"-wal")
		os.Rename(oldPath+"-shm", newPath+"-shm")
		logger.Info("Migrated database", "from", oldPath, "to", newPath)
		break
	}
}

// fixExplicitDBPath migrates a legacy relative DB_PATH default left in a user's
// .env (e.g., ./onwatch.db or ./syntrack.db) to the canonical data/ path when
// that path holds the real historical data, so the dashboard shows existing
// data instead of appearing empty.
//
// It must never redirect a path the user chose deliberately. A --db flag is
// always honoured, and any absolute ONWATCH_DB_PATH is kept as-is. Redirecting
// an isolated instance to the production database makes two daemons poll and
// refresh the same one-time OAuth tokens, logging the user out of Claude Code.
func fixExplicitDBPath(cfg *config.Config, logger *slog.Logger) {
	// A --db flag is an explicit operator choice - never redirect it.
	for _, arg := range os.Args[1:] {
		if arg == "--db" || strings.HasPrefix(arg, "--db=") {
			return
		}
	}

	// Only the legacy relative defaults are candidates for migration. An
	// absolute path (e.g. from ONWATCH_DB_PATH) is deliberate and is kept.
	if filepath.IsAbs(cfg.DBPath) {
		return
	}
	switch filepath.Clean(cfg.DBPath) {
	case "onwatch.db", "syntrack.db":
		// legacy relative default - may be migrated below
	default:
		return
	}

	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}

	canonicalPath := filepath.Join(home, ".onwatch", "data", "onwatch.db")

	// Check if canonical path exists and has data
	canInfo, err := os.Stat(canonicalPath)
	if err != nil || canInfo.Size() == 0 {
		return // canonical doesn't exist or is empty
	}

	// Check if the explicit path exists
	expInfo, err := os.Stat(cfg.DBPath)
	if err != nil {
		// Explicit path doesn't even exist - use canonical
		logger.Info("Explicit DB path not found, redirecting to canonical",
			"explicit", cfg.DBPath, "canonical", canonicalPath)
		cfg.DBPath = canonicalPath
		return
	}

	// Both exist - use whichever is larger (has more data)
	if canInfo.Size() > expInfo.Size() {
		logger.Warn("Explicit DB path has less data than canonical path, redirecting",
			"explicit", cfg.DBPath, "explicitSize", expInfo.Size(),
			"canonical", canonicalPath, "canonicalSize", canInfo.Size())
		cfg.DBPath = canonicalPath
	}
}

func openRuntimeStore(cfg *config.Config, logger *slog.Logger) (*store.Store, error) {
	// Ensure data directory exists and migrate DB if needed
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0700); err != nil {
		logger.Warn("Failed to create database directory", "error", err)
	}
	if !cfg.DBPathExplicit {
		migrateDBLocation(cfg.DBPath, logger)
	} else {
		// Fix for misconfigured DB_PATH: if the user's .env has a relative path
		// like ./onwatch.db or ./syntrack.db but the canonical data/ path has
		// existing data, redirect to the canonical path to avoid empty dashboard.
		fixExplicitDBPath(cfg, logger)
	}

	// Migrate Codex profiles from legacy ~/.onwatch/codex-profiles/ to data directory
	migrateCodexProfiles()

	// Open database
	db, err := store.New(cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	logger.Info("Database opened", "path", cfg.DBPath)
	return db, nil
}

func restoreRuntimeSettings(cfg *config.Config, db *store.Store, logger *slog.Logger) {
	// Close any orphaned sessions from previous runs (e.g., process was killed)
	if closed, err := db.CloseOrphanedSessions(); err != nil {
		logger.Warn("Failed to close orphaned sessions", "error", err)
	} else if closed > 0 {
		logger.Info("Closed orphaned sessions", "count", closed)
	}

	// Migrate existing sessions to usage-based detection (runs once)
	if err := db.MigrateSessionsToUsageBased(cfg.SessionIdleTimeout); err != nil {
		logger.Error("Session migration failed", "error", err)
	}

	// Run cycle migration to fix historical cycles with incorrect durations (runs once)
	if results, err := db.RunCycleMigrationIfNeeded(logger); err != nil {
		logger.Error("Cycle migration failed", "error", err)
	} else if len(results) > 0 {
		for _, r := range results {
			logger.Info("Cycle migration result",
				"provider", r.Provider,
				"quotaType", r.QuotaType,
				"cyclesFixed", r.CyclesFixed,
				"cyclesCreated", r.CyclesCreated,
				"snapshotsUsed", r.SnapshotsUsed,
			)
		}
	}

	if cfg.AnthropicAutoToken {
		logger.Info("Auto-detected Anthropic token from Claude Code credentials")
	}
	if cfg.CodexAutoToken {
		if cfg.CodexAutoSource == "opencode" {
			logger.Info("Auto-detected ChatGPT token from OpenCode credentials")
		} else {
			logger.Info("Auto-detected Codex token from Codex credentials")
		}
	}

	// Apply provider_settings from DB (UI-configured keys/regions override .env)
	web.ApplyProviderSettingsFromDB(db, cfg, logger)
}
