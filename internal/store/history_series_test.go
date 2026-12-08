package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestQuotaHistoryReadsAnthropicAndRefusesUnknown(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "onwatch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	reset := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)
	start := reset.Add(-4 * time.Hour)
	for i, used := range []float64{10, 20, 30, 40} {
		at := start.Add(time.Duration(i) * time.Hour)
		res, err := s.db.Exec(
			`INSERT INTO anthropic_snapshots (captured_at, raw_json, quota_count, account_id) VALUES (?, '{}', 1, 7)`,
			at.Format(time.RFC3339Nano),
		)
		if err != nil {
			t.Fatal(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(
			`INSERT INTO anthropic_quota_values (snapshot_id, quota_name, utilization, resets_at) VALUES (?, 'five_hour', ?, ?)`,
			id, used, reset.Format(time.RFC3339Nano),
		); err != nil {
			t.Fatal(err)
		}
	}

	points, err := s.QuotaHistory("anthropic", "five_hour", 7, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 4 {
		t.Fatalf("points %d", len(points))
	}
	if !points[0].At.Before(points[3].At) {
		t.Fatal("points are not oldest first")
	}
	if points[3].Utilization != 40 || !points[3].ResetKnown {
		t.Fatalf("last point %+v", points[3])
	}
	names, err := s.QuotaNames("anthropic")
	if err != nil || len(names) != 1 || names[0] != "five_hour" {
		t.Fatalf("names %v err %v", names, err)
	}
	if _, err := s.QuotaHistory("qwen", "five_hour", -1, 10); err == nil {
		t.Fatal("unmapped provider returned history")
	}
	if _, err := s.QuotaHistory("deepseek", "balance", -1, 10); err == nil {
		t.Fatal("deepseek balance was treated as a quota window")
	}

	at := reset.Add(-time.Hour)
	res, err := s.db.Exec(`INSERT INTO grok_snapshots (captured_at, account_id, raw_json, quota_count) VALUES (?, 3, '{}', 1)`, at.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO grok_quota_values (snapshot_id, quota_name, utilization, resets_at) VALUES (?, 'credits', 12, ?)`, id, reset.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	grok, err := s.QuotaHistory("grok", "credits", 3, 10)
	if err != nil || len(grok) != 1 || grok[0].Utilization != 12 {
		t.Fatalf("grok %+v err %v", grok, err)
	}
}
