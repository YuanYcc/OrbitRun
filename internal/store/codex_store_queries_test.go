package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestCodexStore_CreateCloseCodexCycle(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetsAt := now.Add(5 * time.Hour)
	id, err := s.CreateCodexCycle(DefaultCodexAccountID, "five_hour", now, &resetsAt)
	if err != nil {
		t.Fatalf("CreateCodexCycle: %v", err)
	}
	if id <= 0 {
		t.Fatalf("Expected positive ID, got %d", id)
	}

	// Update cycle
	err = s.UpdateCodexCycle(DefaultCodexAccountID, "five_hour", 0.75, 0.5)
	if err != nil {
		t.Fatalf("UpdateCodexCycle: %v", err)
	}

	// Close cycle
	endTime := now.Add(5 * time.Hour)
	err = s.CloseCodexCycle(DefaultCodexAccountID, "five_hour", endTime, 0.75, 0.5)
	if err != nil {
		t.Fatalf("CloseCodexCycle: %v", err)
	}

	// Verify history
	history, err := s.QueryCodexCycleHistory(DefaultCodexAccountID, "five_hour")
	if err != nil {
		t.Fatalf("QueryCodexCycleHistory: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("Expected 1 cycle in history, got %d", len(history))
	}
	if history[0].PeakUtilization != 0.75 {
		t.Fatalf("Expected peak 0.75, got %f", history[0].PeakUtilization)
	}
}

func TestCodexStore_CreateCodexCycle_NilResetsAt(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	id, err := s.CreateCodexCycle(DefaultCodexAccountID, "daily", now, nil)
	if err != nil {
		t.Fatalf("CreateCodexCycle with nil resetsAt: %v", err)
	}
	if id <= 0 {
		t.Fatalf("Expected positive ID, got %d", id)
	}
}

func TestCodexStore_InsertWithQuotas_QueryRange_WithLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetsAt := now.Add(5 * time.Hour)
	balance := 42.5

	for i := 0; i < 4; i++ {
		snapshot := &api.CodexSnapshot{
			CapturedAt:     now.Add(time.Duration(i) * time.Hour),
			PlanType:       "pro",
			CreditsBalance: &balance,
			RawJSON:        "{}",
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: float64(i) * 0.2, ResetsAt: &resetsAt, Status: "active"},
				{Name: "daily", Utilization: float64(i) * 0.1, ResetsAt: nil, Status: ""},
			},
		}
		_, err := s.InsertCodexSnapshot(snapshot)
		if err != nil {
			t.Fatalf("InsertCodexSnapshot[%d]: %v", i, err)
		}
	}

	start := now.Add(-1 * time.Hour)
	end := now.Add(10 * time.Hour)

	// Query with limit
	results, err := s.QueryCodexRange(DefaultCodexAccountID, start, end, 2)
	if err != nil {
		t.Fatalf("QueryCodexRange with limit: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Expected 2 snapshots with limit, got %d", len(results))
	}
	if results[0].PlanType != "pro" {
		t.Fatalf("Expected planType pro, got %s", results[0].PlanType)
	}
	if results[0].CreditsBalance == nil {
		t.Fatal("Expected CreditsBalance, got nil")
	}

	// Verify quotas loaded including status and resetsAt
	if len(results[0].Quotas) != 2 {
		t.Fatalf("Expected 2 quotas, got %d", len(results[0].Quotas))
	}
	foundWithResetsAt := false
	foundWithStatus := false
	for _, q := range results[0].Quotas {
		if q.Name == "five_hour" {
			if q.ResetsAt != nil {
				foundWithResetsAt = true
			}
			if q.Status == "active" {
				foundWithStatus = true
			}
		}
	}
	if !foundWithResetsAt {
		t.Fatal("Expected five_hour quota to have ResetsAt")
	}
	if !foundWithStatus {
		t.Fatal("Expected five_hour quota to have Status 'active'")
	}
}

func TestCodexStore_QueryAllCodexQuotaNames(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetsAt := now.Add(5 * time.Hour)

	snap := &api.CodexSnapshot{
		CapturedAt: now,
		PlanType:   "pro",
		RawJSON:    "{}",
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 0.3, ResetsAt: &resetsAt},
			{Name: "daily", Utilization: 0.1},
		},
	}
	_, err = s.InsertCodexSnapshot(snap)
	if err != nil {
		t.Fatalf("InsertCodexSnapshot: %v", err)
	}

	names, err := s.QueryAllCodexQuotaNames()
	if err != nil {
		t.Fatalf("QueryAllCodexQuotaNames: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("Expected 2 quota names, got %d", len(names))
	}
}

func TestCodexStore_QueryCodexCycleHistory_WithLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)

	for i := 0; i < 5; i++ {
		start := now.Add(time.Duration(i) * 24 * time.Hour)
		resetsAt := start.Add(5 * time.Hour)
		_, err := s.CreateCodexCycle(DefaultCodexAccountID, "five_hour", start, &resetsAt)
		if err != nil {
			t.Fatalf("CreateCodexCycle[%d]: %v", i, err)
		}
		end := start.Add(5 * time.Hour)
		err = s.CloseCodexCycle(DefaultCodexAccountID, "five_hour", end, float64(i)*0.1, float64(i)*0.05)
		if err != nil {
			t.Fatalf("CloseCodexCycle[%d]: %v", i, err)
		}
	}

	history, err := s.QueryCodexCycleHistory(DefaultCodexAccountID, "five_hour", 3)
	if err != nil {
		t.Fatalf("QueryCodexCycleHistory with limit: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("Expected 3 cycles with limit, got %d", len(history))
	}
}

func TestCodexStore_QueryCodexUtilizationSeries(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetsAt := now.Add(5 * time.Hour)

	for i := 0; i < 3; i++ {
		snap := &api.CodexSnapshot{
			CapturedAt: now.Add(time.Duration(i) * time.Hour),
			PlanType:   "pro",
			RawJSON:    "{}",
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: float64(i) * 0.2, ResetsAt: &resetsAt, Status: "active"},
			},
		}
		_, err := s.InsertCodexSnapshot(snap)
		if err != nil {
			t.Fatalf("InsertCodexSnapshot[%d]: %v", i, err)
		}
	}

	series, err := s.QueryCodexUtilizationSeries(DefaultCodexAccountID, "five_hour", now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("QueryCodexUtilizationSeries: %v", err)
	}
	if len(series) != 3 {
		t.Fatalf("Expected 3 points, got %d", len(series))
	}
}

func TestCodexStore_QueryLatestCodex_FullData(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetsAt := now.Add(5 * time.Hour)
	balance := 42.5

	snap := &api.CodexSnapshot{
		CapturedAt:     now,
		PlanType:       "pro",
		CreditsBalance: &balance,
		RawJSON:        "{}",
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 0.3, ResetsAt: &resetsAt, Status: "active"},
			{Name: "daily", Utilization: 0.1, ResetsAt: nil, Status: ""},
		},
	}

	_, err = s.InsertCodexSnapshot(snap)
	if err != nil {
		t.Fatalf("InsertCodexSnapshot: %v", err)
	}

	latest, err := s.QueryLatestCodex(DefaultCodexAccountID)
	if err != nil {
		t.Fatalf("QueryLatestCodex: %v", err)
	}
	if latest == nil {
		t.Fatal("Expected snapshot, got nil")
	}
	if latest.PlanType != "pro" {
		t.Fatalf("Expected planType pro, got %s", latest.PlanType)
	}
	if latest.CreditsBalance == nil {
		t.Fatal("Expected CreditsBalance, got nil")
	}
	if *latest.CreditsBalance != 42.5 {
		t.Fatalf("Expected 42.5, got %f", *latest.CreditsBalance)
	}
	if len(latest.Quotas) != 2 {
		t.Fatalf("Expected 2 quotas, got %d", len(latest.Quotas))
	}

	// Verify resetsAt and status on quotas
	for _, q := range latest.Quotas {
		if q.Name == "five_hour" {
			if q.ResetsAt == nil {
				t.Fatal("Expected ResetsAt on five_hour quota")
			}
			if q.Status != "active" {
				t.Fatalf("Expected status 'active', got %s", q.Status)
			}
		}
	}
}

func TestCodexStore_QueryCodexCyclesSince_WithData(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)

	for i := 0; i < 3; i++ {
		start := now.Add(time.Duration(i) * 24 * time.Hour)
		resetsAt := start.Add(5 * time.Hour)
		_, err := s.CreateCodexCycle(DefaultCodexAccountID, "five_hour", start, &resetsAt)
		if err != nil {
			t.Fatalf("CreateCodexCycle[%d]: %v", i, err)
		}
		end := start.Add(5 * time.Hour)
		err = s.CloseCodexCycle(DefaultCodexAccountID, "five_hour", end, float64(i)*0.1, float64(i)*0.05)
		if err != nil {
			t.Fatalf("CloseCodexCycle[%d]: %v", i, err)
		}
	}

	cycles, err := s.QueryCodexCyclesSince(DefaultCodexAccountID, "five_hour", now.Add(-1*time.Hour))
	if err != nil {
		t.Fatalf("QueryCodexCyclesSince: %v", err)
	}
	if len(cycles) != 3 {
		t.Fatalf("Expected 3 cycles, got %d", len(cycles))
	}
}

// Insert data with invalid time formats to trigger parse errors.

func TestCodexStore_QueryCodexCycleHistory_ParseError(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	// Insert a cycle with an invalid cycle_start time format
	_, err = s.db.Exec(
		`INSERT INTO codex_reset_cycles (quota_name, cycle_start, cycle_end, peak_utilization, total_delta)
		VALUES ('five_hour', 'not-a-time', ?, 0.5, 0.1)`,
		time.Now().UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryCodexCycleHistory(DefaultCodexAccountID, "five_hour")
	if err == nil {
		t.Fatal("Expected error from invalid time format in cycle_start")
	}
}

func TestCodexStore_QueryCodexCyclesSince_ParseError(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	// Insert a cycle with an invalid cycle_start time format
	_, err = s.db.Exec(
		`INSERT INTO codex_reset_cycles (quota_name, cycle_start, cycle_end, peak_utilization, total_delta)
		VALUES ('five_hour', 'bad-time', ?, 0.5, 0.1)`,
		time.Now().UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryCodexCyclesSince(DefaultCodexAccountID, "five_hour", time.Now().Add(-time.Hour))
	if err == nil {
		t.Fatal("Expected error from invalid time format")
	}
}

func TestCodexStore_QueryActiveCodexCycle_ParseErrorCycleStart(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	// Insert an active cycle with an invalid cycle_start
	_, err = s.db.Exec(
		`INSERT INTO codex_reset_cycles (quota_name, cycle_start, peak_utilization, total_delta)
		VALUES ('five_hour', 'bad-time', 0.5, 0.1)`,
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryActiveCodexCycle(DefaultCodexAccountID, "five_hour")
	if err == nil {
		t.Fatal("Expected error from invalid cycle_start time format")
	}
}

func TestCodexStore_QueryActiveCodexCycle_WithResetsAt(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(5 * time.Hour)

	_, err = s.CreateCodexCycle(DefaultCodexAccountID, "five_hour", now, &resetsAt)
	if err != nil {
		t.Fatalf("CreateCodexCycle: %v", err)
	}

	cycle, err := s.QueryActiveCodexCycle(DefaultCodexAccountID, "five_hour")
	if err != nil {
		t.Fatalf("QueryActiveCodexCycle: %v", err)
	}
	if cycle == nil {
		t.Fatal("Expected active cycle")
	}
	if cycle.ResetsAt == nil {
		t.Error("Expected ResetsAt to be set")
	}
	if cycle.CycleEnd != nil {
		t.Error("Expected CycleEnd to be nil for active cycle")
	}
}

func TestCodexStore_QueryActiveCodexCycle_NoResetsAt(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC()
	_, err = s.CreateCodexCycle(DefaultCodexAccountID, "five_hour", now, nil)
	if err != nil {
		t.Fatalf("CreateCodexCycle: %v", err)
	}

	cycle, err := s.QueryActiveCodexCycle(DefaultCodexAccountID, "five_hour")
	if err != nil {
		t.Fatalf("QueryActiveCodexCycle: %v", err)
	}
	if cycle == nil {
		t.Fatal("Expected active cycle")
	}
	if cycle.ResetsAt != nil {
		t.Errorf("Expected nil ResetsAt, got %v", cycle.ResetsAt)
	}
}

func TestCodexStore_QueryActiveCodexCycle_Empty(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	cycle, err := s.QueryActiveCodexCycle(DefaultCodexAccountID, "nonexistent")
	if err != nil {
		t.Fatalf("QueryActiveCodexCycle: %v", err)
	}
	if cycle != nil {
		t.Error("Expected nil for no active cycle")
	}
}
