package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestStore_QuerySyntheticCycleOverview_SearchGroupBy(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 6, 12, 0, 0, 0, time.UTC)

	_, err = s.CreateCycle("search", base, base.Add(1*time.Hour))
	if err != nil {
		t.Fatalf("CreateCycle failed: %v", err)
	}

	// Insert a snapshot
	snapshot := &api.Snapshot{
		CapturedAt: base.Add(10 * time.Minute),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 100, RenewsAt: base.Add(24 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 50, RenewsAt: base.Add(time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 500, RenewsAt: base.Add(24 * time.Hour)},
	}
	_, err = s.InsertSnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertSnapshot failed: %v", err)
	}

	err = s.CloseCycle("search", base.Add(30*time.Minute), 50, 40)
	if err != nil {
		t.Fatalf("CloseCycle failed: %v", err)
	}

	rows, err := s.QuerySyntheticCycleOverview("search", 10)
	if err != nil {
		t.Fatalf("QuerySyntheticCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}
	if len(rows[0].CrossQuotas) != 3 {
		t.Errorf("Expected 3 cross-quotas, got %d", len(rows[0].CrossQuotas))
	}
}

func TestStore_QuerySyntheticCycleOverview_ToolcallGroupBy(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 6, 12, 0, 0, 0, time.UTC)

	_, err = s.CreateCycle("toolcall", base, base.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("CreateCycle failed: %v", err)
	}
	err = s.CloseCycle("toolcall", base.Add(5*time.Hour), 500, 450)
	if err != nil {
		t.Fatalf("CloseCycle failed: %v", err)
	}

	rows, err := s.QuerySyntheticCycleOverview("toolcall", 10)
	if err != nil {
		t.Fatalf("QuerySyntheticCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}
}

func TestStore_QuerySyntheticCycleOverview_WithActiveCycle(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 6, 12, 0, 0, 0, time.UTC)

	// Create an active cycle (not closed)
	_, err = s.CreateCycle("subscription", base, base.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("CreateCycle failed: %v", err)
	}

	// Insert a snapshot within the active cycle
	snapshot := &api.Snapshot{
		CapturedAt: base.Add(10 * time.Minute),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 200, RenewsAt: base.Add(24 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 30, RenewsAt: base.Add(time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 1000, RenewsAt: base.Add(24 * time.Hour)},
	}
	_, err = s.InsertSnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertSnapshot failed: %v", err)
	}

	rows, err := s.QuerySyntheticCycleOverview("subscription", 10)
	if err != nil {
		t.Fatalf("QuerySyntheticCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row (active cycle), got %d", len(rows))
	}
	if rows[0].CycleEnd != nil {
		t.Error("Expected nil CycleEnd for active cycle")
	}
}

func TestStore_QuerySyntheticCycleOverview_DefaultLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	rows, err := s.QuerySyntheticCycleOverview("subscription", 0)
	if err != nil {
		t.Fatalf("QuerySyntheticCycleOverview: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("Expected 0 rows, got %d", len(rows))
	}
}

func TestStore_QuerySyntheticCycleOverview_ZeroLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 6, 12, 0, 0, 0, time.UTC)

	_, err = s.CreateCycle("subscription", base, base.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("CreateCycle failed: %v", err)
	}

	// Insert snapshot with zero limit to test pct function
	snapshot := &api.Snapshot{
		CapturedAt: base.Add(10 * time.Minute),
		Sub:        api.QuotaInfo{Limit: 0, Requests: 100, RenewsAt: base},
		Search:     api.QuotaInfo{Limit: 250, Requests: 50, RenewsAt: base},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 500, RenewsAt: base},
	}
	_, err = s.InsertSnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertSnapshot failed: %v", err)
	}

	err = s.CloseCycle("subscription", base.Add(5*time.Hour), 100, 50)
	if err != nil {
		t.Fatalf("CloseCycle failed: %v", err)
	}

	rows, err := s.QuerySyntheticCycleOverview("subscription", 10)
	if err != nil {
		t.Fatalf("QuerySyntheticCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}
	// The subscription quota should have 0% because limit is 0
	subEntry := rows[0].CrossQuotas[0]
	if subEntry.Percent != 0 {
		t.Errorf("Expected 0%% for zero limit, got %v", subEntry.Percent)
	}
}

func TestStore_QuerySyntheticCycleOverview_DefaultGroupBy(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 6, 12, 0, 0, 0, time.UTC)

	_, err = s.CreateCycle("unknown_type", base, base.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("CreateCycle failed: %v", err)
	}

	snapshot := &api.Snapshot{
		CapturedAt: base.Add(10 * time.Minute),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 200, RenewsAt: base.Add(24 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 30, RenewsAt: base.Add(time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 1000, RenewsAt: base.Add(24 * time.Hour)},
	}
	_, err = s.InsertSnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertSnapshot failed: %v", err)
	}

	err = s.CloseCycle("unknown_type", base.Add(5*time.Hour), 200, 180)
	if err != nil {
		t.Fatalf("CloseCycle failed: %v", err)
	}

	// Default peakCol is sub_requests
	rows, err := s.QuerySyntheticCycleOverview("unknown_type", 10)
	if err != nil {
		t.Fatalf("QuerySyntheticCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}
}
