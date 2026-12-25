package backup

import (
	"context"
	"database/sql"
	"os"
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

func TestRestoreCleansStaleWALAndSHM(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "live.db")
	db, err := sql.Open("sqlite", live)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0; CREATE TABLE samples (id INTEGER PRIMARY KEY, used REAL); INSERT INTO samples (used) VALUES (0.25);`); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	snap := filepath.Join(dir, "backup.db")
	if err := Backup(ctx, live, snap); err != nil {
		t.Fatal(err)
	}

	// Keep a reader open so the second write stays inside the WAL file.
	reader, err := sql.Open("sqlite", live)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := reader.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var before float64
	if err := tx.QueryRow(`SELECT used FROM samples`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO samples (used) VALUES (0.99);`); err != nil {
		t.Fatal(err)
	}
	walBytes, err := os.ReadFile(live + "-wal")
	if err != nil || len(walBytes) == 0 {
		t.Fatalf("expected non-empty WAL sidecar, err=%v len=%d", err, len(walBytes))
	}
	shmBytes, _ := os.ReadFile(live + "-shm")
	_ = tx.Rollback()
	_ = reader.Close()
	_ = db.Close()

	// Simulate stale sidecars remaining on disk before Restore runs.
	if err := os.WriteFile(live+"-wal", walBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if len(shmBytes) > 0 {
		if err := os.WriteFile(live+"-shm", shmBytes, 0600); err != nil {
			t.Fatal(err)
		}
	}

	if err := Restore(ctx, snap, live, func(int) bool { return false }, 0); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	if _, err := os.Stat(live + "-wal"); !os.IsNotExist(err) {
		t.Fatalf("expected stale WAL to be removed/moved aside, stat err=%v", err)
	}
	if _, err := os.Stat(live + "-shm"); !os.IsNotExist(err) {
		t.Fatalf("expected stale SHM to be removed/moved aside, stat err=%v", err)
	}

	check, err := sql.Open("sqlite", live)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	var count int
	var sum float64
	if err := check.QueryRow(`SELECT COUNT(*), SUM(used) FROM samples`).Scan(&count, &sum); err != nil {
		t.Fatal(err)
	}
	if count != 1 || sum != 0.25 {
		t.Fatalf("stale WAL leaked into restored DB: count=%d sum=%v", count, sum)
	}
}
