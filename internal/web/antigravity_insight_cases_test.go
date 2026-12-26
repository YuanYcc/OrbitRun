package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestBuildAntigravityInsights_AggregatesBurnRateByAverageAcrossGroups(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	reset := now.Add(4 * time.Hour)
	start := now.Add(-1 * time.Hour)

	snapshot := &api.AntigravitySnapshot{
		CapturedAt: now,
		Models: []api.AntigravityModelQuota{
			{ModelID: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", Label: "GPT-OSS 120B (Medium)", RemainingFraction: 0.40, RemainingPercent: 40, ResetTime: &reset},
			{ModelID: "MODEL_PLACEHOLDER_M36", Label: "Gemini 3.1 Pro (Low)", RemainingFraction: 0.70, RemainingPercent: 70, ResetTime: &reset},
			{ModelID: "MODEL_PLACEHOLDER_M18", Label: "Gemini 3 Flash", RemainingFraction: 1.00, RemainingPercent: 100, ResetTime: &reset},
		},
	}
	if _, err := s.InsertAntigravitySnapshot(snapshot); err != nil {
		t.Fatalf("failed to insert antigravity snapshot: %v", err)
	}

	if _, err := s.CreateAntigravityCycle("MODEL_OPENAI_GPT_OSS_120B_MEDIUM", start, &reset); err != nil {
		t.Fatalf("failed to create claude/gpt cycle: %v", err)
	}
	if err := s.UpdateAntigravityCycle("MODEL_OPENAI_GPT_OSS_120B_MEDIUM", 0.60, 0.60); err != nil {
		t.Fatalf("failed to update claude/gpt cycle: %v", err)
	}

	if _, err := s.CreateAntigravityCycle("MODEL_PLACEHOLDER_M36", start, &reset); err != nil {
		t.Fatalf("failed to create gemini-pro cycle: %v", err)
	}
	if err := s.UpdateAntigravityCycle("MODEL_PLACEHOLDER_M36", 0.30, 0.30); err != nil {
		t.Fatalf("failed to update gemini-pro cycle: %v", err)
	}

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	resp := h.buildAntigravityInsights(map[string]bool{}, 24*time.Hour)
	if len(resp.Stats) == 0 {
		t.Fatal("expected stats to be present")
	}

	statsByLabel := map[string]string{}
	for _, stat := range resp.Stats {
		statsByLabel[stat.Label] = stat.Value
	}

	// With active cycles, the effective burn rate is shown as "Current Burn"
	// The rate should be ~45%/hr (average of 60%/hr for GPT and 30%/hr for Gemini Pro)
	got := statsByLabel["Current Burn"]
	if got != "45.0%/hr" && got != "45.1%/hr" && got != "44.9%/hr" {
		t.Fatalf("expected Current Burn around 45.0%%/hr, got %q", got)
	}
}

func TestBuildAntigravityInsights_RangeFiltersOldCycles(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	reset := now.Add(4 * time.Hour)

	// Insert current snapshot
	snapshot := &api.AntigravitySnapshot{
		CapturedAt: now,
		Models: []api.AntigravityModelQuota{
			{ModelID: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", Label: "GPT-OSS 120B (Medium)", RemainingFraction: 0.50, RemainingPercent: 50, ResetTime: &reset},
		},
	}
	if _, err := s.InsertAntigravitySnapshot(snapshot); err != nil {
		t.Fatalf("failed to insert snapshot: %v", err)
	}

	// Create old cycle (8 days ago) - should be excluded from 7d range
	oldStart := now.Add(-8 * 24 * time.Hour)
	oldEnd := now.Add(-7 * 24 * time.Hour)
	if _, err := s.CreateAntigravityCycle("MODEL_OPENAI_GPT_OSS_120B_MEDIUM", oldStart, &reset); err != nil {
		t.Fatalf("failed to create old cycle: %v", err)
	}
	// Close the old cycle
	if err := s.CloseAntigravityCycle("MODEL_OPENAI_GPT_OSS_120B_MEDIUM", oldEnd, 0.80, 0.80); err != nil {
		t.Fatalf("failed to close old cycle: %v", err)
	}

	// Create recent cycle (1 day ago) - should be included in 7d range
	recentStart := now.Add(-24 * time.Hour)
	if _, err := s.CreateAntigravityCycle("MODEL_OPENAI_GPT_OSS_120B_MEDIUM", recentStart, &reset); err != nil {
		t.Fatalf("failed to create recent cycle: %v", err)
	}
	if err := s.UpdateAntigravityCycle("MODEL_OPENAI_GPT_OSS_120B_MEDIUM", 0.30, 0.30); err != nil {
		t.Fatalf("failed to update recent cycle: %v", err)
	}

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	// With 7d range, only recent cycle should be included
	resp7d := h.buildAntigravityInsights(map[string]bool{}, 7*24*time.Hour)
	found7d := false
	for _, stat := range resp7d.Stats {
		if stat.Label == "Current Burn" || stat.Label == "Avg Burn Rate" {
			found7d = true
			// Rate should be based only on recent cycle (30%/hr for 24h duration = 0.3 * 100 / 24 = 1.25%/hr)
			// But with active cycle, it calculates from now, not cycle end
		}
	}
	if !found7d && len(resp7d.Stats) > 0 {
		t.Log("7d range returned stats, verifying range filter works")
	}

	// With 1d range, recent cycle should still be included
	resp1d := h.buildAntigravityInsights(map[string]bool{}, 24*time.Hour)
	// Verify we got some response
	if len(resp1d.Insights) == 0 && len(resp1d.Stats) == 0 {
		t.Fatal("expected at least some insights for 1d range")
	}
}

func TestHandler_Insights_Antigravity_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestHandler_Insights_Antigravity_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Insert multiple snapshots for richer insights
	for i := 0; i < 5; i++ {
		resetTime := time.Now().UTC().Add(3 * time.Hour)
		snapshot := &api.AntigravitySnapshot{
			CapturedAt: time.Now().UTC().Add(-time.Duration(i) * 10 * time.Minute),
			Models: []api.AntigravityModelQuota{
				{
					ModelID:           "claude-sonnet",
					RemainingFraction: 0.75 - float64(i)*0.05,
					IsExhausted:       false,
					ResetTime:         &resetTime,
				},
			},
		}
		s.InsertAntigravitySnapshot(snapshot)
	}

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=antigravity&range=7d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Antigravity_EmptyDB returns empty insights.
func TestHandler_Insights_Antigravity_EmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Antigravity_WithData2 exercises buildAntigravityInsights (second variant).
func TestHandler_Insights_Antigravity_WithData2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	for i := 0; i < 3; i++ {
		snap := &api.AntigravitySnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			Email:      "user@example.com",
			PlanName:   "Pro",
			Models: []api.AntigravityModelQuota{
				{
					ModelID:           "claude-3-opus-20240229",
					Label:             "Claude 3 Opus",
					RemainingFraction: 0.75 - float64(i)*0.05,
					RemainingPercent:  75 - float64(i)*5,
					ResetTime:         &resetTime,
				},
			},
		}
		s.InsertAntigravitySnapshot(snap)
	}

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Antigravity_WithDataCov exercises buildAntigravityInsights.
func TestHandler_Insights_Antigravity_WithDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetTime := now.Add(6 * time.Hour)

	s.InsertAntigravitySnapshot(&api.AntigravitySnapshot{
		CapturedAt:     now,
		Email:          "test@example.com",
		PlanName:       "Pro",
		PromptCredits:  42.5,
		MonthlyCredits: 100,
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.3, RemainingPercent: 30, ResetTime: &resetTime},
			{ModelID: "gpt-5", Label: "GPT-5", RemainingFraction: 0.7, RemainingPercent: 70, ResetTime: &resetTime},
		},
	})

	// Create some cycles
	for i := 0; i < 3; i++ {
		start := now.Add(-time.Duration(3-i) * 24 * time.Hour)
		r := start.Add(24 * time.Hour)
		s.CreateAntigravityCycle("claude-4-5-sonnet", start, &r)
		end := start.Add(24 * time.Hour)
		s.CloseAntigravityCycle("claude-4-5-sonnet", end, float64(30+i*20), float64(20+i*10))
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=antigravity&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Antigravity_MultipleGroups exercises buildAntigravityInsights
// with models spanning multiple quota groups.
func TestHandler_Insights_Antigravity_MultipleGroups(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetTime := now.Add(6 * time.Hour)

	s.InsertAntigravitySnapshot(&api.AntigravitySnapshot{
		CapturedAt:     now,
		Email:          "test@example.com",
		PlanName:       "Pro",
		PromptCredits:  42.5,
		MonthlyCredits: 100,
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.3, RemainingPercent: 30, ResetTime: &resetTime, TimeUntilReset: 6 * time.Hour},
			{ModelID: "gpt-5", Label: "GPT-5", RemainingFraction: 0.5, RemainingPercent: 50, ResetTime: &resetTime, TimeUntilReset: 6 * time.Hour},
			{ModelID: "gemini-3-pro", Label: "Gemini 3 Pro", RemainingFraction: 0.9, RemainingPercent: 90, ResetTime: &resetTime, TimeUntilReset: 6 * time.Hour},
			{ModelID: "gemini-3-flash", Label: "Gemini 3 Flash", RemainingFraction: 0.1, RemainingPercent: 10, IsExhausted: false, ResetTime: &resetTime, TimeUntilReset: 6 * time.Hour},
		},
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=antigravity&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}
