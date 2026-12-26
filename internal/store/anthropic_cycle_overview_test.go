package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestStore_QueryAnthropicCycleOverview_WithActiveCycle(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 6, 12, 0, 0, 0, time.UTC)
	resetsAt := base.Add(5 * time.Hour)

	// Create an active cycle (not closed)
	_, err = s.CreateAnthropicCycle("five_hour", base, &resetsAt)
	if err != nil {
		t.Fatalf("CreateAnthropicCycle failed: %v", err)
	}

	// Insert a snapshot within the cycle
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: base.Add(10 * time.Minute),
		RawJSON:    "{}",
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 50, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 10},
		},
	}
	_, err = s.InsertAnthropicSnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAnthropicSnapshot failed: %v", err)
	}

	rows, err := s.QueryAnthropicCycleOverview("five_hour", 10)
	if err != nil {
		t.Fatalf("QueryAnthropicCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row (active cycle), got %d", len(rows))
	}
	if rows[0].CycleEnd != nil {
		t.Error("Expected nil CycleEnd for active cycle")
	}
	if len(rows[0].CrossQuotas) < 1 {
		t.Error("Expected cross-quotas to be populated")
	}
}

func TestStore_QueryAnthropicCycleOverview_DefaultLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	rows, err := s.QueryAnthropicCycleOverview("five_hour", 0)
	if err != nil {
		t.Fatalf("QueryAnthropicCycleOverview: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("Expected 0 rows, got %d", len(rows))
	}
}

func TestAnthropicStore_QueryAnthropicCycleOverview_WithCrossQuotas(t *testing.T) {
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

	// Insert snapshots
	for i := 0; i < 3; i++ {
		snap := &api.AnthropicSnapshot{
			CapturedAt: now.Add(time.Duration(i) * time.Hour),
			RawJSON:    "{}",
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(i) * 0.2, ResetsAt: &resetsAt},
			},
		}
		_, err = s.InsertAnthropicSnapshot(snap)
		if err != nil {
			t.Fatalf("InsertAnthropicSnapshot[%d]: %v", i, err)
		}
	}

	// Close cycle
	err = s.CloseAnthropicCycle("five_hour", now.Add(5*time.Hour), 0.4, 0.4)
	if err != nil {
		t.Fatalf("CloseAnthropicCycle: %v", err)
	}

	overview, err := s.QueryAnthropicCycleOverview("five_hour", 10)
	if err != nil {
		t.Fatalf("QueryAnthropicCycleOverview: %v", err)
	}
	if len(overview) == 0 {
		t.Fatal("Expected at least 1 overview row")
	}
}

func TestStore_QueryAnthropicCycleOverview_CrossQuotaDelta(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 6, 12, 0, 0, 0, time.UTC)
	cycleEnd := base.Add(5 * time.Hour)

	_, err = s.CreateAnthropicCycle("five_hour", base, &cycleEnd)
	if err != nil {
		t.Fatalf("CreateAnthropicCycle failed: %v", err)
	}

	// Insert start snapshot (low utilization)
	startSnap := &api.AnthropicSnapshot{
		CapturedAt: base,
		RawJSON:    "{}",
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 10},
			{Name: "seven_day", Utilization: 5},
		},
	}
	_, err = s.InsertAnthropicSnapshot(startSnap)
	if err != nil {
		t.Fatalf("InsertAnthropicSnapshot failed: %v", err)
	}

	// Insert peak snapshot (high utilization)
	peakSnap := &api.AnthropicSnapshot{
		CapturedAt: base.Add(3 * time.Hour),
		RawJSON:    "{}",
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 80},
			{Name: "seven_day", Utilization: 20},
		},
	}
	_, err = s.InsertAnthropicSnapshot(peakSnap)
	if err != nil {
		t.Fatalf("InsertAnthropicSnapshot failed: %v", err)
	}

	err = s.CloseAnthropicCycle("five_hour", cycleEnd, 80, 70)
	if err != nil {
		t.Fatalf("CloseAnthropicCycle failed: %v", err)
	}

	rows, err := s.QueryAnthropicCycleOverview("five_hour", 10)
	if err != nil {
		t.Fatalf("QueryAnthropicCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}

	// Check that delta = peak - start
	for _, cq := range rows[0].CrossQuotas {
		if cq.Name == "five_hour" {
			if cq.Delta != 70 { // 80 - 10
				t.Errorf("five_hour Delta = %v, want 70", cq.Delta)
			}
			if cq.StartPercent != 10 {
				t.Errorf("five_hour StartPercent = %v, want 10", cq.StartPercent)
			}
		}
		if cq.Name == "seven_day" {
			if cq.Delta != 15 { // 20 - 5
				t.Errorf("seven_day Delta = %v, want 15", cq.Delta)
			}
		}
	}
}
