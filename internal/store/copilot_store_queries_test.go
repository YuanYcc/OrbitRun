package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestCopilotStore_CreateCloseCopilotCycle(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetDate := now.Add(24 * time.Hour)
	id, err := s.CreateCopilotCycle("premium_interactions", now, &resetDate)
	if err != nil {
		t.Fatalf("CreateCopilotCycle: %v", err)
	}
	if id <= 0 {
		t.Fatalf("Expected positive ID, got %d", id)
	}

	// Verify active cycle exists
	cycle, err := s.QueryActiveCopilotCycle("premium_interactions")
	if err != nil {
		t.Fatalf("QueryActiveCopilotCycle: %v", err)
	}
	if cycle == nil {
		t.Fatal("Expected active cycle, got nil")
	}

	// Update cycle
	err = s.UpdateCopilotCycle("premium_interactions", 500, 100)
	if err != nil {
		t.Fatalf("UpdateCopilotCycle: %v", err)
	}

	// Close cycle
	endTime := now.Add(12 * time.Hour)
	err = s.CloseCopilotCycle("premium_interactions", endTime, 500, 100)
	if err != nil {
		t.Fatalf("CloseCopilotCycle: %v", err)
	}

	// Verify no active cycle
	cycle, err = s.QueryActiveCopilotCycle("premium_interactions")
	if err != nil {
		t.Fatalf("QueryActiveCopilotCycle after close: %v", err)
	}
	if cycle != nil {
		t.Fatalf("Expected nil active cycle after close, got %+v", cycle)
	}
}

func TestCopilotStore_CreateCopilotCycle_NilResetDate(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	id, err := s.CreateCopilotCycle("chat", now, nil)
	if err != nil {
		t.Fatalf("CreateCopilotCycle with nil resetDate: %v", err)
	}
	if id <= 0 {
		t.Fatalf("Expected positive ID, got %d", id)
	}
}

func TestCopilotStore_InsertWithQuotas_QueryRange_WithLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetDate := now.Add(30 * 24 * time.Hour)

	for i := 0; i < 5; i++ {
		snapshot := &api.CopilotSnapshot{
			CapturedAt:  now.Add(time.Duration(i) * time.Hour),
			CopilotPlan: "business",
			ResetDate:   &resetDate,
			RawJSON:     "{}",
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 1000, Remaining: 900 - i*100, PercentRemaining: float64(90 - i*10), Unlimited: false, OverageCount: 0},
				{Name: "chat", Entitlement: 0, Remaining: 0, PercentRemaining: 0, Unlimited: true, OverageCount: 0},
			},
		}
		_, err := s.InsertCopilotSnapshot(snapshot)
		if err != nil {
			t.Fatalf("InsertCopilotSnapshot[%d]: %v", i, err)
		}
	}

	start := now.Add(-1 * time.Hour)
	end := now.Add(10 * time.Hour)

	// Query with limit
	results, err := s.QueryCopilotRange(start, end, 2)
	if err != nil {
		t.Fatalf("QueryCopilotRange with limit: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Expected 2 snapshots with limit, got %d", len(results))
	}
	if results[0].CopilotPlan != "business" {
		t.Fatalf("Expected copilotPlan business, got %s", results[0].CopilotPlan)
	}
	if results[0].ResetDate == nil {
		t.Fatal("Expected ResetDate, got nil")
	}

	// Verify quotas loaded including unlimited flag
	if len(results[0].Quotas) != 2 {
		t.Fatalf("Expected 2 quotas, got %d", len(results[0].Quotas))
	}
	foundUnlimited := false
	for _, q := range results[0].Quotas {
		if q.Name == "chat" && q.Unlimited {
			foundUnlimited = true
		}
	}
	if !foundUnlimited {
		t.Fatal("Expected chat quota to be unlimited")
	}
}

func TestCopilotStore_QueryAllCopilotQuotaNames(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)

	snap := &api.CopilotSnapshot{
		CapturedAt: now,
		RawJSON:    "{}",
		Quotas: []api.CopilotQuota{
			{Name: "premium_interactions", Entitlement: 1000, Remaining: 800},
			{Name: "chat", Entitlement: 0, Remaining: 0, Unlimited: true},
		},
	}
	_, err = s.InsertCopilotSnapshot(snap)
	if err != nil {
		t.Fatalf("InsertCopilotSnapshot: %v", err)
	}

	names, err := s.QueryAllCopilotQuotaNames()
	if err != nil {
		t.Fatalf("QueryAllCopilotQuotaNames: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("Expected 2 quota names, got %d", len(names))
	}
}

func TestCopilotStore_QueryCopilotCycleHistory(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetDate := now.Add(30 * 24 * time.Hour)

	_, err = s.CreateCopilotCycle("premium_interactions", now, &resetDate)
	if err != nil {
		t.Fatalf("CreateCopilotCycle: %v", err)
	}
	err = s.CloseCopilotCycle("premium_interactions", now.Add(24*time.Hour), 500, 100)
	if err != nil {
		t.Fatalf("CloseCopilotCycle: %v", err)
	}

	history, err := s.QueryCopilotCycleHistory("premium_interactions")
	if err != nil {
		t.Fatalf("QueryCopilotCycleHistory: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("Expected 1 cycle in history, got %d", len(history))
	}
}

func TestCopilotStore_QueryCopilotUsageSeries(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)

	for i := 0; i < 3; i++ {
		snap := &api.CopilotSnapshot{
			CapturedAt: now.Add(time.Duration(i) * time.Hour),
			RawJSON:    "{}",
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 1000, Remaining: 900 - i*100, PercentRemaining: float64(90 - i*10)},
			},
		}
		_, err := s.InsertCopilotSnapshot(snap)
		if err != nil {
			t.Fatalf("InsertCopilotSnapshot[%d]: %v", i, err)
		}
	}

	series, err := s.QueryCopilotUsageSeries("premium_interactions", now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("QueryCopilotUsageSeries: %v", err)
	}
	if len(series) != 3 {
		t.Fatalf("Expected 3 points, got %d", len(series))
	}
}

func TestCopilotStore_QueryCopilotCyclesSince(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)

	for i := 0; i < 3; i++ {
		start := now.Add(time.Duration(i) * 24 * time.Hour)
		_, err := s.CreateCopilotCycle("premium_interactions", start, nil)
		if err != nil {
			t.Fatalf("CreateCopilotCycle[%d]: %v", i, err)
		}
		end := start.Add(24 * time.Hour)
		err = s.CloseCopilotCycle("premium_interactions", end, 500+i*100, 50+i*10)
		if err != nil {
			t.Fatalf("CloseCopilotCycle[%d]: %v", i, err)
		}
	}

	cycles, err := s.QueryCopilotCyclesSince("premium_interactions", now.Add(-1*time.Hour))
	if err != nil {
		t.Fatalf("QueryCopilotCyclesSince: %v", err)
	}
	if len(cycles) != 3 {
		t.Fatalf("Expected 3 cycles, got %d", len(cycles))
	}
}

func TestCopilotStore_QueryCopilotCycleHistory_WithLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)

	for i := 0; i < 5; i++ {
		start := now.Add(time.Duration(i) * 24 * time.Hour)
		_, err := s.CreateCopilotCycle("premium_interactions", start, nil)
		if err != nil {
			t.Fatalf("CreateCopilotCycle[%d]: %v", i, err)
		}
		err = s.CloseCopilotCycle("premium_interactions", start.Add(24*time.Hour), 500+i*100, 50+i*10)
		if err != nil {
			t.Fatalf("CloseCopilotCycle[%d]: %v", i, err)
		}
	}

	history, err := s.QueryCopilotCycleHistory("premium_interactions", 2)
	if err != nil {
		t.Fatalf("QueryCopilotCycleHistory with limit: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("Expected 2 cycles with limit, got %d", len(history))
	}
}

func TestCopilotStore_QueryLatestCopilot_FullData(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetDate := now.Add(30 * 24 * time.Hour)

	snap := &api.CopilotSnapshot{
		CapturedAt:  now,
		CopilotPlan: "enterprise",
		ResetDate:   &resetDate,
		RawJSON:     "{}",
		Quotas: []api.CopilotQuota{
			{Name: "premium_interactions", Entitlement: 1000, Remaining: 800, PercentRemaining: 80.0, Unlimited: false, OverageCount: 2},
			{Name: "chat", Entitlement: 0, Remaining: 0, PercentRemaining: 0, Unlimited: true, OverageCount: 0},
		},
	}

	_, err = s.InsertCopilotSnapshot(snap)
	if err != nil {
		t.Fatalf("InsertCopilotSnapshot: %v", err)
	}

	latest, err := s.QueryLatestCopilot()
	if err != nil {
		t.Fatalf("QueryLatestCopilot: %v", err)
	}
	if latest == nil {
		t.Fatal("Expected snapshot, got nil")
	}
	if latest.CopilotPlan != "enterprise" {
		t.Fatalf("Expected enterprise, got %s", latest.CopilotPlan)
	}
	if latest.ResetDate == nil {
		t.Fatal("Expected ResetDate, got nil")
	}
	if len(latest.Quotas) != 2 {
		t.Fatalf("Expected 2 quotas, got %d", len(latest.Quotas))
	}

	foundUnlimited := false
	for _, q := range latest.Quotas {
		if q.Name == "chat" && q.Unlimited {
			foundUnlimited = true
		}
	}
	if !foundUnlimited {
		t.Fatal("Expected chat quota to be unlimited")
	}
}
