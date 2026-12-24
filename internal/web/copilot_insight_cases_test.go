package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestHandler_Insights_Copilot_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	// Should have "Getting Started" insight
	insights, ok := response["insights"].([]interface{})
	if !ok || len(insights) == 0 {
		t.Error("expected non-empty insights with Getting Started")
	}
}

func TestHandler_Insights_Copilot_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetDate := time.Now().UTC().Add(24 * time.Hour)
	snapshot := &api.CopilotSnapshot{
		CapturedAt:  time.Now().UTC(),
		CopilotPlan: "copilot_for_business",
		ResetDate:   &resetDate,
		Quotas: []api.CopilotQuota{
			{Name: "premium_interactions", Entitlement: 1000, Remaining: 250, PercentRemaining: 25},
		},
	}
	s.InsertCopilotSnapshot(snapshot)

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	stats, ok := response["stats"].([]interface{})
	if !ok {
		t.Fatal("expected stats array in response")
	}
	if len(stats) == 0 {
		t.Error("expected non-empty stats")
	}
}

func TestCopilotInsightSeverity(t *testing.T) {
	t.Parallel()
	tests := []struct {
		pct      float64
		expected string
	}{
		{0, "info"},
		{49, "info"},
		{69, "info"},
		{70, "warning"},
		{89, "warning"},
		{90, "critical"},
		{100, "critical"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("pct_%.0f", tt.pct), func(t *testing.T) {
			result := copilotInsightSeverity(tt.pct)
			if result != tt.expected {
				t.Errorf("copilotInsightSeverity(%.0f) = %q, want %q", tt.pct, result, tt.expected)
			}
		})
	}
}

func TestHandler_BuildCopilotInsights_WithQuotaData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetDate := time.Now().UTC().Add(24 * time.Hour)
	// Insert snapshot with unlimited quota
	snapshot := &api.CopilotSnapshot{
		CapturedAt:  time.Now().UTC(),
		CopilotPlan: "copilot_for_business",
		ResetDate:   &resetDate,
		Quotas: []api.CopilotQuota{
			{Name: "premium_interactions", Entitlement: 1000, Remaining: 100, PercentRemaining: 10, Unlimited: false},
			{Name: "basic_completions", Entitlement: 0, Remaining: 0, PercentRemaining: 0, Unlimited: true},
		},
	}
	s.InsertCopilotSnapshot(snapshot)

	cfg := createTestConfigWithCopilot()
	ctr := tracker.NewCopilotTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetCopilotTracker(ctr)

	hidden := map[string]bool{}
	resp := h.buildCopilotInsights(hidden, 7*24*time.Hour)

	if len(resp.Stats) == 0 {
		t.Error("expected non-empty stats")
	}
}

func TestHandler_BuildCopilotInsights_WithTracker(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetDate := now.Add(24 * time.Hour)
	snapshot := &api.CopilotSnapshot{
		CapturedAt:  now,
		CopilotPlan: "individual",
		ResetDate:   &resetDate,
		RawJSON:     "{}",
		Quotas: []api.CopilotQuota{
			{Name: "chat", Entitlement: 100, Remaining: 60, PercentRemaining: 60},
			{Name: "completions", Unlimited: true},
		},
	}
	s.InsertCopilotSnapshot(snapshot)

	cfg := createTestConfigWithCopilot()
	cpt := tracker.NewCopilotTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetCopilotTracker(cpt)

	resp := h.buildCopilotInsights(map[string]bool{}, 7*24*time.Hour)

	if len(resp.Stats) == 0 {
		t.Error("expected non-empty stats for copilot with data")
	}
}

// TestHandler_Insights_Copilot_EmptyDB returns empty insights.
func TestHandler_Insights_Copilot_EmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["stats"]; !ok {
		t.Error("expected stats field")
	}
}

// TestHandler_Insights_Copilot_WithData2 exercises buildCopilotInsights (second variant).
func TestHandler_Insights_Copilot_WithData2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetDate := time.Now().Add(30 * 24 * time.Hour)
	for i := 0; i < 3; i++ {
		snap := &api.CopilotSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 300, Remaining: 300 - i*10, PercentRemaining: float64(100 - i*3)},
			},
			ResetDate: &resetDate,
		}
		s.InsertCopilotSnapshot(snap)
	}

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Copilot_WithData exercises buildCopilotInsights.
func TestHandler_Insights_Copilot_WithDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetDate := now.Add(24 * time.Hour)

	for i := 0; i < 5; i++ {
		s.InsertCopilotSnapshot(&api.CopilotSnapshot{
			CapturedAt: now.Add(-time.Duration(5-i) * time.Hour),
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 300, Remaining: 300 - i*50, PercentRemaining: float64(100 - i*17)},
			},
			ResetDate:   &resetDate,
			CopilotPlan: "business",
		})
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=copilot&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}
