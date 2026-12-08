// Package backup copies a SQLite database with VACUUM INTO and checks the
// copy. Restore refuses to replace a database while a process still holds the
// recorded pid, and it keeps the previous file beside the destination.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Backup writes a consistent copy of srcPath to destPath.
func Backup(ctx context.Context, srcPath, destPath string) error {
	if err := checkPaths(srcPath, destPath); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0700); err != nil {
		return err
	}
	if _, err := os.Stat(destPath); err == nil {
		return fmt.Errorf("backup: %s already exists", destPath)
	}
	db, err := sql.Open("sqlite", srcPath)
	if err != nil {
		return err
	}
	defer db.Close()
	quoted, err := quotePath(destPath)
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO "+quoted); err != nil {
		return fmt.Errorf("backup: vacuum into: %w", err)
	}
	return Integrity(ctx, destPath)
}

// Restore replaces destPath with a checked copy of srcPath. When pid is
// alive, restore stops. The previous destination is renamed aside first.
func Restore(ctx context.Context, srcPath, destPath string, pidAlive func(int) bool, pid int) error {
	if err := checkPaths(srcPath, destPath); err != nil {
		return err
	}
	if err := Integrity(ctx, srcPath); err != nil {
		return fmt.Errorf("backup: source failed integrity check: %w", err)
	}
	if pid > 0 && pidAlive != nil && pidAlive(pid) {
		return fmt.Errorf("backup: process %d is still running; stop it before restore", pid)
	}
	if _, err := os.Stat(destPath); err == nil {
		aside := destPath + ".before-restore-" + time.Now().UTC().Format("20060102T150405Z")
		if err := os.Rename(destPath, aside); err != nil {
			return fmt.Errorf("backup: could not move the current database aside: %w", err)
		}
	}
	if err := copyFile(srcPath, destPath); err != nil {
		return err
	}
	return Integrity(ctx, destPath)
}

// Integrity runs PRAGMA integrity_check and requires the single result "ok".
func Integrity(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("backup: integrity_check returned %q", result)
	}
	return nil
}

func checkPaths(src, dest string) error {
	if src == "" || dest == "" {
		return errors.New("backup: source and destination are required")
	}
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	absDest, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	if absSrc == absDest {
		return errors.New("backup: source and destination are the same file")
	}
	if _, err := os.Stat(src); err != nil {
		return err
	}
	return nil
}

func quotePath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if strings.ContainsAny(abs, "'\n\r") {
		return "", errors.New("backup: destination path contains a quote or newline")
	}
	return "'" + abs + "'", nil
}

func copyFile(src, dest string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}
