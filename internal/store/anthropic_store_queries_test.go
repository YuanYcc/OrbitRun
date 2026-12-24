package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestAnthropicStore_QueryAnthropicRange_WithResetsAt(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetTime := now.Add(5 * time.Hour)
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: now,
		RawJSON:    "{}",
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 0.3, ResetsAt: &resetTime},
			{Name: "seven_day_sonnet", Utilization: 0.1, ResetsAt: nil},
		},
	}

	_, err = s.InsertAnthropicSnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAnthropicSnapshot: %v", err)
	}

	start := now.Add(-1 * time.Hour)
	end := now.Add(1 * time.Hour)
	results, err := s.QueryAnthropicRange(start, end)
	if err != nil {
		t.Fatalf("QueryAnthropicRange: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Expected 1 snapshot, got %d", len(results))
	}
	if len(results[0].Quotas) != 2 {
		t.Fatalf("Expected 2 quotas, got %d", len(results[0].Quotas))
	}

	// Verify resetsAt was loaded
	foundWithReset := false
	for _, q := range results[0].Quotas {
		if q.Name == "five_hour" && q.ResetsAt != nil {
			foundWithReset = true
		}
	}
	if !foundWithReset {
		t.Fatal("Expected five_hour quota to have ResetsAt")
	}
}

func TestAnthropicStore_QueryAllAnthropicQuotaNames(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetsAt := now.Add(5 * time.Hour)

	_, err = s.CreateAnthropicCycle("five_hour", now, &resetsAt)
	if err != nil {
		t.Fatalf("CreateAnthropicCycle: %v", err)
	}
	_, err = s.CreateAnthropicCycle("seven_day_sonnet", now, &resetsAt)
	if err != nil {
		t.Fatalf("CreateAnthropicCycle: %v", err)
	}

	names, err := s.QueryAllAnthropicQuotaNames()
	if err != nil {
		t.Fatalf("QueryAllAnthropicQuotaNames: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("Expected 2 quota names, got %d", len(names))
	}
}

// TestAnthropicStore_FiltersUnknownQuotaKeys asserts that historical rows for
// experimental/unknown quota keys (e.g. seven_day_omelette) are filtered out
// of every read path that feeds the dashboard and menubar.
func TestAnthropicStore_FiltersUnknownQuotaKeys(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	// Insert a snapshot whose quotas include a known key + an unknown one.
	// We go through the raw DB because the public ingestion API already
	// whitelists names via api.ActiveQuotaNames - the point of this test is
	// to verify read-path behavior on legacy rows.
	snapshotRes, err := s.db.Exec(
		`INSERT INTO anthropic_snapshots (captured_at, raw_json, quota_count, account_id) VALUES (?, ?, ?, ?)`,
		now.Format(time.RFC3339Nano), `{}`, 2, s.AnthropicDefaultAccountID(),
	)
	if err != nil {
		t.Fatalf("insert snapshot: %v", err)
	}
	snapshotID, _ := snapshotRes.LastInsertId()
	for _, q := range []struct {
		name string
		util float64
	}{
		{"five_hour", 42.0},
		{"seven_day_omelette", 0.0},
	} {
		if _, err := s.db.Exec(
			`INSERT INTO anthropic_quota_values (snapshot_id, quota_name, utilization) VALUES (?, ?, ?)`,
			snapshotID, q.name, q.util,
		); err != nil {
			t.Fatalf("insert quota %s: %v", q.name, err)
		}
	}
	// Also insert a reset cycle for the unknown key.
	if _, err := s.db.Exec(
		`INSERT INTO anthropic_reset_cycles (quota_name, cycle_start, account_id) VALUES (?, ?, ?)`,
		"seven_day_omelette", now.Format(time.RFC3339Nano), s.AnthropicDefaultAccountID(),
	); err != nil {
		t.Fatalf("insert cycle: %v", err)
	}

	// QueryLatestAnthropic: only known key should appear.
	snap, err := s.QueryLatestAnthropic()
	if err != nil {
		t.Fatalf("QueryLatestAnthropic: %v", err)
	}
	if snap == nil || len(snap.Quotas) != 1 || snap.Quotas[0].Name != "five_hour" {
		t.Fatalf("expected only five_hour, got %+v", snap)
	}

	// QueryAnthropicLatestPerQuota: same.
	latest, err := s.QueryAnthropicLatestPerQuota()
	if err != nil {
		t.Fatalf("QueryAnthropicLatestPerQuota: %v", err)
	}
	for _, q := range latest {
		if q.Name == "seven_day_omelette" {
			t.Fatalf("unknown quota leaked: %+v", q)
		}
	}

	// QueryAllAnthropicQuotaNames: reset-cycle entry must also be filtered.
	names, err := s.QueryAllAnthropicQuotaNames()
	if err != nil {
		t.Fatalf("QueryAllAnthropicQuotaNames: %v", err)
	}
	for _, n := range names {
		if n == "seven_day_omelette" {
			t.Fatalf("unknown quota leaked from reset_cycles: %s", n)
		}
	}
}

func TestAnthropicStore_QueryAnthropicUtilizationSeries(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetsAt := now.Add(5 * time.Hour)

	// Create cycle
	_, err = s.CreateAnthropicCycle("five_hour", now, &resetsAt)
	if err != nil {
		t.Fatalf("CreateAnthropicCycle: %v", err)
	}

	// Insert snapshots with quota values
	for i := 0; i < 3; i++ {
		snap := &api.AnthropicSnapshot{
			CapturedAt: now.Add(time.Duration(i) * time.Hour),
			RawJSON:    "{}",
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(i) * 0.1, ResetsAt: &resetsAt},
			},
		}
		_, err := s.InsertAnthropicSnapshot(snap)
		if err != nil {
			t.Fatalf("InsertAnthropicSnapshot[%d]: %v", i, err)
		}
	}

	series, err := s.QueryAnthropicUtilizationSeries("five_hour", now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("QueryAnthropicUtilizationSeries: %v", err)
	}
	if len(series) != 3 {
		t.Fatalf("Expected 3 points, got %d", len(series))
	}
}

func TestAnthropicStore_QueryAnthropicCyclesSince(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetsAt := now.Add(5 * time.Hour)

	for i := 0; i < 3; i++ {
		start := now.Add(time.Duration(i) * 24 * time.Hour)
		_, err := s.CreateAnthropicCycle("five_hour", start, &resetsAt)
		if err != nil {
			t.Fatalf("CreateAnthropicCycle[%d]: %v", i, err)
		}
		end := start.Add(5 * time.Hour)
		err = s.CloseAnthropicCycle("five_hour", end, float64(i)*0.1, float64(i)*0.05)
		if err != nil {
			t.Fatalf("CloseAnthropicCycle[%d]: %v", i, err)
		}
	}

	// Query since before first cycle
	cycles, err := s.QueryAnthropicCyclesSince("five_hour", now.Add(-1*time.Hour))
	if err != nil {
		t.Fatalf("QueryAnthropicCyclesSince: %v", err)
	}
	if len(cycles) != 3 {
		t.Fatalf("Expected 3 cycles, got %d", len(cycles))
	}

	// Query since after second cycle
	cycles, err = s.QueryAnthropicCyclesSince("five_hour", now.Add(2*24*time.Hour))
	if err != nil {
		t.Fatalf("QueryAnthropicCyclesSince filtered: %v", err)
	}
	if len(cycles) != 1 {
		t.Fatalf("Expected 1 cycle, got %d", len(cycles))
	}
}

func TestAnthropicStore_QueryAnthropicCycleHistory_WithData(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetsAt := now.Add(5 * time.Hour)

	for i := 0; i < 3; i++ {
		start := now.Add(time.Duration(i) * 24 * time.Hour)
		_, err := s.CreateAnthropicCycle("five_hour", start, &resetsAt)
		if err != nil {
			t.Fatalf("CreateAnthropicCycle[%d]: %v", i, err)
		}
		end := start.Add(5 * time.Hour)
		err = s.CloseAnthropicCycle("five_hour", end, float64(i)*0.2, float64(i)*0.1)
		if err != nil {
			t.Fatalf("CloseAnthropicCycle[%d]: %v", i, err)
		}
	}

	// With limit
	history, err := s.QueryAnthropicCycleHistory("five_hour", 2)
	if err != nil {
		t.Fatalf("QueryAnthropicCycleHistory with limit: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("Expected 2 cycles with limit, got %d", len(history))
	}

	// Without limit
	history, err = s.QueryAnthropicCycleHistory("five_hour")
	if err != nil {
		t.Fatalf("QueryAnthropicCycleHistory without limit: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("Expected 3 cycles, got %d", len(history))
	}
}
