package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestZaiStore_QueryZaiCycleOverview_DefaultGroupBy(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	// Using default groupBy (not "tokens" or "time")
	rows, err := s.QueryZaiCycleOverview("other", 10)
	if err != nil {
		t.Fatalf("QueryZaiCycleOverview: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("Expected 0 rows, got %d", len(rows))
	}
}

func TestZaiStore_QueryZaiCycleOverview_ZeroLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	rows, err := s.QueryZaiCycleOverview("tokens", 0)
	if err != nil {
		t.Fatalf("QueryZaiCycleOverview: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("Expected 0 rows, got %d", len(rows))
	}
}

func TestZaiStore_QueryZaiCycleOverview_ActiveCycle(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	nextReset := base.Add(24 * time.Hour)

	_, err = s.CreateZaiCycle("tokens", base, &nextReset)
	if err != nil {
		t.Fatalf("CreateZaiCycle: %v", err)
	}

	// Insert snapshot
	snapshot := &api.ZaiSnapshot{
		CapturedAt:         base.Add(10 * time.Minute),
		TimeLimit:          100,
		TimeUnit:           1,
		TimeNumber:         100,
		TimeUsage:          100,
		TimeCurrentValue:   20,
		TimeRemaining:      80,
		TimePercentage:     20,
		TokensLimit:        1000000,
		TokensUnit:         1,
		TokensNumber:       1000000,
		TokensUsage:        1000000,
		TokensCurrentValue: 200000,
		TokensRemaining:    800000,
		TokensPercentage:   20,
	}
	_, err = s.InsertZaiSnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertZaiSnapshot: %v", err)
	}

	rows, err := s.QueryZaiCycleOverview("tokens", 10)
	if err != nil {
		t.Fatalf("QueryZaiCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row with active cycle, got %d", len(rows))
	}
	if rows[0].CycleEnd != nil {
		t.Error("Expected nil CycleEnd for active cycle")
	}
	if len(rows[0].CrossQuotas) != 2 {
		t.Errorf("Expected 2 cross-quotas, got %d", len(rows[0].CrossQuotas))
	}
}

func TestZaiStore_QueryZaiCycleOverview_ZeroUsage(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	nextReset := base.Add(24 * time.Hour)

	_, err = s.CreateZaiCycle("tokens", base, &nextReset)
	if err != nil {
		t.Fatalf("CreateZaiCycle: %v", err)
	}

	// Insert snapshot with zero usage
	snapshot := &api.ZaiSnapshot{
		CapturedAt:         base.Add(10 * time.Minute),
		TimeLimit:          100,
		TimeUnit:           1,
		TimeNumber:         100,
		TimeUsage:          0, // Zero usage
		TimeCurrentValue:   0,
		TimeRemaining:      100,
		TimePercentage:     0,
		TokensLimit:        1000000,
		TokensUnit:         1,
		TokensNumber:       1000000,
		TokensUsage:        0, // Zero usage
		TokensCurrentValue: 0,
		TokensRemaining:    1000000,
		TokensPercentage:   0,
	}
	_, err = s.InsertZaiSnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertZaiSnapshot: %v", err)
	}

	err = s.CloseZaiCycle("tokens", base.Add(5*time.Hour), 0, 0)
	if err != nil {
		t.Fatalf("CloseZaiCycle: %v", err)
	}

	rows, err := s.QueryZaiCycleOverview("tokens", 10)
	if err != nil {
		t.Fatalf("QueryZaiCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}

	// Verify pct returns 0 for zero limits
	for _, cq := range rows[0].CrossQuotas {
		if cq.Percent != 0 && cq.Limit == 0 {
			t.Errorf("Expected 0%% for zero limit on %s, got %v", cq.Name, cq.Percent)
		}
	}
}
