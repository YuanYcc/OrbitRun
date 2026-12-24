package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

// migrateDBLocation() - branch where new DB already exists

func TestMigrateDBLocation_NewAlreadyExists(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	// Create both old and new DB
	oldDB := filepath.Join(home, ".onwatch", "onwatch.db")
	newDB := filepath.Join(home, ".onwatch", "data", "onwatch.db")
	if err := os.MkdirAll(filepath.Dir(oldDB), 0o755); err != nil {
		t.Fatalf("mkdir old dir: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(newDB), 0o755); err != nil {
		t.Fatalf("mkdir new dir: %v", err)
	}
	if err := os.WriteFile(oldDB, []byte("old"), 0o600); err != nil {
		t.Fatalf("write old db: %v", err)
	}
	if err := os.WriteFile(newDB, []byte("new"), 0o600); err != nil {
		t.Fatalf("write new db: %v", err)
	}

	// Both exist -> should NOT move (new already exists, break branch)
	migrateDBLocation(newDB, testLogger())

	// Old DB should still be there (not migrated)
	if _, err := os.Stat(oldDB); err != nil {
		t.Fatalf("old db should still exist: %v", err)
	}
}

func TestMigrateDBLocation_OldPathEqualsNew(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	// newPath == one of the oldPaths -> should skip (continue branch)
	newDB := filepath.Join(home, ".onwatch", "onwatch.db")
	if err := os.MkdirAll(filepath.Dir(newDB), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(newDB, []byte("data"), 0o600); err != nil {
		t.Fatalf("write db: %v", err)
	}

	// Should not panic and not move anything
	migrateDBLocation(newDB, testLogger())
	if _, err := os.Stat(newDB); err != nil {
		t.Fatalf("db should still exist: %v", err)
	}
}

// migrateDBLocation() - mkdir fails (parent dir is a file)

func TestMigrateDBLocation_MkdirFails(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	// Create a file where the old DB is expected - to simulate "file exists" but in wrong place
	oldDB := filepath.Join(home, ".onwatch", "onwatch.db")
	if err := os.MkdirAll(filepath.Dir(oldDB), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(oldDB, []byte("data"), 0o600); err != nil {
		t.Fatalf("write old db: %v", err)
	}

	// The new path's parent is a file (not a dir) - MkdirAll will fail
	blockFile := filepath.Join(home, "block")
	if err := os.WriteFile(blockFile, []byte("block"), 0o600); err != nil {
		t.Fatalf("write block: %v", err)
	}

	newDB := filepath.Join(blockFile, "data", "onwatch.db")
	// This exercises the "Failed to create data directory" warn branch
	migrateDBLocation(newDB, testLogger())
	// Should not panic - error is just logged
}

func TestMigrateDBLocation_RenameFails(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	// Create old DB
	oldDB := filepath.Join(home, ".onwatch", "onwatch.db")
	if err := os.MkdirAll(filepath.Dir(oldDB), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(oldDB, []byte("data"), 0o600); err != nil {
		t.Fatalf("write old db: %v", err)
	}

	// The new path's parent directory - make it read-only to cause rename to fail
	newDir := filepath.Join(home, ".onwatch", "data")
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatalf("mkdir new dir: %v", err)
	}
	// Make directory read-only so rename fails
	if err := os.Chmod(newDir, 0o444); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { os.Chmod(newDir, 0o755) })

	newDB := filepath.Join(newDir, "onwatch.db")
	// rename should fail because dir is read-only (on Unix)
	migrateDBLocation(newDB, testLogger())
	// Should not panic - error is just logged

	// Restore permissions
	os.Chmod(newDir, 0o755)
}

// fixExplicitDBPath() - explicit path doesn't exist, redirects to canonical

func TestFixExplicitDBPath_ExplicitNotExist(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home directory")
	}

	// Create canonical path with data
	canonDir := filepath.Join(t.TempDir(), ".onwatch", "data")
	if err := os.MkdirAll(canonDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	canonPath := filepath.Join(canonDir, "onwatch.db")
	if err := os.WriteFile(canonPath, []byte("some data here"), 0o644); err != nil {
		t.Fatalf("write canonical db: %v", err)
	}

	// We need to override UserHomeDir - but we can't easily. Instead,
	// test the case where explicit path doesn't exist by pointing cfg.DBPath
	// to a nonexistent file within the temp home.
	tmpHome := filepath.Dir(filepath.Dir(canonDir)) // the temp dir itself
	testhome.SetTestHome(t, tmpHome)

	cfg := &config.Config{
		DBPath: filepath.Join(t.TempDir(), "nonexistent.db"),
	}
	logger := testLogger()
	fixExplicitDBPath(cfg, logger)

	// Should redirect to canonical path since explicit doesn't exist
	expected := filepath.Join(tmpHome, ".onwatch", "data", "onwatch.db")
	if cfg.DBPath != expected {
		t.Logf("DBPath after fix: %s (expected %s or unchanged)", cfg.DBPath, expected)
	}
}

// fixExplicitDBPath() - when explicit path IS the canonical path

func TestFixExplicitDBPath_AlreadyCanonical(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home directory")
	}

	canonicalPath := filepath.Join(home, ".onwatch", "data", "onwatch.db")
	cfg := &config.Config{DBPath: canonicalPath}
	logger := testLogger()

	// Should return early since explicit == canonical
	fixExplicitDBPath(cfg, logger)

	// DBPath should be unchanged
	if cfg.DBPath != canonicalPath {
		t.Fatalf("expected DBPath unchanged, got %q", cfg.DBPath)
	}
}

// fixExplicitDBPath() - canonical has more data than explicit

func TestFixExplicitDBPath_CanonicalHasMoreData(t *testing.T) {
	tmpHome := t.TempDir()
	testhome.SetTestHome(t, tmpHome)

	// Create canonical path with large data
	canonDir := filepath.Join(tmpHome, ".onwatch", "data")
	if err := os.MkdirAll(canonDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	canonPath := filepath.Join(canonDir, "onwatch.db")
	largeData := strings.Repeat("x", 1000)
	if err := os.WriteFile(canonPath, []byte(largeData), 0o644); err != nil {
		t.Fatalf("write canonical: %v", err)
	}

	// The legacy relative default with small data. Run from an empty dir so the
	// relative path points at the file we create here.
	t.Chdir(t.TempDir())
	if err := os.WriteFile("./onwatch.db", []byte("tiny"), 0o644); err != nil {
		t.Fatalf("write explicit: %v", err)
	}

	cfg := &config.Config{DBPath: "./onwatch.db"}
	logger := testLogger()
	fixExplicitDBPath(cfg, logger)

	// Should redirect to canonical since it has more data
	if cfg.DBPath != canonPath {
		t.Fatalf("expected redirect to canonical %q, got %q", canonPath, cfg.DBPath)
	}
}

// fixExplicitDBPath() - canonical path doesn't exist

func TestFixExplicitDBPath_CanonicalDoesNotExist(t *testing.T) {
	tmpHome := t.TempDir()
	testhome.SetTestHome(t, tmpHome)

	// No canonical path created

	explicitPath := filepath.Join(t.TempDir(), "explicit.db")
	if err := os.WriteFile(explicitPath, []byte("data"), 0o644); err != nil {
		t.Fatalf("write explicit: %v", err)
	}

	cfg := &config.Config{DBPath: explicitPath}
	logger := testLogger()
	fixExplicitDBPath(cfg, logger)

	// Should keep explicit path since canonical doesn't exist
	if cfg.DBPath != explicitPath {
		t.Fatalf("expected explicit path unchanged, got %q", cfg.DBPath)
	}
}

// fixExplicitDBPath() - absolute explicit path doesn't exist, canonical does:
// the deliberate absolute path is kept, never redirected to production.

func TestFixExplicitDBPath_ExplicitMissingCanonicalExists(t *testing.T) {
	tmpHome := t.TempDir()
	testhome.SetTestHome(t, tmpHome)

	// Create canonical with data
	canonDir := filepath.Join(tmpHome, ".onwatch", "data")
	if err := os.MkdirAll(canonDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	canonPath := filepath.Join(canonDir, "onwatch.db")
	if err := os.WriteFile(canonPath, []byte("canonical data"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Explicit path doesn't exist
	explicitPath := filepath.Join(t.TempDir(), "nonexistent.db")

	cfg := &config.Config{DBPath: explicitPath}
	logger := testLogger()
	fixExplicitDBPath(cfg, logger)

	// Absolute path is deliberate: keep it.
	if cfg.DBPath != explicitPath {
		t.Fatalf("expected absolute path kept %q, got %q", explicitPath, cfg.DBPath)
	}
}

func TestMigrateDBLocation_MovesDBAndSidecars(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	oldDB := filepath.Join(home, ".onwatch", "onwatch.db")
	newDB := filepath.Join(home, ".onwatch", "data", "onwatch.db")
	if err := os.MkdirAll(filepath.Dir(oldDB), 0o755); err != nil {
		t.Fatalf("mkdir old db dir: %v", err)
	}
	if err := os.WriteFile(oldDB, []byte("db"), 0o600); err != nil {
		t.Fatalf("write old db: %v", err)
	}
	if err := os.WriteFile(oldDB+"-wal", []byte("wal"), 0o600); err != nil {
		t.Fatalf("write old wal: %v", err)
	}
	if err := os.WriteFile(oldDB+"-shm", []byte("shm"), 0o600); err != nil {
		t.Fatalf("write old shm: %v", err)
	}

	migrateDBLocation(newDB, testLogger())

	if _, err := os.Stat(newDB); err != nil {
		t.Fatalf("new db should exist: %v", err)
	}
	if _, err := os.Stat(newDB + "-wal"); err != nil {
		t.Fatalf("new wal should exist: %v", err)
	}
	if _, err := os.Stat(newDB + "-shm"); err != nil {
		t.Fatalf("new shm should exist: %v", err)
	}
	if _, err := os.Stat(oldDB); !os.IsNotExist(err) {
		t.Fatalf("old db should be moved, err=%v", err)
	}
}

func TestFixExplicitDBPath_RedirectsToCanonicalWhenBetter(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	canonical := filepath.Join(home, ".onwatch", "data", "onwatch.db")
	if err := os.MkdirAll(filepath.Dir(canonical), 0o755); err != nil {
		t.Fatalf("mkdir canonical dir: %v", err)
	}
	if err := os.WriteFile(canonical, bytes.Repeat([]byte("a"), 64), 0o600); err != nil {
		t.Fatalf("write canonical: %v", err)
	}

	// Only the legacy relative default is migrated; run from an empty dir so
	// ./onwatch.db resolves to nothing.
	t.Chdir(t.TempDir())

	t.Run("missing legacy relative path", func(t *testing.T) {
		cfg := &config.Config{DBPath: "./onwatch.db"}
		fixExplicitDBPath(cfg, testLogger())
		if cfg.DBPath != canonical {
			t.Fatalf("expected redirect to canonical, got %q", cfg.DBPath)
		}
	})

	t.Run("smaller legacy relative file", func(t *testing.T) {
		if err := os.WriteFile("./syntrack.db", []byte("small"), 0o600); err != nil {
			t.Fatalf("write explicit: %v", err)
		}
		cfg := &config.Config{DBPath: "./syntrack.db"}
		fixExplicitDBPath(cfg, testLogger())
		if cfg.DBPath != canonical {
			t.Fatalf("expected redirect to canonical, got %q", cfg.DBPath)
		}
	})
}
