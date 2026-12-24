package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_parseInsightsRange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input string
		want  time.Duration
	}{
		{"1d", 24 * time.Hour},
		{"7d", 7 * 24 * time.Hour},
		{"30d", 30 * 24 * time.Hour},
		{"", 7 * 24 * time.Hour},        // default
		{"invalid", 7 * 24 * time.Hour}, // default
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parseInsightsRange(tt.input)
			if got != tt.want {
				t.Errorf("parseInsightsRange(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestGetHiddenInsightKeys_NilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	hidden := h.getHiddenInsightKeys()
	if len(hidden) != 0 {
		t.Errorf("expected empty map, got %v", hidden)
	}
}

func TestGetHiddenInsightKeys_WithCorrelations(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Set hidden_insights with a key that has correlations
	s.SetSetting("hidden_insights", `["trend"]`)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	hidden := h.getHiddenInsightKeys()
	// "trend" should expand to include "trend_24h" (from insightCorrelations)
	if !hidden["trend"] {
		t.Error("expected trend to be hidden")
	}
	if !hidden["trend_24h"] {
		t.Error("expected trend_24h to be hidden (correlated with trend)")
	}
}

func TestGetHiddenInsightKeys_EmptySetting(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	hidden := h.getHiddenInsightKeys()
	if len(hidden) != 0 {
		t.Errorf("expected empty hidden map, got %v", hidden)
	}
}

func TestGetHiddenInsightKeys_InvalidJSON(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	s.SetSetting("hidden_insights", "not valid json")

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	hidden := h.getHiddenInsightKeys()
	if len(hidden) != 0 {
		t.Errorf("expected empty map for invalid JSON, got %v", hidden)
	}
}

func TestBuildInsight_AllSeverities(t *testing.T) {
	t.Parallel()
	tests := []struct {
		current, limit float64
		expectStatus   string
	}{
		{95, 100, "critical"},
		{80, 100, "danger"},
		{50, 100, "warning"},
		{10, 100, "healthy"},
	}

	for _, tt := range tests {
		q := api.QuotaInfo{
			Requests: tt.current,
			Limit:    tt.limit,
			RenewsAt: time.Now().Add(24 * time.Hour),
		}
		result := buildQuotaResponse("test", "test desc", q, nil, "subscription")
		if result["status"] != tt.expectStatus {
			t.Errorf("buildQuotaResponse(usage=%.0f, limit=%.0f) status = %v, want %s", tt.current, tt.limit, result["status"], tt.expectStatus)
		}
	}
}

// TestParseInsightsRange exercises all supported range values.
func TestParseInsightsRange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input    string
		expected time.Duration
	}{
		{"1d", 24 * time.Hour},
		{"7d", 7 * 24 * time.Hour},
		{"30d", 30 * 24 * time.Hour},
		{"", 7 * 24 * time.Hour},        // default
		{"invalid", 7 * 24 * time.Hour}, // falls back to default
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parseInsightsRange(tt.input)
			if got != tt.expected {
				t.Errorf("parseInsightsRange(%q) = %v, want %v", tt.input, got, tt.expected)
			}
		})
	}
}

// TestBuildInsight_WithNoData exercises the no-data path.
func TestBuildInsight_WithNoData(t *testing.T) {
	t.Parallel()
	info := api.QuotaInfo{Limit: 0, Requests: 0}
	result := buildInsight("subscription", info, 0.0, nil)
	if result != "No data available." {
		t.Errorf("expected 'No data available.', got %q", result)
	}
}

// TestBuildInsight_WithZeroPercent exercises the zero usage path.
func TestBuildInsight_WithZeroPercent(t *testing.T) {
	t.Parallel()
	info := api.QuotaInfo{Limit: 1350, Requests: 0}
	result := buildInsight("subscription", info, 0.0, nil)
	if !strings.Contains(result, "No subscription requests") {
		t.Errorf("expected no-requests message, got %q", result)
	}
}

// TestBuildInsight_WithUsageAndNoSummary exercises usage with no summary.
func TestBuildInsight_WithUsageAndNoSummary(t *testing.T) {
	t.Parallel()
	info := api.QuotaInfo{Limit: 1350, Requests: 500}
	result := buildInsight("subscription", info, 37.0, nil)
	if !strings.Contains(result, "37.0%") {
		t.Errorf("expected percent in result, got %q", result)
	}
}

// TestHandler_Insights_NilStore exercises nil store in Insights.
func TestHandler_Insights_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_UnknownProvider exercises unknown provider in Insights.
func TestHandler_Insights_UnknownProviderCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=unknown", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestWarnIdleNearLimit(t *testing.T) {
	for _, tc := range []struct {
		util         float64
		sublabel     string
		wantSeverity string
		wantMetric   string
		wantSublabel string
	}{
		{50, "resets in 2h", "positive", "Idle", "resets in 2h"},
		{80, "resets in 2h", "warning", "80% used", "idle - resets in 2h"},
		{97, "", "negative", "97% used", "idle"},
	} {
		item := insightItem{Severity: "positive", Metric: "Idle", Sublabel: tc.sublabel}
		warnIdleNearLimit(&item, tc.util)
		if item.Severity != tc.wantSeverity || item.Metric != tc.wantMetric || item.Sublabel != tc.wantSublabel {
			t.Errorf("%.0f%%: got %q %q %q, want %q %q %q", tc.util, item.Severity, item.Metric, item.Sublabel,
				tc.wantSeverity, tc.wantMetric, tc.wantSublabel)
		}
	}
}
