package backup

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestBackupAndRestoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "onwatch.db")
	db, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE samples (id INTEGER PRIMARY KEY, used REAL); INSERT INTO samples (used) VALUES (0.25);`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	dest := filepath.Join(dir, "copy.db")
	ctx := context.Background()
	if err := Backup(ctx, src, dest); err != nil {
		t.Fatal(err)
	}
	if err := Integrity(ctx, dest); err != nil {
		t.Fatal(err)
	}

	restored := filepath.Join(dir, "restored.db")
	if err := Restore(ctx, dest, restored, func(int) bool { return false }, 0); err != nil {
		t.Fatal(err)
	}
	check, err := sql.Open("sqlite", restored)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	var used float64
	if err := check.QueryRow(`SELECT used FROM samples`).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if used != 0.25 {
		t.Fatalf("used %v", used)
	}
}

func TestRestoreRefusesALiveProcess(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.db")
	db, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE t (n INTEGER);`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	dest := filepath.Join(dir, "b.db")
	if err := Backup(context.Background(), src, dest); err != nil {
		t.Fatal(err)
	}
	err = Restore(context.Background(), dest, src, func(pid int) bool { return pid == 42 }, 42)
	if err == nil {
		t.Fatal("restore ran while the process was alive")
	}
}
