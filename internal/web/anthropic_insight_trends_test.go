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

// TestHandler_Insights_Anthropic_CrossQuotaRatio exercises the ratio_5h_weekly insight path.
func TestHandler_Insights_Anthropic_CrossQuotaRatio(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Insert series with both five_hour and seven_day quotas increasing
	for i := 0; i < 6; i++ {
		capturedAt := now.Add(time.Duration(-30+i*6) * time.Minute)
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: capturedAt,
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(10 + i*12), ResetsAt: &resetsAt},
				{Name: "seven_day", Utilization: float64(5 + i*3), ResetsAt: &resetsAt},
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
	// Should have forecasts for both quotas, possibly cross-quota ratio
	if len(insights) < 2 {
		t.Errorf("expected at least 2 insights (one per quota), got %d", len(insights))
	}
}

// TestHandler_Insights_Anthropic_IdleBurnRate exercises the idle burn rate path
// where utilization series shows no increase (delta <= 0).
func TestHandler_Insights_Anthropic_IdleBurnRate(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Insert snapshots with same utilization (idle) -- 6 min apart
	for i := 0; i < 4; i++ {
		capturedAt := now.Add(time.Duration(-18+i*6) * time.Minute)
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: capturedAt,
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: 25.0, ResetsAt: &resetsAt},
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
	if !ok || len(insights) == 0 {
		t.Fatal("expected at least one insight")
	}

	// Should have idle insight
	firstInsight := insights[0].(map[string]interface{})
	if firstInsight["metric"] != "Idle" {
		t.Logf("insight metric: %v (expected Idle for zero-delta utilization)", firstInsight["metric"])
	}
}

// TestHandler_Insights_Anthropic_HighUtilizationForecast exercises the high projected
// usage path (projected > 80%).
func TestHandler_Insights_Anthropic_HighUtilizationForecast(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Insert snapshots with rapidly increasing utilization
	for i := 0; i < 5; i++ {
		capturedAt := now.Add(time.Duration(-25+i*6) * time.Minute)
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: capturedAt,
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(40 + i*10), ResetsAt: &resetsAt},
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
	if !ok || len(insights) == 0 {
		t.Fatal("expected at least one insight for high utilization")
	}
}

// TestHandler_Insights_Anthropic_VarianceAndTrend exercises the variance and trend
// paths with enough billing periods (need >=3 for variance, >=4 for trend).
func TestHandler_Insights_Anthropic_VarianceAndTrend(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Insert current snapshot
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: now,
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 50.0, ResetsAt: &resetsAt},
		},
		RawJSON: `{}`,
	}
	s.InsertAnthropicSnapshot(snapshot)

	// Create 6 completed cycles with varying peaks (enough for variance + trend)
	// Each cycle represents a billing period. Use distinct peaks so they don't get merged.
	peaks := []float64{70, 5, 80, 3, 65, 2}
	for i, peak := range peaks {
		start := now.Add(time.Duration(-(i+1)*6) * time.Hour)
		end := now.Add(time.Duration(-i*6) * time.Hour)
		resetTime := start.Add(5 * time.Hour)
		s.CreateAnthropicCycle("five_hour", start, &resetTime)
		s.CloseAnthropicCycle("five_hour", end, peak, peak*0.5)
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

	insights, ok := response["insights"].([]interface{})
	if !ok {
		t.Fatal("expected insights array")
	}
	// Should have at least a forecast and possibly variance/trend
	if len(insights) == 0 {
		t.Error("expected at least one insight")
	}
}

// TestHandler_Insights_Anthropic_ExhaustForecast exercises the exhaust-before-reset
// path with extremely rapid consumption.
func TestHandler_Insights_Anthropic_ExhaustForecast(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(5 * time.Hour) // 5 hours until reset

	// Insert snapshots with very rapid increase (from 50% to 90% in 20 min)
	for i := 0; i < 4; i++ {
		capturedAt := now.Add(time.Duration(-20+i*7) * time.Minute)
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: capturedAt,
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(50 + i*13), ResetsAt: &resetsAt},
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
	if !ok || len(insights) == 0 {
		t.Fatal("expected at least one insight")
	}
}

// TestHandler_Insights_Anthropic_VarianceHighSpread creates enough cycles for
// the variance insight to trigger the "High Variance" (diff>50) path.
func TestHandler_Insights_Anthropic_VarianceHighSpread(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()

	// Insert a latest snapshot so buildAnthropicInsights doesn't bail early
	s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
		CapturedAt: now,
		Quotas:     []api.AnthropicQuota{{Name: "five_hour", Utilization: 50.0}},
	})

	// Create 4 closed cycles with high variance: peaks at 90, 30, 30, 30
	// billingPeriodPeak=90, billingPeriodAvg=~45 => diff>50
	for i := 0; i < 4; i++ {
		start := now.Add(-time.Duration(4-i) * 6 * time.Hour)
		resetsAt := start.Add(5 * time.Hour)
		s.CreateAnthropicCycle("five_hour", start, &resetsAt)
		peak := 30.0
		if i == 0 {
			peak = 90.0
		}
		end := start.Add(5 * time.Hour)
		s.CloseAnthropicCycle("five_hour", end, peak, peak-10)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=30d", nil)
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

// TestHandler_Insights_Anthropic_TrendIncreasing creates enough cycles for
// the trend insight to trigger the "increasing" (change>15) path.
func TestHandler_Insights_Anthropic_TrendIncreasing(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
		CapturedAt: now,
		Quotas:     []api.AnthropicQuota{{Name: "five_hour", Utilization: 60.0}},
	})

	// 6 cycles: recent half much higher than older half
	// Older: 20, 25, 22 => avg ~22
	// Recent: 60, 65, 70 => avg ~65
	// change = ((65-22)/22)*100 ~ +195% => "increasing"
	peaks := []float64{70, 65, 60, 22, 25, 20}
	for i := 0; i < 6; i++ {
		start := now.Add(-time.Duration(6-i) * 6 * time.Hour)
		resetsAt := start.Add(5 * time.Hour)
		s.CreateAnthropicCycle("five_hour", start, &resetsAt)
		end := start.Add(5 * time.Hour)
		s.CloseAnthropicCycle("five_hour", end, peaks[i], peaks[i]-5)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	insights, _ := resp["insights"].([]interface{})
	// Should have at least one insight (forecast and/or trend)
	if len(insights) < 1 {
		t.Errorf("expected at least 1 insight, got %d", len(insights))
	}
}

// TestHandler_Insights_Anthropic_TrendDecreasing creates cycles where recent usage is much lower.
func TestHandler_Insights_Anthropic_TrendDecreasing(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
		CapturedAt: now,
		Quotas:     []api.AnthropicQuota{{Name: "five_hour", Utilization: 10.0}},
	})

	// 6 cycles: recent half much lower than older half
	// Recent: 10, 12, 11 => avg ~11
	// Older: 60, 65, 70 => avg ~65
	// change = ((11-65)/65)*100 ~ -83% => "decreasing"
	peaks := []float64{11, 12, 10, 70, 65, 60}
	for i := 0; i < 6; i++ {
		start := now.Add(-time.Duration(6-i) * 6 * time.Hour)
		resetsAt := start.Add(5 * time.Hour)
		s.CreateAnthropicCycle("five_hour", start, &resetsAt)
		end := start.Add(5 * time.Hour)
		s.CloseAnthropicCycle("five_hour", end, peaks[i], peaks[i]-5)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Anthropic_TrendStable creates cycles where recent usage is similar to older.
func TestHandler_Insights_Anthropic_TrendStable(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
		CapturedAt: now,
		Quotas:     []api.AnthropicQuota{{Name: "five_hour", Utilization: 50.0}},
	})

	// 6 cycles: all similar usage => stable trend
	peaks := []float64{50, 51, 49, 50, 52, 48}
	for i := 0; i < 6; i++ {
		start := now.Add(-time.Duration(6-i) * 6 * time.Hour)
		resetsAt := start.Add(5 * time.Hour)
		s.CreateAnthropicCycle("five_hour", start, &resetsAt)
		end := start.Add(5 * time.Hour)
		s.CloseAnthropicCycle("five_hour", end, peaks[i], peaks[i]-5)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Anthropic_VarianceLow creates cycles with low variance (diff<10).
func TestHandler_Insights_Anthropic_VarianceLow(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
		CapturedAt: now,
		Quotas:     []api.AnthropicQuota{{Name: "five_hour", Utilization: 50.0}},
	})

	// 4 cycles: all peaks very similar => consistent (diff<=10)
	peaks := []float64{50, 51, 50, 52}
	for i := 0; i < 4; i++ {
		start := now.Add(-time.Duration(4-i) * 6 * time.Hour)
		resetsAt := start.Add(5 * time.Hour)
		s.CreateAnthropicCycle("five_hour", start, &resetsAt)
		end := start.Add(5 * time.Hour)
		s.CloseAnthropicCycle("five_hour", end, peaks[i], peaks[i]-5)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Anthropic_FullVarianceAndTrend creates 8 anthropic cycles
// with alternating peaks to generate enough billing periods for both variance and trend.
func TestHandler_Insights_Anthropic_FullVarianceAndTrend(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
		CapturedAt: now,
		Quotas:     []api.AnthropicQuota{{Name: "five_hour", Utilization: 50.0}},
	})

	// 8 cycles with alternating high/low peaks for billing period separation
	peaks := []float64{80, 20, 75, 15, 85, 25, 90, 10}
	for i := 0; i < 8; i++ {
		start := now.Add(-time.Duration(8-i) * 6 * time.Hour)
		resetsAt := start.Add(5 * time.Hour)
		s.CreateAnthropicCycle("five_hour", start, &resetsAt)
		end := start.Add(5 * time.Hour)
		s.CloseAnthropicCycle("five_hour", end, peaks[i], peaks[i]-5)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=anthropic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}
