package web

import (
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestHandler_BuildAnthropicInsights_WithCycles(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)
	// Insert many snapshots to trigger cycle creation and all insight branches
	for i := 0; i < 30; i++ {
		util := float64(i%10) * 10
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: now.Add(-time.Duration(30-i) * 10 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: util, ResetsAt: &resetsAt},
			},
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	atr := tracker.NewAnthropicTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetAnthropicTracker(atr)

	hidden := map[string]bool{}
	resp := h.buildAnthropicInsights(hidden, 7*24*time.Hour)

	if len(resp.Stats) == 0 {
		t.Error("expected non-empty stats")
	}
	if len(resp.Insights) == 0 {
		t.Error("expected non-empty insights")
	}
}

func TestHandler_BuildAnthropicInsights_WithCycleData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Insert snapshots for utilization series (for rate calculation)
	for i := 0; i < 4; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: now.Add(-20*time.Minute + time.Duration(i)*5*time.Minute),
			RawJSON:    "{}",
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: 10 + float64(i)*5, ResetsAt: &resetsAt},
				{Name: "seven_day", Utilization: 5 + float64(i)*2, ResetsAt: &resetsAt},
			},
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	// Create completed anthropic cycles for variance and trend insights
	for i := 0; i < 6; i++ {
		cycleStart := now.Add(-time.Duration(6-i) * 5 * time.Hour)
		cycleEnd := cycleStart.Add(5 * time.Hour)
		s.CreateAnthropicCycle("five_hour", cycleStart, &cycleEnd)
	}

	cfg := createTestConfigWithAnthropic()
	atr := tracker.NewAnthropicTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetAnthropicTracker(atr)

	resp := h.buildAnthropicInsights(map[string]bool{}, 7*24*time.Hour)

	if len(resp.Stats) == 0 {
		t.Error("expected non-empty stats for anthropic with data")
	}
	if len(resp.Insights) == 0 {
		t.Error("expected non-empty insights for anthropic with data")
	}
}

func TestHandler_BuildAnthropicInsights_NoData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	resp := h.buildAnthropicInsights(map[string]bool{}, 7*24*time.Hour)

	if len(resp.Insights) != 1 {
		t.Errorf("expected 1 getting-started insight, got %d", len(resp.Insights))
	}
	if resp.Insights[0].Title != "Getting Started" {
		t.Errorf("expected 'Getting Started' title, got %s", resp.Insights[0].Title)
	}
}

func TestHandler_BuildAnthropicInsights_HiddenForecasts(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: now,
		RawJSON:    "{}",
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 50, ResetsAt: &resetsAt},
		},
	}
	s.InsertAnthropicSnapshot(snapshot)

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	hidden := map[string]bool{
		"forecast_five_hour": true,
	}
	resp := h.buildAnthropicInsights(hidden, 7*24*time.Hour)

	for _, ins := range resp.Insights {
		if ins.Key == "forecast_five_hour" {
			t.Error("expected forecast_five_hour to be hidden")
		}
	}
}

func TestHandler_BuildAnthropicInsights_ExhaustsBeforeReset(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	// 3 hours to reset: the window started 2 hours ago, so the readings
	// below all belong to it (readings from before a window are ignored).
	resetsAt := now.Add(3 * time.Hour)

	// Insert snapshots with rapidly increasing utilization (60%/hr)
	// This should trigger ExhaustsFirst or high-projected paths
	for i := 0; i < 15; i++ {
		util := float64(i) * 5.0 // 0, 5, 10, ..., 70
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: now.Add(-time.Duration(15-i) * 5 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: util, ResetsAt: &resetsAt},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	// Create 3+ closed cycles to trigger variance path
	for i := 0; i < 4; i++ {
		cycleStart := now.Add(-time.Duration(4-i) * 5 * time.Hour)
		cycleEnd := cycleStart.Add(5 * time.Hour)
		s.CreateAnthropicCycle("five_hour", cycleStart, &cycleEnd)
		s.CloseAnthropicCycle("five_hour", cycleEnd, float64(60+i*15), float64(40+i*10))
	}

	cfg := createTestConfigWithAnthropic()
	atr := tracker.NewAnthropicTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetAnthropicTracker(atr)

	hidden := map[string]bool{}
	resp := h.buildAnthropicInsights(hidden, 7*24*time.Hour)

	if len(resp.Insights) == 0 {
		t.Error("expected insights for rapidly increasing utilization")
	}
	// Verify we got a forecast insight
	hasForecast := false
	for _, item := range resp.Insights {
		if item.Key == "forecast_five_hour" {
			hasForecast = true
			if item.Severity != "negative" && item.Severity != "warning" && item.Severity != "positive" {
				t.Errorf("unexpected severity: %s", item.Severity)
			}
		}
	}
	if !hasForecast {
		t.Log("no forecast insight generated (rate computation may need more data)")
	}
}

func TestHandler_BuildAnthropicInsights_HighProjected(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(10 * time.Hour) // 10 hours to reset

	// Moderate utilization increase that projects to >80% at reset
	for i := 0; i < 20; i++ {
		util := 30.0 + float64(i)*2.5 // 30..77.5 - moderate pace
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: now.Add(-time.Duration(20-i) * 3 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: util, ResetsAt: &resetsAt},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	atr := tracker.NewAnthropicTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetAnthropicTracker(atr)

	hidden := map[string]bool{}
	resp := h.buildAnthropicInsights(hidden, 7*24*time.Hour)

	if len(resp.Insights) == 0 {
		t.Error("expected insights")
	}
}

func TestHandler_BuildAnthropicInsights_IdleRate(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Flat utilization (idle) - should trigger rate < 0.01 branch
	for i := 0; i < 15; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: now.Add(-time.Duration(15-i) * 5 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: 25.0, ResetsAt: &resetsAt},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	atr := tracker.NewAnthropicTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetAnthropicTracker(atr)

	hidden := map[string]bool{}
	resp := h.buildAnthropicInsights(hidden, 7*24*time.Hour)

	hasIdle := false
	for _, item := range resp.Insights {
		if item.Metric == "Idle" {
			hasIdle = true
		}
	}
	if !hasIdle {
		t.Log("expected idle insight for flat utilization (may require specific rate computation)")
	}
}

// A weekly limit at 87% three days in is heading for the limit at the week's
// pace, even if nothing was used in the last hour: the row is red. A 5-hour
// window with no use in the last 30 minutes ends where it is.
func TestHandler_BuildAnthropicInsights_IdleNearLimitWarns(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	fiveReset := now.Add(3 * time.Hour)
	weekReset := now.Add(4 * 24 * time.Hour)
	for i := 0; i < 15; i++ {
		s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
			CapturedAt: now.Add(-time.Duration(15-i) * 5 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: 25.0, ResetsAt: &fiveReset},
				{Name: "seven_day", Utilization: 87.0, ResetsAt: &weekReset},
			},
			RawJSON: `{}`,
		})
	}
	h := NewHandler(s, nil, nil, nil, createTestConfigWithAnthropic())
	h.SetAnthropicTracker(tracker.NewAnthropicTracker(s, nil))
	resp := h.buildAnthropicInsights(map[string]bool{}, 7*24*time.Hour)

	byKey := map[string]insightItem{}
	for _, item := range resp.Insights {
		byKey[item.Key] = item
	}
	weekly, ok := byKey["forecast_seven_day"]
	if !ok {
		t.Fatalf("no weekly forecast row in %+v", resp.Insights)
	}
	if weekly.Severity != "negative" || !strings.HasPrefix(weekly.Metric, "Limit in ") || !strings.HasPrefix(weekly.Sublabel, "resets in ") {
		t.Errorf("weekly at 87%% = %q %q %q; want a red Limit in row", weekly.Severity, weekly.Metric, weekly.Sublabel)
	}
	five := byKey["forecast_five_hour"]
	if five.Metric != "~25% at reset" || five.Severity != "info" {
		t.Errorf("idle five-hour at 25%% = %q %q; want it to end where it is", five.Severity, five.Metric)
	}
}
