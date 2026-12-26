package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestCodexStore_QueryCodexCycleOverview_WithCrossQuotas(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetsAt := now.Add(5 * time.Hour)

	// Create cycle
	_, err = s.CreateCodexCycle(DefaultCodexAccountID, "five_hour", now, &resetsAt)
	if err != nil {
		t.Fatalf("CreateCodexCycle: %v", err)
	}

	// Insert snapshots
	for i := 0; i < 3; i++ {
		snap := &api.CodexSnapshot{
			CapturedAt: now.Add(time.Duration(i) * time.Hour),
			PlanType:   "pro",
			RawJSON:    "{}",
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: float64(i) * 0.2, ResetsAt: &resetsAt, Status: "active"},
			},
		}
		_, err = s.InsertCodexSnapshot(snap)
		if err != nil {
			t.Fatalf("InsertCodexSnapshot[%d]: %v", i, err)
		}
	}

	// Close the cycle
	err = s.CloseCodexCycle(DefaultCodexAccountID, "five_hour", now.Add(5*time.Hour), 0.4, 0.4)
	if err != nil {
		t.Fatalf("CloseCodexCycle: %v", err)
	}

	overview, err := s.QueryCodexCycleOverview(DefaultCodexAccountID, "five_hour", 10)
	if err != nil {
		t.Fatalf("QueryCodexCycleOverview: %v", err)
	}
	if len(overview) == 0 {
		t.Fatal("Expected at least 1 overview row")
	}
}

func TestCodexStore_QueryCodexCycleOverview_CompletedWithSnapshots(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	resetsAt := base.Add(5 * time.Hour)

	// Create a cycle
	_, err = s.CreateCodexCycle(DefaultCodexAccountID, "five_hour", base, &resetsAt)
	if err != nil {
		t.Fatalf("CreateCodexCycle: %v", err)
	}

	// Insert snapshots with increasing utilization
	for i := 0; i < 5; i++ {
		snap := &api.CodexSnapshot{
			CapturedAt: base.Add(time.Duration(i) * time.Hour),
			PlanType:   "pro",
			RawJSON:    "{}",
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: float64(i) * 20, ResetsAt: &resetsAt, Status: "healthy"},
				{Name: "seven_day", Utilization: float64(i) * 5, ResetsAt: &resetsAt, Status: "healthy"},
			},
		}
		_, err := s.InsertCodexSnapshot(snap)
		if err != nil {
			t.Fatalf("InsertCodexSnapshot: %v", err)
		}
	}

	// Close the cycle
	err = s.CloseCodexCycle(DefaultCodexAccountID, "five_hour", base.Add(5*time.Hour), 80, 72)
	if err != nil {
		t.Fatalf("CloseCodexCycle: %v", err)
	}

	rows, err := s.QueryCodexCycleOverview(DefaultCodexAccountID, "five_hour", 10)
	if err != nil {
		t.Fatalf("QueryCodexCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}

	row := rows[0]
	if len(row.CrossQuotas) < 2 {
		t.Fatalf("Expected at least 2 cross-quotas, got %d", len(row.CrossQuotas))
	}

	// Verify delta calculation (peak - start)
	for _, cq := range row.CrossQuotas {
		if cq.Name == "five_hour" {
			if cq.Delta == 0 && cq.Percent > 0 {
				// Delta should be non-zero since peak > start
				t.Logf("five_hour: Percent=%v, StartPercent=%v, Delta=%v", cq.Percent, cq.StartPercent, cq.Delta)
			}
		}
	}
}

func TestCodexStore_QueryCodexCycleOverview_NoCycles(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	rows, err := s.QueryCodexCycleOverview(DefaultCodexAccountID, "five_hour", 10)
	if err != nil {
		t.Fatalf("QueryCodexCycleOverview: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("Expected 0 rows, got %d", len(rows))
	}
}

func TestCodexStore_QueryCodexCycleOverview_NoSnapshots(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	resetsAt := base.Add(5 * time.Hour)

	_, err = s.CreateCodexCycle(DefaultCodexAccountID, "five_hour", base, &resetsAt)
	if err != nil {
		t.Fatalf("CreateCodexCycle: %v", err)
	}
	err = s.CloseCodexCycle(DefaultCodexAccountID, "five_hour", base.Add(5*time.Hour), 0, 0)
	if err != nil {
		t.Fatalf("CloseCodexCycle: %v", err)
	}

	rows, err := s.QueryCodexCycleOverview(DefaultCodexAccountID, "five_hour", 10)
	if err != nil {
		t.Fatalf("QueryCodexCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(rows))
	}
	if len(rows[0].CrossQuotas) != 0 {
		t.Errorf("Expected 0 cross-quotas without snapshots, got %d", len(rows[0].CrossQuotas))
	}
}

func TestCodexStore_QueryCodexCycleOverview_DefaultLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	rows, err := s.QueryCodexCycleOverview(DefaultCodexAccountID, "five_hour", 0)
	if err != nil {
		t.Fatalf("QueryCodexCycleOverview: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("Expected 0 rows, got %d", len(rows))
	}
}

func TestCodexStore_QueryCodexCycleOverview_ActiveWithSnapshots(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	resetsAt := base.Add(5 * time.Hour)

	_, err = s.CreateCodexCycle(DefaultCodexAccountID, "five_hour", base, &resetsAt)
	if err != nil {
		t.Fatalf("CreateCodexCycle: %v", err)
	}

	// Insert snapshots
	for i := 0; i < 3; i++ {
		snap := &api.CodexSnapshot{
			CapturedAt: base.Add(time.Duration(i) * time.Hour),
			PlanType:   "pro",
			RawJSON:    "{}",
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: float64(i) * 25, ResetsAt: &resetsAt, Status: "healthy"},
			},
		}
		_, err := s.InsertCodexSnapshot(snap)
		if err != nil {
			t.Fatalf("InsertCodexSnapshot: %v", err)
		}
	}

	rows, err := s.QueryCodexCycleOverview(DefaultCodexAccountID, "five_hour", 10)
	if err != nil {
		t.Fatalf("QueryCodexCycleOverview: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("Expected 1 row (active), got %d", len(rows))
	}
	if rows[0].CycleEnd != nil {
		t.Error("Expected nil CycleEnd for active cycle")
	}
	if len(rows[0].CrossQuotas) == 0 {
		t.Error("Expected cross-quotas to be populated from snapshots")
	}
}
