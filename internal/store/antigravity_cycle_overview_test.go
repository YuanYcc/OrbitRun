package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestAntigravityStore_QueryAntigravityCycleOverview_InvalidGroup(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	_, err = s.QueryAntigravityCycleOverview("invalid_group", 10)
	if err == nil {
		t.Error("Expected error for invalid group")
	}
}

func TestAntigravityStore_QueryAntigravityCycleOverview_EmptyGroup(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	// Default group with no data
	rows, err := s.QueryAntigravityCycleOverview("", 10)
	if err != nil {
		t.Fatalf("QueryAntigravityCycleOverview: %v", err)
	}
	if rows != nil {
		t.Errorf("Expected nil rows for empty DB, got %v", rows)
	}
}

func TestAntigravityStore_QueryAntigravityCycleOverview_WithCycles(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	resetTime := base.Add(24 * time.Hour)

	// Insert snapshot so model IDs are registered
	snapshot := &api.AntigravitySnapshot{
		CapturedAt: base,
		Email:      "test@example.com",
		PlanName:   "Pro",
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.8, RemainingPercent: 80, ResetTime: &resetTime},
			{ModelID: "gpt-4o", Label: "GPT 4o", RemainingFraction: 0.7, RemainingPercent: 70, ResetTime: &resetTime},
		},
	}
	_, err = s.InsertAntigravitySnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	// Create and close cycles for claude-4-5-sonnet
	_, err = s.CreateAntigravityCycle("claude-4-5-sonnet", base, &resetTime)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle: %v", err)
	}
	err = s.CloseAntigravityCycle("claude-4-5-sonnet", base.Add(12*time.Hour), 0.2, 0.15)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle: %v", err)
	}

	// Create and close cycles for gpt-4o (same start time)
	_, err = s.CreateAntigravityCycle("gpt-4o", base, &resetTime)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle gpt: %v", err)
	}
	err = s.CloseAntigravityCycle("gpt-4o", base.Add(12*time.Hour), 0.3, 0.25)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle gpt: %v", err)
	}

	rows, err := s.QueryAntigravityCycleOverview(api.AntigravityQuotaGroupClaudeGPT, 10)
	if err != nil {
		t.Fatalf("QueryAntigravityCycleOverview: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("Expected at least 1 grouped cycle row")
	}

	// Verify it's grouped (should be 1 merged row, not 2)
	if len(rows) != 1 {
		t.Errorf("Expected 1 merged cycle row, got %d", len(rows))
	}
}

func TestAntigravityStore_QueryAntigravityCycleOverview_WithActiveCycle(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	resetTime := base.Add(24 * time.Hour)

	// Insert snapshot
	snapshot := &api.AntigravitySnapshot{
		CapturedAt: base,
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.8, RemainingPercent: 80, ResetTime: &resetTime},
		},
	}
	_, err = s.InsertAntigravitySnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	// Create active cycle (no close)
	_, err = s.CreateAntigravityCycle("claude-4-5-sonnet", base, &resetTime)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle: %v", err)
	}

	rows, err := s.QueryAntigravityCycleOverview(api.AntigravityQuotaGroupClaudeGPT, 10)
	if err != nil {
		t.Fatalf("QueryAntigravityCycleOverview: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("Expected at least 1 row with active cycle")
	}

	// Active cycle should have nil CycleEnd
	hasActive := false
	for _, row := range rows {
		if row.CycleEnd == nil {
			hasActive = true
			break
		}
	}
	if !hasActive {
		t.Error("Expected to find an active cycle row")
	}
}

func TestAntigravityStore_QueryAntigravityCycleOverview_MergeSameStartTime(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	resetTime := base.Add(24 * time.Hour)

	// Insert snapshots so model IDs are registered
	snapshot := &api.AntigravitySnapshot{
		CapturedAt: base,
		Email:      "test@test.com",
		PlanName:   "Pro",
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.8, RemainingPercent: 80, ResetTime: &resetTime},
			{ModelID: "gpt-4o", Label: "GPT 4o", RemainingFraction: 0.7, RemainingPercent: 70, ResetTime: &resetTime},
		},
	}
	_, err = s.InsertAntigravitySnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	// Create closed cycles for two models with same start time (truncated to minute)
	_, err = s.CreateAntigravityCycle("claude-4-5-sonnet", base, &resetTime)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle claude: %v", err)
	}
	err = s.CloseAntigravityCycle("claude-4-5-sonnet", base.Add(12*time.Hour), 0.2, 0.15)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle claude: %v", err)
	}

	_, err = s.CreateAntigravityCycle("gpt-4o", base.Add(1*time.Second), &resetTime) // Same minute
	if err != nil {
		t.Fatalf("CreateAntigravityCycle gpt: %v", err)
	}
	err = s.CloseAntigravityCycle("gpt-4o", base.Add(12*time.Hour), 0.3, 0.25)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle gpt: %v", err)
	}

	rows, err := s.QueryAntigravityCycleOverview(api.AntigravityQuotaGroupClaudeGPT, 10)
	if err != nil {
		t.Fatalf("QueryAntigravityCycleOverview: %v", err)
	}

	// Should merge into 1 row since start times are in same minute
	if len(rows) != 1 {
		t.Errorf("Expected 1 merged row, got %d", len(rows))
	}

	if len(rows) > 0 {
		// Peak should be max of the two
		if rows[0].PeakValue < 30.0 { // 0.3 * 100 = 30
			t.Errorf("Expected PeakValue >= 30, got %v", rows[0].PeakValue)
		}
	}
}

func TestAntigravityStore_QueryAntigravityCycleOverview_DifferentStartTimes(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	resetTime1 := base.Add(24 * time.Hour)
	resetTime2 := base.Add(48 * time.Hour)

	snapshot := &api.AntigravitySnapshot{
		CapturedAt: base,
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.8, RemainingPercent: 80, ResetTime: &resetTime1},
		},
	}
	_, err = s.InsertAntigravitySnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	// Insert second snapshot at later time
	snapshot2 := &api.AntigravitySnapshot{
		CapturedAt: base.Add(24 * time.Hour),
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.5, RemainingPercent: 50, ResetTime: &resetTime2},
		},
	}
	_, err = s.InsertAntigravitySnapshot(snapshot2)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	// Create two cycles at different start times
	_, err = s.CreateAntigravityCycle("claude-4-5-sonnet", base, &resetTime1)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle 1: %v", err)
	}
	err = s.CloseAntigravityCycle("claude-4-5-sonnet", base.Add(12*time.Hour), 0.2, 0.15)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle 1: %v", err)
	}

	_, err = s.CreateAntigravityCycle("claude-4-5-sonnet", base.Add(24*time.Hour), &resetTime2)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle 2: %v", err)
	}
	err = s.CloseAntigravityCycle("claude-4-5-sonnet", base.Add(36*time.Hour), 0.5, 0.4)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle 2: %v", err)
	}

	rows, err := s.QueryAntigravityCycleOverview(api.AntigravityQuotaGroupClaudeGPT, 10)
	if err != nil {
		t.Fatalf("QueryAntigravityCycleOverview: %v", err)
	}

	// Should have 2 separate rows (different start times)
	if len(rows) != 2 {
		t.Errorf("Expected 2 rows for different start times, got %d", len(rows))
	}
}

func TestAntigravityStore_QueryAntigravityCycleOverview_MergeEarlierStart(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 30, 0, time.UTC) // starts 30 seconds into the minute
	resetTime := base.Add(24 * time.Hour)

	// Insert snapshots for two models
	snapshot := &api.AntigravitySnapshot{
		CapturedAt: base,
		Email:      "test@test.com",
		PlanName:   "Pro",
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.8, RemainingPercent: 80, ResetTime: &resetTime},
			{ModelID: "gpt-4o", Label: "GPT 4o", RemainingFraction: 0.7, RemainingPercent: 70, ResetTime: &resetTime},
		},
	}
	_, err = s.InsertAntigravitySnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	// Create first closed cycle for claude with LATER start in same minute
	_, err = s.CreateAntigravityCycle("claude-4-5-sonnet", base, &resetTime)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle claude: %v", err)
	}
	endTime1 := base.Add(12 * time.Hour)
	err = s.CloseAntigravityCycle("claude-4-5-sonnet", endTime1, 0.2, 0.15)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle claude: %v", err)
	}

	// Create second closed cycle for gpt with EARLIER start in same minute
	// This should trigger the cycle.CycleStart.Before(existing.CycleStart) branch
	earlierBase := base.Add(-20 * time.Second) // 10 seconds into the minute vs 30 seconds
	_, err = s.CreateAntigravityCycle("gpt-4o", earlierBase, &resetTime)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle gpt: %v", err)
	}
	endTime2 := base.Add(14 * time.Hour) // Later end to trigger CycleEnd.After branch
	err = s.CloseAntigravityCycle("gpt-4o", endTime2, 0.3, 0.25)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle gpt: %v", err)
	}

	rows, err := s.QueryAntigravityCycleOverview(api.AntigravityQuotaGroupClaudeGPT, 10)
	if err != nil {
		t.Fatalf("QueryAntigravityCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 merged row, got %d", len(rows))
	}

	// Merged row should have earliest start
	if rows[0].CycleStart.After(earlierBase) {
		t.Errorf("Expected merged start <= %v, got %v", earlierBase, rows[0].CycleStart)
	}
}

func TestAntigravityStore_QueryAntigravityCycleOverview_ActiveAndClosed(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	resetTime := base.Add(24 * time.Hour)

	snapshot := &api.AntigravitySnapshot{
		CapturedAt: base,
		Email:      "test@test.com",
		PlanName:   "Pro",
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.8, RemainingPercent: 80, ResetTime: &resetTime},
		},
	}
	_, err = s.InsertAntigravitySnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	// Create and close TWO cycles (different start minutes to avoid merging)
	_, err = s.CreateAntigravityCycle("claude-4-5-sonnet", base, &resetTime)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle 1: %v", err)
	}
	err = s.CloseAntigravityCycle("claude-4-5-sonnet", base.Add(12*time.Hour), 0.2, 0.15)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle 1: %v", err)
	}

	resetTime1b := base.Add(36 * time.Hour)
	_, err = s.CreateAntigravityCycle("claude-4-5-sonnet", base.Add(13*time.Hour), &resetTime1b)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle 2: %v", err)
	}
	err = s.CloseAntigravityCycle("claude-4-5-sonnet", base.Add(23*time.Hour), 0.3, 0.2)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle 2: %v", err)
	}

	// Create an active cycle (newest)
	resetTime2 := base.Add(72 * time.Hour)
	_, err = s.CreateAntigravityCycle("claude-4-5-sonnet", base.Add(24*time.Hour), &resetTime2)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle active: %v", err)
	}

	// Insert another snapshot for the new time period
	snapshot2 := &api.AntigravitySnapshot{
		CapturedAt: base.Add(24 * time.Hour),
		Email:      "test@test.com",
		PlanName:   "Pro",
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.5, RemainingPercent: 50, ResetTime: &resetTime2},
		},
	}
	_, err = s.InsertAntigravitySnapshot(snapshot2)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot 2: %v", err)
	}

	rows, err := s.QueryAntigravityCycleOverview(api.AntigravityQuotaGroupClaudeGPT, 10)
	if err != nil {
		t.Fatalf("QueryAntigravityCycleOverview: %v", err)
	}
	// Should have 3 rows: 1 active + 2 closed, with active sorted first
	if len(rows) < 3 {
		t.Fatalf("Expected at least 3 rows (active + 2 closed), got %d", len(rows))
	}
	// Active cycle should be first (CycleEnd == nil)
	if rows[0].CycleEnd != nil {
		t.Error("Expected first row to be active cycle (nil CycleEnd)")
	}
}
