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

// TestHandler_Insights_Synthetic_VarianceAndTrend exercises the variance and trend insights
// with enough cycles to trigger both paths.
func TestHandler_Insights_Synthetic_VarianceAndTrend(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()

	snapshot := &api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Limit: 1000, Requests: 500, RenewsAt: now.Add(5 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 50, RenewsAt: now.Add(1 * time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 2000, RenewsAt: now.Add(3 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	// Create 8 completed cycles with varying consumption to trigger variance + trend
	consumptions := []float64{200, 300, 250, 400, 600, 800, 750, 900}
	for i, c := range consumptions {
		start := now.Add(time.Duration(-(i+1)*6) * time.Hour)
		end := now.Add(time.Duration(-i*6) * time.Hour)
		s.CreateCycle("subscription", start, start.Add(5*time.Hour))
		s.CloseCycle("subscription", end, c, c*0.8)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=30d", nil)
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
	// With 8 billing periods, should see variance + trend insights
	if len(insights) < 2 {
		t.Errorf("expected at least 2 insights (variance+trend), got %d", len(insights))
	}
}

// TestHandler_Insights_Synthetic_VarianceHighSpread creates enough subscription cycles
// for the synthetic variance insight to trigger the "High Variance" (diff>50) path.
func TestHandler_Insights_Synthetic_VarianceHighSpread(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()

	// Insert snapshot so Current doesn't bail
	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 200, Limit: 500},
		Search:     api.QuotaInfo{Requests: 10, Limit: 50},
		ToolCall:   api.QuotaInfo{Requests: 100, Limit: 2000},
	})

	// Create 4 closed subscription cycles: peaks 450, 100, 120, 110
	// Peak=450, avg~195 => diff~130% => high variance
	peaks := []float64{450, 100, 120, 110}
	for i := 0; i < 4; i++ {
		start := now.Add(-time.Duration(4-i) * 24 * time.Hour)
		renewsAt := start.Add(24 * time.Hour)
		s.CreateCycle("subscription", start, renewsAt)
		end := start.Add(24 * time.Hour)
		s.CloseCycle("subscription", end, peaks[i], peaks[i]-20)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=30d", nil)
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

// TestHandler_Insights_Synthetic_VarianceConsistent creates subscription cycles
// that are consistent (diff<=10).
func TestHandler_Insights_Synthetic_VarianceConsistent(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 200, Limit: 500},
		Search:     api.QuotaInfo{Requests: 10, Limit: 50},
		ToolCall:   api.QuotaInfo{Requests: 100, Limit: 2000},
	})

	// All peaks close together => consistent
	peaks := []float64{200, 205, 198, 202}
	for i := 0; i < 4; i++ {
		start := now.Add(-time.Duration(4-i) * 24 * time.Hour)
		renewsAt := start.Add(24 * time.Hour)
		s.CreateCycle("subscription", start, renewsAt)
		end := start.Add(24 * time.Hour)
		s.CloseCycle("subscription", end, peaks[i], peaks[i]-20)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Synthetic_TrendIncreasing creates subscription cycles where
// recent usage is much higher than older, triggering the trend "increasing" path.
func TestHandler_Insights_Synthetic_TrendIncreasing(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 400, Limit: 500},
		Search:     api.QuotaInfo{Requests: 10, Limit: 50},
		ToolCall:   api.QuotaInfo{Requests: 100, Limit: 2000},
	})

	// 6 cycles: recent 3 much higher than older 3
	peaks := []float64{400, 380, 420, 100, 110, 120}
	for i := 0; i < 6; i++ {
		start := now.Add(-time.Duration(6-i) * 24 * time.Hour)
		renewsAt := start.Add(24 * time.Hour)
		s.CreateCycle("subscription", start, renewsAt)
		end := start.Add(24 * time.Hour)
		s.CloseCycle("subscription", end, peaks[i], peaks[i]-20)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Synthetic_TrendDecreasing creates subscription cycles where
// recent usage is much lower than older, triggering the trend "decreasing" path.
func TestHandler_Insights_Synthetic_TrendDecreasing(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 50, Limit: 500},
		Search:     api.QuotaInfo{Requests: 10, Limit: 50},
		ToolCall:   api.QuotaInfo{Requests: 100, Limit: 2000},
	})

	// 6 cycles: recent 3 much lower than older 3
	peaks := []float64{50, 60, 55, 400, 380, 420}
	for i := 0; i < 6; i++ {
		start := now.Add(-time.Duration(6-i) * 24 * time.Hour)
		renewsAt := start.Add(24 * time.Hour)
		s.CreateCycle("subscription", start, renewsAt)
		end := start.Add(24 * time.Hour)
		s.CloseCycle("subscription", end, peaks[i], peaks[i]-20)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Synthetic_TrendStable creates subscription cycles where
// recent and older usage are similar, triggering the trend "stable" path.
func TestHandler_Insights_Synthetic_TrendStable(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 200, Limit: 500},
		Search:     api.QuotaInfo{Requests: 10, Limit: 50},
		ToolCall:   api.QuotaInfo{Requests: 100, Limit: 2000},
	})

	// 6 cycles: all similar peaks => stable
	peaks := []float64{200, 205, 198, 202, 199, 201}
	for i := 0; i < 6; i++ {
		start := now.Add(-time.Duration(6-i) * 24 * time.Hour)
		renewsAt := start.Add(24 * time.Hour)
		s.CreateCycle("subscription", start, renewsAt)
		end := start.Add(24 * time.Hour)
		s.CloseCycle("subscription", end, peaks[i], peaks[i]-20)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Synthetic_TrendWithManyPeriods creates 8 cycles that form distinct billing periods.
// Uses dramatically different peaks to force billing period boundaries.
func TestHandler_Insights_Synthetic_TrendWithManyPeriods(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 300, Limit: 500},
		Search:     api.QuotaInfo{Requests: 10, Limit: 50},
		ToolCall:   api.QuotaInfo{Requests: 100, Limit: 2000},
	})

	// Create 8 cycles with alternating high/low peaks to force separate billing periods
	// Each pair forms a distinct billing period (because of 50% drop rule)
	// Pattern: high, low, high, low, high, low, high, low
	// This creates 8 billing periods (each low forces a new period)
	peaks := []float64{300, 50, 350, 60, 400, 55, 450, 45}
	for i := 0; i < 8; i++ {
		start := now.Add(-time.Duration(8-i) * 24 * time.Hour)
		renewsAt := start.Add(24 * time.Hour)
		s.CreateCycle("subscription", start, renewsAt)
		end := start.Add(24 * time.Hour)
		s.CloseCycle("subscription", end, peaks[i], peaks[i]-10)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}
