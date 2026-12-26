package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestHandler_Insights_WithAnthropicProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 45.0, ResetsAt: &resetsAt},
		},
		RawJSON: `{"five_hour":{"utilization":0.45}}`,
	}
	s.InsertAnthropicSnapshot(snapshot)

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic", nil)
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

func TestHandler_Insights_AnthropicEmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response insightsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	// Should have a "Getting Started" insight for empty DB
	if len(response.Insights) == 0 {
		t.Fatal("expected at least one insight")
	}
	if response.Insights[0].Title != "Getting Started" {
		t.Errorf("expected 'Getting Started' insight, got %q", response.Insights[0].Title)
	}
}

func TestHandler_Insights_Anthropic_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 45.2, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 12.8, ResetsAt: &resetsAt},
		},
		RawJSON: `{"five_hour":{"utilization":45.2},"seven_day":{"utilization":12.8}}`,
	}
	s.InsertAnthropicSnapshot(snapshot)

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response insightsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response.Stats == nil {
		t.Error("expected stats in response")
	}
	if response.Insights == nil {
		t.Error("expected insights in response")
	}
}

func TestHandler_Insights_Anthropic_WithTrackerData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(5 * time.Hour)
	for i := 0; i < 10; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: now.Add(-time.Duration(i) * time.Hour),
			Quotas: []api.AnthropicQuota{
				{
					Name:        "five_hour",
					Utilization: float64(i * 10),
					ResetsAt:    &resetsAt,
				},
			},
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	atr := tracker.NewAnthropicTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetAnthropicTracker(atr)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=7d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if _, ok := response["stats"]; !ok {
		t.Error("expected stats key in response")
	}
}

func TestHandler_Insights_Anthropic_ComputeRate(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)
	// Need multiple recent snapshots to compute rate
	for i := 0; i < 20; i++ {
		util := float64(i) * 5.0
		if util > 95 {
			util = 95
		}
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: now.Add(-time.Duration(20-i) * 10 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{
					Name:        "five_hour",
					Utilization: util,
					ResetsAt:    &resetsAt,
				},
			},
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	atr := tracker.NewAnthropicTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetAnthropicTracker(atr)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=7d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	// Should have insights generated
	insights, ok := response["insights"].([]interface{})
	if !ok {
		t.Fatal("expected insights array")
	}
	if len(insights) == 0 {
		t.Error("expected non-empty insights for anthropic with data")
	}
}

// TestHandler_Insights_Anthropic_WithLatestSnapshot exercises the full insights path.
func TestHandler_Insights_Anthropic_WithLatestSnapshot(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 60.0, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 30.0, ResetsAt: &resetsAt},
		},
		RawJSON: `{}`,
	}
	s.InsertAnthropicSnapshot(snapshot)

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)
	// No anthropic tracker (tests the path without tracker)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic", nil)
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

// TestHandler_Insights_Anthropic_NoData returns "Getting Started" insight.
func TestHandler_Insights_Anthropic_NoData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	insights, ok := response["insights"].([]interface{})
	if !ok || len(insights) == 0 {
		t.Error("expected at least one insight when no data")
		return
	}

	firstInsight, ok := insights[0].(map[string]interface{})
	if !ok {
		t.Fatal("expected insight to be a map")
	}
	if firstInsight["title"] != "Getting Started" {
		t.Errorf("expected Getting Started insight, got %v", firstInsight["title"])
	}
}

// TestHandler_Insights_Anthropic_WithMultipleQuotas exercises the stats card path.
func TestHandler_Insights_Anthropic_WithMultipleQuotas(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(3 * time.Hour)
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 75.0, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 45.0, ResetsAt: &resetsAt},
			{Name: "seven_day_sonnet", Utilization: 20.0, ResetsAt: &resetsAt},
		},
		RawJSON: `{}`,
	}
	s.InsertAnthropicSnapshot(snapshot)

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=7d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	stats, ok := response["stats"].([]interface{})
	if !ok {
		t.Fatal("expected stats array")
	}
	// Tiles for the 5-hour window and the week only; per-model quotas have
	// their own cards.
	if len(stats) != 2 {
		t.Errorf("expected 2 stats (5-hour and weekly), got %d", len(stats))
	}
}

// TestHandler_Insights_Anthropic_WithTrackerAndCycles exercises deeper paths.
func TestHandler_Insights_Anthropic_WithTrackerAndCycles(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)

	// Insert multiple snapshots to give tracker rate data
	for i := 0; i < 5; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: time.Now().UTC().Add(-time.Duration(5-i) * 10 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(10 + i*5), ResetsAt: &resetsAt},
				{Name: "seven_day", Utilization: float64(5 + i*2), ResetsAt: &resetsAt},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Set anthropic tracker to enable rate computation
	tr := tracker.NewAnthropicTracker(s, nil)
	h.SetAnthropicTracker(tr)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["insights"]; !ok {
		t.Error("expected insights field")
	}
}

// TestHandler_Insights_Anthropic_WithData2 exercises buildAnthropicInsights fully (second variant).
func TestHandler_Insights_Anthropic_WithData2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Insert multiple snapshots to give the tracker real rate data
	resetsAt := time.Now().Add(2 * time.Hour)
	for i := 0; i < 5; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * 10 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{
					Name:        "five_hour",
					Utilization: float64(20 + i*5),
					ResetsAt:    &resetsAt,
				},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Set tracker for rate computation
	anthTr := tracker.NewAnthropicTracker(s, nil)
	h.SetAnthropicTracker(anthTr)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["insights"]; !ok {
		t.Error("expected insights field")
	}
	if _, ok := response["stats"]; !ok {
		t.Error("expected stats field")
	}
}

// TestHandler_Insights_Anthropic_WithCycleHistory exercises the quota billing path.
func TestHandler_Insights_Anthropic_WithCycleHistory(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Insert snapshots with quota data for multiple reset periods
	resetsAt := time.Now().Add(2 * time.Hour)
	for i := 0; i < 10; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * 30 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{
					Name:        "five_hour",
					Utilization: float64(10 + i*8),
					ResetsAt:    &resetsAt,
				},
				{
					Name:        "seven_day",
					Utilization: float64(5 + i*3),
					ResetsAt:    &resetsAt,
				},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["insights"]; !ok {
		t.Error("expected insights field")
	}
}

// TestHandler_Insights_Anthropic_WithCycleData exercises variance and trend insights
// for Anthropic with enough cycle data.
func TestHandler_Insights_Anthropic_WithCycleData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Insert an anthropic snapshot with quota data
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: now,
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 60.0, ResetsAt: &resetsAt},
		},
		RawJSON: `{}`,
	}
	s.InsertAnthropicSnapshot(snapshot)

	// Create enough completed cycles for variance (>=3) and trend (>=4)
	peaks := []float64{70, 45, 80, 30, 65, 50}
	for i, peak := range peaks {
		start := now.Add(time.Duration(-(i+1)*6) * time.Hour)
		end := now.Add(time.Duration(-i*6) * time.Hour)
		resetTime := start.Add(5 * time.Hour)
		s.CreateAnthropicCycle("five_hour", start, &resetTime)
		s.CloseAnthropicCycle("five_hour", end, peak, peak*0.8)
	}

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if _, ok := response["stats"]; !ok {
		t.Error("expected stats field")
	}
	insights, ok := response["insights"].([]interface{})
	if !ok {
		t.Fatal("expected insights array")
	}
	// With cycle data, should get at least a forecast insight
	if len(insights) < 1 {
		t.Error("expected at least 1 insight")
	}
}

// TestHandler_Insights_Anthropic_WithUtilizationSeriesData exercises the
// burn rate forecast paths including idle, safe, high, and exhaust scenarios.
func TestHandler_Insights_Anthropic_WithUtilizationSeriesData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Insert multiple snapshots to generate a utilization series
	for i := 0; i < 5; i++ {
		capturedAt := now.Add(time.Duration(-30+i*7) * time.Minute)
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: capturedAt,
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(20 + i*10), ResetsAt: &resetsAt},
				{Name: "seven_day", Utilization: float64(10 + i*5), ResetsAt: &resetsAt},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=7d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	insights, ok := response["insights"].([]interface{})
	if !ok {
		t.Fatal("expected insights array")
	}
	// With utilization series data, should have burn rate forecasts
	if len(insights) == 0 {
		t.Error("expected at least one insight")
	}
}

// TestHandler_Insights_Anthropic_NilStore exercises nil store in buildAnthropicInsights.
func TestHandler_Insights_Anthropic_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}
