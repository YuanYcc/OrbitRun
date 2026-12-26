package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestHandler_Insights_CodexEmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response insightsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if len(response.Insights) == 0 {
		t.Fatal("expected at least one insight")
	}
	if response.Insights[0].Title != "Getting Started" {
		t.Errorf("expected Getting Started insight, got %q", response.Insights[0].Title)
	}
}

func TestHandler_Insights_CodexRichData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC().Add(-2 * time.Hour)
	fiveHourReset := now.Add(3 * time.Hour)
	weeklyReset := now.Add(5 * 24 * time.Hour)
	credits := 87.5
	tkr := tracker.NewCodexTracker(s, nil)

	for i, util := range []float64{22.0, 31.0, 44.0} {
		snap := &api.CodexSnapshot{
			CapturedAt:     now.Add(time.Duration(i) * 30 * time.Minute),
			PlanType:       "plus",
			CreditsBalance: &credits,
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: util, ResetsAt: &fiveHourReset},
				{Name: "seven_day", Utilization: 60.0 + float64(i), ResetsAt: &weeklyReset},
				{Name: "code_review", Utilization: 15.0 + float64(i*7), ResetsAt: &weeklyReset},
			},
			RawJSON: `{"ok":true}`,
		}
		if _, err := s.InsertCodexSnapshot(snap); err != nil {
			t.Fatalf("failed to insert codex snapshot: %v", err)
		}
		if err := tkr.Process(snap); err != nil {
			t.Fatalf("failed to process codex snapshot: %v", err)
		}
	}

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetCodexTracker(tkr)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=codex&range=1d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response insightsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if len(response.Stats) == 0 {
		t.Fatal("expected codex stats")
	}
	if len(response.Insights) == 0 {
		t.Fatal("expected codex insights")
	}

	hasPlan := false
	hasFiveHourBehaviorStat := false
	for _, st := range response.Stats {
		if st.Label == "Plan" {
			hasPlan = true
		}
		if st.Label == "Average 5-Hour Limit Usage/Cycle" || st.Label == "5-Hour Limit Delta (Current)" {
			hasFiveHourBehaviorStat = true
		}
	}
	if !hasPlan {
		t.Error("expected Plan stat in codex insights response")
	}
	if !hasFiveHourBehaviorStat {
		t.Error("expected 5-Hour Limit behavior stat in codex insights response")
	}
	for _, in := range response.Insights {
		if in.Title == "Tracking Quality" {
			t.Error("did not expect Tracking Quality insight in codex insights response")
		}
		if in.Title == "Next Reset" {
			t.Error("did not expect Next Reset insight in codex insights response")
		}
		if in.Title == "Credits Balance" {
			t.Error("did not expect Credits Balance insight in codex insights response")
		}
	}
	for _, st := range response.Stats {
		if st.Label == "Credits" {
			t.Error("did not expect Credits stat in codex insights response")
		}
		if st.Label == "Next Reset" {
			t.Error("did not expect Next Reset stat in codex insights response")
		}
		if st.Label == "Last Sample" {
			t.Error("did not expect Last Sample stat in codex insights response")
		}
	}

	shortForecastFound := false
	weeklyForecastFound := false
	weeklyPaceFound := false
	reviewPaceFound := false
	for _, in := range response.Insights {
		if in.Title == "Short Window Burn Rate" {
			t.Error("did not expect Short Window Burn Rate in codex insights response")
		}
		if in.Title == "Weekly All-Model Burn Rate" {
			weeklyForecastFound = strings.Contains(in.Sublabel, "by reset")
		}
		if in.Title == "5-Hour Limit Burn Rate" {
			shortForecastFound = strings.Contains(in.Sublabel, "by reset")
		}
		if in.Title == "Weekly Pace" {
			weeklyPaceFound = true
		}
		if in.Title == "Review Request Pace" {
			reviewPaceFound = true
		}
		if in.Title == "Window Pressure" {
			t.Error("did not expect Window Pressure insight in codex insights response")
		}
	}
	if !shortForecastFound {
		t.Error("expected 5-Hour Limit Burn Rate to show reset estimate sublabel")
	}
	if !weeklyForecastFound {
		t.Error("expected Weekly All-Model Burn Rate to show reset estimate sublabel")
	}
	if !weeklyPaceFound {
		t.Error("expected Weekly Pace insight in codex insights response")
	}
	if !reviewPaceFound {
		t.Error("expected Review Request Pace insight in codex insights response")
	}
}

func TestCodexQuotaInsightLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		expected string
	}{
		{"five_hour", "Short Window"},
		{"seven_day", "Weekly Window"},
		{"unknown", api.CodexDisplayName("unknown")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := codexQuotaInsightLabel(tt.name)
			if result != tt.expected {
				t.Errorf("codexQuotaInsightLabel(%q) = %q, want %q", tt.name, result, tt.expected)
			}
		})
	}
}

func TestHandler_BuildCodexInsights_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)
	for i := 0; i < 10; i++ {
		snapshot := &api.CodexSnapshot{
			CapturedAt: now.Add(-time.Duration(10-i) * 10 * time.Minute),
			PlanType:   "pro_plan",
			RawJSON:    "{}",
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: float64(i * 10), ResetsAt: &resetsAt},
			},
		}
		s.InsertCodexSnapshot(snapshot)
	}

	cfg := createTestConfigWithCodex()
	cxtr := tracker.NewCodexTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetCodexTracker(cxtr)

	hidden := map[string]bool{}
	resp := h.buildCodexInsights(store.DefaultCodexAccountID, hidden, 7*24*time.Hour)

	if len(resp.Stats) == 0 {
		t.Error("expected non-empty stats for codex with data")
	}
}

// TestHandler_Insights_Codex_EmptyDB returns empty insights.
func TestHandler_Insights_Codex_EmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Codex_WithData exercises buildCodexInsights.
func TestHandler_Insights_Codex_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)
	for i := 0; i < 3; i++ {
		snap := &api.CodexSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			PlanType:   "pro",
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: float64(20 + i*15), ResetsAt: &resetsAt},
				{Name: "seven_day", Utilization: float64(5 + i*5)},
				{Name: "code_review", Utilization: float64(10 + i*3)},
			},
		}
		s.InsertCodexSnapshot(snap)
	}

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Codex_WithDataCov exercises buildCodexInsights with snapshot + cycles.
func TestHandler_Insights_Codex_WithDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: now,
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 60.0, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 25.0},
			{Name: "code_review", Utilization: 10.0},
		},
		PlanType: "pro",
	})

	// Create some cycles
	for i := 0; i < 4; i++ {
		start := now.Add(-time.Duration(4-i) * 6 * time.Hour)
		r := start.Add(5 * time.Hour)
		s.CreateCodexCycle(store.DefaultCodexAccountID, "five_hour", start, &r)
		end := start.Add(5 * time.Hour)
		s.CloseCodexCycle(store.DefaultCodexAccountID, "five_hour", end, float64(30+i*10), float64(20+i*5))
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=codex&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Codex_WithWeeklyPace exercises buildCodexWeeklyPaceInsight.
func TestHandler_Insights_Codex_WithWeeklyPace(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)
	sevenDayReset := now.Add(7 * 24 * time.Hour)

	// Snapshot with both five_hour and seven_day quotas
	s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: now,
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 45.0, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 30.0, ResetsAt: &sevenDayReset},
			{Name: "code_review", Utilization: 15.0},
		},
		PlanType: "pro",
	})

	// Create 6 seven_day cycles with various peaks
	for i := 0; i < 6; i++ {
		start := now.Add(-time.Duration(6-i) * 7 * 24 * time.Hour)
		r := start.Add(7 * 24 * time.Hour)
		s.CreateCodexCycle(store.DefaultCodexAccountID, "seven_day", start, &r)
		end := start.Add(7 * 24 * time.Hour)
		s.CloseCodexCycle(store.DefaultCodexAccountID, "seven_day", end, float64(20+i*8), float64(15+i*5))
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=codex&range=90d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_Insights_Codex_5DayPace(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	s.SetSetting("provider_settings", `{"codex":{"pace_mode":"5-day"}}`)

	now := time.Now().UTC()
	sevenDayReset := now.Add(3 * 24 * time.Hour) // resets in 3 days

	s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: now,
		Quotas: []api.CodexQuota{
			{Name: "seven_day", Utilization: 60.0, ResetsAt: &sevenDayReset},
		},
		PlanType: "pro",
	})

	// Create historical cycles so insights endpoint works
	for i := 0; i < 3; i++ {
		start := now.Add(-time.Duration(3-i) * 7 * 24 * time.Hour)
		r := start.Add(7 * 24 * time.Hour)
		s.CreateCodexCycle(store.DefaultCodexAccountID, "seven_day", start, &r)
		end := start.Add(7 * 24 * time.Hour)
		s.CloseCodexCycle(store.DefaultCodexAccountID, "seven_day", end, float64(20+i*10), float64(10+i*5))
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=codex&range=90d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp struct {
		Insights []struct {
			Key  string `json:"key"`
			Desc string `json:"description"`
		} `json:"insights"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	found := false
	for _, in := range resp.Insights {
		if in.Key == "weekly_pace" {
			found = true
			if !strings.Contains(in.Desc, "expected by now") {
				t.Errorf("expected pace description, got: %s", in.Desc)
			}
			if !strings.Contains(in.Desc, "[5-day]") {
				t.Errorf("expected [5-day] mode label in description, got: %s", in.Desc)
			}
		}
	}
	if !found {
		t.Error("expected weekly_pace insight in 5-day mode")
	}
}

func TestHandler_Insights_Codex_6DayPace(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	s.SetSetting("provider_settings", `{"codex":{"pace_mode":"6-day"}}`)

	now := time.Now().UTC()
	sevenDayReset := now.Add(2 * 24 * time.Hour)

	s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: now,
		Quotas: []api.CodexQuota{
			{Name: "seven_day", Utilization: 50.0, ResetsAt: &sevenDayReset},
		},
		PlanType: "pro",
	})

	for i := 0; i < 3; i++ {
		start := now.Add(-time.Duration(3-i) * 7 * 24 * time.Hour)
		r := start.Add(7 * 24 * time.Hour)
		s.CreateCodexCycle(store.DefaultCodexAccountID, "seven_day", start, &r)
		end := start.Add(7 * 24 * time.Hour)
		s.CloseCodexCycle(store.DefaultCodexAccountID, "seven_day", end, float64(20+i*10), float64(10+i*5))
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=codex&range=90d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp struct {
		Insights []struct {
			Key  string `json:"key"`
			Desc string `json:"description"`
		} `json:"insights"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	found := false
	for _, in := range resp.Insights {
		if in.Key == "weekly_pace" {
			found = true
			if !strings.Contains(in.Desc, "expected by now") {
				t.Errorf("expected pace description, got: %s", in.Desc)
			}
			if !strings.Contains(in.Desc, "[6-day]") {
				t.Errorf("expected [6-day] mode label in description, got: %s", in.Desc)
			}
		}
	}
	if !found {
		t.Error("expected weekly_pace insight in 6-day mode")
	}
}
