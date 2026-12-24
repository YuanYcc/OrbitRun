package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_Insights_WithZaiProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	zaiSnapshot := &api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC(),
		TokensLimit:         200000000,
		TokensUsage:         200112618,
		TokensRemaining:     0,
		TokensPercentage:    100,
		TimeLimit:           1000,
		TimeUsage:           19,
		TimeRemaining:       981,
		TimePercentage:      1,
		TokensNextResetTime: &resetTime,
	}
	s.InsertZaiSnapshot(zaiSnapshot)

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=zai", nil)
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
	if _, ok := response["insights"]; !ok {
		t.Error("expected insights field")
	}
}

func TestHandler_Insights_Zai_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	for i := 0; i < 10; i++ {
		snapshot := &api.ZaiSnapshot{
			CapturedAt:       now.Add(-time.Duration(i) * time.Hour),
			TokensUsage:      float64(i * 100),
			TokensLimit:      1000,
			TokensPercentage: i * 10,
			TimeUsage:        float64(i * 50),
			TimeLimit:        500,
			TimePercentage:   i * 10,
		}
		s.InsertZaiSnapshot(snapshot)
	}

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestHandler_BuildZaiInsights_WithRichData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetTime := now.Add(12 * time.Hour)
	// Insert enough snapshots over 7 days with tool call details
	for i := 0; i < 20; i++ {
		snapshot := &api.ZaiSnapshot{
			CapturedAt:          now.Add(-time.Duration(20-i) * time.Hour),
			TokensUsage:         200000000,
			TokensLimit:         200000000,
			TokensCurrentValue:  float64(i * 10000000),
			TokensRemaining:     float64(200000000 - i*10000000),
			TokensPercentage:    i * 5,
			TokensNextResetTime: &resetTime,
			TimeUsage:           1000,
			TimeCurrentValue:    float64(i * 50),
			TimeRemaining:       float64(1000 - i*50),
			TimePercentage:      i * 5,
			TimeUsageDetails:    `[{"modelCode":"search-prime","usage":50},{"modelCode":"code-prime","usage":30}]`,
		}
		s.InsertZaiSnapshot(snapshot)
	}

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	hidden := map[string]bool{}
	resp := h.buildZaiInsights(hidden)

	if len(resp.Stats) != 4 {
		t.Errorf("expected 4 stat cards, got %d", len(resp.Stats))
	}
	if len(resp.Insights) == 0 {
		t.Error("expected non-empty insights with rich data")
	}

	// Verify specific insight types exist
	foundTokenRate := false
	foundTopTool := false
	foundPlanCapacity := false
	for _, insight := range resp.Insights {
		switch insight.Key {
		case "token_rate":
			foundTokenRate = true
		case "top_tool":
			foundTopTool = true
		case "plan_capacity":
			foundPlanCapacity = true
		}
	}
	if !foundTokenRate {
		t.Error("expected token_rate insight with enough data")
	}
	if !foundTopTool {
		t.Error("expected top_tool insight with tool call details")
	}
	if !foundPlanCapacity {
		t.Error("expected plan_capacity insight")
	}
}

func TestHandler_BuildZaiInsights_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	hidden := map[string]bool{}
	resp := h.buildZaiInsights(hidden)

	// Should show "Getting Started"
	if len(resp.Insights) == 0 {
		t.Fatal("expected Getting Started insight")
	}
	if resp.Insights[0].Title != "Getting Started" {
		t.Errorf("expected Getting Started, got %q", resp.Insights[0].Title)
	}
}

// TestHandler_Insights_Zai_WithTrendData exercises buildZaiInsights 24h trend
// with enough snapshots for acceleration detection.
func TestHandler_Insights_Zai_WithTrendData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetTime := now.Add(24 * time.Hour)

	// Create 6 snapshots over 12 hours with increasing token consumption
	// First half: slow rate, second half: fast rate => accelerating
	for i := 0; i < 6; i++ {
		capturedAt := now.Add(-time.Duration(12-i*2) * time.Hour)
		tokenUsed := float64(1000 * (i + 1))
		if i >= 3 {
			// Second half has much faster consumption
			tokenUsed = float64(1000*(i+1) + 5000*(i-2))
		}
		s.InsertZaiSnapshot(&api.ZaiSnapshot{
			CapturedAt:          capturedAt,
			TokensUsage:         100000,
			TokensCurrentValue:  tokenUsed,
			TokensRemaining:     100000 - tokenUsed,
			TokensPercentage:    int(tokenUsed / 1000),
			TimeUsage:           3600,
			TimeCurrentValue:    float64(100 * (i + 1)),
			TimeRemaining:       float64(3600 - 100*(i+1)),
			TimePercentage:      (i + 1) * 3,
			TokensNextResetTime: &resetTime,
		})
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithZai())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=zai&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	insights, _ := resp["insights"].([]interface{})
	if len(insights) == 0 {
		t.Error("expected at least one insight")
	}
}

// TestHandler_Insights_Zai_NilStoreCov exercises nil store path.
func TestHandler_Insights_Zai_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithZai())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Zai_NoData exercises getting-started path.
func TestHandler_Insights_Zai_NoDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithZai())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}
