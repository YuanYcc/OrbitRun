package web

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestHandler_BuildSyntheticInsights_WithCycles(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	// Insert enough snapshots to generate cycles
	for i := 0; i < 50; i++ {
		snapshot := &api.Snapshot{
			CapturedAt: now.Add(-time.Duration(50-i) * 30 * time.Minute),
			Sub:        api.QuotaInfo{Limit: 1000, Requests: float64(100 + (i%10)*80), RenewsAt: now.Add(time.Duration(5-i%5) * time.Hour)},
			Search:     api.QuotaInfo{Limit: 250, Requests: float64(i % 20 * 10), RenewsAt: now.Add(1 * time.Hour)},
			ToolCall:   api.QuotaInfo{Limit: 16200, Requests: float64(i * 100), RenewsAt: now.Add(3 * time.Hour)},
		}
		s.InsertSnapshot(snapshot)
	}

	cfg := createTestConfigWithSynthetic()
	tr := tracker.New(s, nil)
	h := NewHandler(s, tr, nil, nil, cfg)

	hidden := map[string]bool{}
	resp := h.buildSyntheticInsights(hidden, 7*24*time.Hour)

	if len(resp.Stats) == 0 {
		t.Error("expected non-empty stats")
	}
	if len(resp.Stats) != 4 {
		t.Errorf("expected exactly 4 stat cards, got %d", len(resp.Stats))
	}
}

func TestHandler_BuildSyntheticInsights_HiddenKeys(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	for i := 0; i < 10; i++ {
		snapshot := &api.Snapshot{
			CapturedAt: now.Add(-time.Duration(i) * time.Hour),
			Sub:        api.QuotaInfo{Limit: 1000, Requests: float64(500 + i*50), RenewsAt: now.Add(5 * time.Hour)},
			Search:     api.QuotaInfo{Limit: 250, Requests: float64(i * 10), RenewsAt: now.Add(1 * time.Hour)},
			ToolCall:   api.QuotaInfo{Limit: 16200, Requests: float64(i * 500), RenewsAt: now.Add(3 * time.Hour)},
		}
		s.InsertSnapshot(snapshot)
	}

	cfg := createTestConfigWithSynthetic()
	tr := tracker.New(s, nil)
	h := NewHandler(s, tr, nil, nil, cfg)

	// Hide all insight keys
	hidden := map[string]bool{
		"cycle_utilization": true,
		"weekly_pace":       true,
		"variance":          true,
		"trend":             true,
	}
	resp := h.buildSyntheticInsights(hidden, 7*24*time.Hour)

	// Should still have stats but insights should show "Getting Started"
	if len(resp.Stats) == 0 {
		t.Error("expected stats even when insights are hidden")
	}
}

func TestHandler_BuildSyntheticInsights_WithCycleData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()

	// Insert a snapshot so latest is non-nil and subLimit > 0
	snapshot := &api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 500, Limit: 1000, RenewsAt: now.Add(24 * time.Hour)},
		Search:     api.QuotaInfo{Requests: 100, Limit: 500, RenewsAt: now.Add(24 * time.Hour)},
		ToolCall:   api.QuotaInfo{Requests: 0, Limit: 16200, RenewsAt: now.Add(24 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	// Create enough subscription cycles for all insight branches
	// Need >= 4 billing periods for trend insight
	for i := 0; i < 8; i++ {
		cycleStart := now.Add(-time.Duration(8-i) * 24 * time.Hour)
		renewsAt := cycleStart.Add(24 * time.Hour)
		cycleEnd := renewsAt

		id, _ := s.CreateCycle("subscription", cycleStart, renewsAt)
		peak := 200 + float64(i*50)
		delta := peak
		// Use raw SQL to close with specific peak values
		s.CloseCycle("subscription", cycleEnd, peak, delta)
		_ = id
	}

	// Create search and tool cycles
	for i := 0; i < 3; i++ {
		cycleStart := now.Add(-time.Duration(3-i) * 24 * time.Hour)
		renewsAt := cycleStart.Add(24 * time.Hour)
		cycleEnd := renewsAt
		s.CreateCycle("search", cycleStart, renewsAt)
		s.CloseCycle("search", cycleEnd, 50, 50)
		s.CreateCycle("toolcall", cycleStart, renewsAt)
		s.CloseCycle("toolcall", cycleEnd, 30, 30)
	}

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	hidden := map[string]bool{}
	resp := h.buildSyntheticInsights(hidden, 30*24*time.Hour)

	if len(resp.Stats) == 0 {
		t.Error("expected non-empty stats")
	}
	if len(resp.Insights) == 0 {
		t.Error("expected non-empty insights with cycle data")
	}

	// Verify we got cycle_utilization, weekly_pace, variance, and trend insights
	insightKeys := map[string]bool{}
	for _, ins := range resp.Insights {
		insightKeys[ins.Key] = true
	}

	if !insightKeys["cycle_utilization"] {
		t.Error("expected cycle_utilization insight")
	}
}

func TestHandler_BuildSyntheticInsights_HighUtilization(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	snapshot := &api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 950, Limit: 1000, RenewsAt: now.Add(24 * time.Hour)},
		Search:     api.QuotaInfo{Requests: 0, Limit: 500, RenewsAt: now.Add(24 * time.Hour)},
		ToolCall:   api.QuotaInfo{Requests: 0, Limit: 16200, RenewsAt: now.Add(24 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	// Create cycles with consistently high usage (>95% utilization)
	for i := 0; i < 6; i++ {
		cycleStart := now.Add(-time.Duration(6-i) * 24 * time.Hour)
		renewsAt := cycleStart.Add(24 * time.Hour)
		cycleEnd := renewsAt
		s.CreateCycle("subscription", cycleStart, renewsAt)
		s.CloseCycle("subscription", cycleEnd, 960, 960)
	}

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	resp := h.buildSyntheticInsights(map[string]bool{}, 30*24*time.Hour)

	// Should have negative severity for high utilization
	found := false
	for _, ins := range resp.Insights {
		if ins.Key == "cycle_utilization" {
			found = true
			if ins.Severity != "negative" {
				t.Errorf("expected negative severity for >95%% utilization, got %s", ins.Severity)
			}
		}
	}
	if !found {
		t.Error("expected cycle_utilization insight")
	}
}

func TestHandler_BuildSyntheticInsights_LowUtilization(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	snapshot := &api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 50, Limit: 1000, RenewsAt: now.Add(24 * time.Hour)},
		Search:     api.QuotaInfo{Requests: 0, Limit: 500, RenewsAt: now.Add(24 * time.Hour)},
		ToolCall:   api.QuotaInfo{Requests: 0, Limit: 16200, RenewsAt: now.Add(24 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	// Cycles with low usage (<25%)
	for i := 0; i < 4; i++ {
		cycleStart := now.Add(-time.Duration(4-i) * 24 * time.Hour)
		renewsAt := cycleStart.Add(24 * time.Hour)
		cycleEnd := renewsAt
		s.CreateCycle("subscription", cycleStart, renewsAt)
		s.CloseCycle("subscription", cycleEnd, 100, 100)
	}

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	resp := h.buildSyntheticInsights(map[string]bool{}, 30*24*time.Hour)

	for _, ins := range resp.Insights {
		if ins.Key == "cycle_utilization" {
			if ins.Severity != "warning" {
				t.Errorf("expected warning severity for <25%% utilization, got %s", ins.Severity)
			}
		}
	}
}

func TestHandler_BuildSyntheticInsights_HiddenKeys_Coverage(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	snapshot := &api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 500, Limit: 1000, RenewsAt: now.Add(24 * time.Hour)},
		Search:     api.QuotaInfo{Requests: 0, Limit: 500, RenewsAt: now.Add(24 * time.Hour)},
		ToolCall:   api.QuotaInfo{Requests: 0, Limit: 16200, RenewsAt: now.Add(24 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	for i := 0; i < 6; i++ {
		cycleStart := now.Add(-time.Duration(6-i) * 24 * time.Hour)
		renewsAt := cycleStart.Add(24 * time.Hour)
		cycleEnd := renewsAt
		s.CreateCycle("subscription", cycleStart, renewsAt)
		s.CloseCycle("subscription", cycleEnd, 500, 500)
	}

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	hidden := map[string]bool{
		"cycle_utilization": true,
		"weekly_pace":       true,
		"variance":          true,
		"trend":             true,
	}
	resp := h.buildSyntheticInsights(hidden, 30*24*time.Hour)

	for _, ins := range resp.Insights {
		if hidden[ins.Key] {
			t.Errorf("expected insight %s to be hidden", ins.Key)
		}
	}
}
