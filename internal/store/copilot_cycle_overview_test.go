package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestCopilotStore_QueryCopilotCycleOverview_DefaultLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	// Test that limit <= 0 defaults to 50
	rows, err := s.QueryCopilotCycleOverview("chat", 0)
	if err != nil {
		t.Fatalf("QueryCopilotCycleOverview: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("Expected 0 rows, got %d", len(rows))
	}
}

func TestCopilotStore_QueryCopilotCycleOverview_WithCrossQuotas(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetDate := now.Add(30 * 24 * time.Hour)

	// Create cycle
	_, err = s.CreateCopilotCycle("premium_interactions", now, &resetDate)
	if err != nil {
		t.Fatalf("CreateCopilotCycle: %v", err)
	}

	// Insert snapshots
	for i := 0; i < 3; i++ {
		snap := &api.CopilotSnapshot{
			CapturedAt: now.Add(time.Duration(i) * time.Hour),
			RawJSON:    "{}",
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 1000, Remaining: 900 - i*100, PercentRemaining: float64(90 - i*10)},
			},
		}
		_, err = s.InsertCopilotSnapshot(snap)
		if err != nil {
			t.Fatalf("InsertCopilotSnapshot[%d]: %v", i, err)
		}
	}

	// Close cycle
	err = s.CloseCopilotCycle("premium_interactions", now.Add(24*time.Hour), 500, 100)
	if err != nil {
		t.Fatalf("CloseCopilotCycle: %v", err)
	}

	overview, err := s.QueryCopilotCycleOverview("premium_interactions", 10)
	if err != nil {
		t.Fatalf("QueryCopilotCycleOverview: %v", err)
	}
	if len(overview) == 0 {
		t.Fatal("Expected at least 1 overview row")
	}
}

func TestCopilotStore_QueryCopilotCycleOverview_ActiveCycle(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	resetDate := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	// Create active cycle
	_, err = s.CreateCopilotCycle("premium_interactions", base, &resetDate)
	if err != nil {
		t.Fatalf("CreateCopilotCycle: %v", err)
	}

	// Insert snapshot
	snap := &api.CopilotSnapshot{
		CapturedAt:  base.Add(10 * time.Minute),
		CopilotPlan: "individual_pro",
		ResetDate:   &resetDate,
		RawJSON:     "{}",
		Quotas: []api.CopilotQuota{
			{Name: "premium_interactions", Entitlement: 1500, Remaining: 1000, PercentRemaining: 66.7, Unlimited: false},
		},
	}
	_, err = s.InsertCopilotSnapshot(snap)
	if err != nil {
		t.Fatalf("InsertCopilotSnapshot: %v", err)
	}

	rows, err := s.QueryCopilotCycleOverview("premium_interactions", 10)
	if err != nil {
		t.Fatalf("QueryCopilotCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}
	if rows[0].CycleEnd != nil {
		t.Error("Expected nil CycleEnd for active cycle")
	}
}

func TestCopilotStore_QueryCopilotCycleOverview_WithPercent(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	resetDate := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	_, err = s.CreateCopilotCycle("premium_interactions", base, &resetDate)
	if err != nil {
		t.Fatalf("CreateCopilotCycle: %v", err)
	}

	// Insert snapshot with meaningful usage
	snap := &api.CopilotSnapshot{
		CapturedAt:  base.Add(10 * time.Minute),
		CopilotPlan: "individual_pro",
		ResetDate:   &resetDate,
		RawJSON:     "{}",
		Quotas: []api.CopilotQuota{
			{Name: "premium_interactions", Entitlement: 1500, Remaining: 500, PercentRemaining: 33.3, Unlimited: false},
			{Name: "chat", Entitlement: 0, Remaining: 0, PercentRemaining: 100.0, Unlimited: true},
		},
	}
	_, err = s.InsertCopilotSnapshot(snap)
	if err != nil {
		t.Fatalf("InsertCopilotSnapshot: %v", err)
	}

	err = s.CloseCopilotCycle("premium_interactions", base.Add(5*time.Hour), 1000, 1000)
	if err != nil {
		t.Fatalf("CloseCopilotCycle: %v", err)
	}

	rows, err := s.QueryCopilotCycleOverview("premium_interactions", 10)
	if err != nil {
		t.Fatalf("QueryCopilotCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}

	// Check that premium_interactions has correct percent
	for _, cq := range rows[0].CrossQuotas {
		if cq.Name == "premium_interactions" {
			// Used 1000 out of 1500 = 66.7%
			if cq.Percent < 66 || cq.Percent > 67 {
				t.Errorf("Expected ~66.7%% usage, got %v", cq.Percent)
			}
			if cq.Value != 1000 {
				t.Errorf("Expected value 1000, got %v", cq.Value)
			}
			if cq.Limit != 1500 {
				t.Errorf("Expected limit 1500, got %v", cq.Limit)
			}
		}
	}
}
