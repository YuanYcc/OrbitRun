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

func TestHandler_Insights_WithSyntheticProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	snapshot := &api.Snapshot{
		CapturedAt: time.Now().UTC(),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 154.3, RenewsAt: time.Now().Add(5 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 10, RenewsAt: time.Now().Add(1 * time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 7635, RenewsAt: time.Now().Add(3 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic", nil)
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

func TestHandler_Insights_Synthetic_WithRichData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	// Insert snapshots over 30 days to trigger various insight branches
	for i := 0; i < 30; i++ {
		snapshot := &api.Snapshot{
			CapturedAt: now.Add(-time.Duration(i) * 24 * time.Hour),
			Sub:        api.QuotaInfo{Limit: 1000, Requests: float64(100 + i*20), RenewsAt: now.Add(time.Duration(5-i) * time.Hour)},
			Search:     api.QuotaInfo{Limit: 250, Requests: float64(i * 5), RenewsAt: now.Add(time.Duration(1) * time.Hour)},
			ToolCall:   api.QuotaInfo{Limit: 16200, Requests: float64(i * 200), RenewsAt: now.Add(time.Duration(3) * time.Hour)},
		}
		s.InsertSnapshot(snapshot)
	}

	cfg := createTestConfigWithSynthetic()
	tr := tracker.New(s, nil)
	h := NewHandler(s, tr, nil, nil, cfg)

	// Test with different ranges
	for _, r := range []string{"", "7d", "30d"} {
		t.Run("range_"+r, func(t *testing.T) {
			url := "/api/insights?provider=synthetic"
			if r != "" {
				url += "&range=" + r
			}
			req := httptest.NewRequest(http.MethodGet, url, nil)
			rr := httptest.NewRecorder()
			h.Insights(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("expected status 200, got %d", rr.Code)
			}
		})
	}
}

// TestHandler_Insights_Synthetic_WithCycles exercises cycle-based insight paths.
func TestHandler_Insights_Synthetic_WithCycles(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()

	// Insert snapshot and create cycles to exercise insight paths
	snapshot := &api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 900, RenewsAt: now.Add(5 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 100, RenewsAt: now.Add(1 * time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 8000, RenewsAt: now.Add(3 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	s.CreateCycle("subscription", now.Add(-48*time.Hour), now.Add(-24*time.Hour))
	s.CreateCycle("subscription", now.Add(-24*time.Hour), now)
	s.CreateCycle("search", now.Add(-48*time.Hour), now.Add(-24*time.Hour))
	s.CreateSession("sess-1", now.Add(-3*time.Hour), 60, "synthetic")

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=7d", nil)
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
	// 4 stat cards should always be present
	if len(stats) != 4 {
		t.Errorf("expected 4 stats, got %d", len(stats))
	}
}

// TestHandler_Insights_Synthetic_WithDifferentRanges exercises the range param.
func TestHandler_Insights_Synthetic_WithDifferentRanges(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	snapshot := &api.Snapshot{
		CapturedAt: time.Now().UTC(),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 500, RenewsAt: time.Now().Add(5 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 50, RenewsAt: time.Now().Add(1 * time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 2000, RenewsAt: time.Now().Add(3 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	for _, rangeParam := range []string{"1d", "7d", "30d"} {
		t.Run(rangeParam, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range="+rangeParam, nil)
			rr := httptest.NewRecorder()
			h.Insights(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("range %s: expected status 200, got %d", rangeParam, rr.Code)
			}

			var response map[string]interface{}
			if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
				t.Fatalf("range %s: failed to parse JSON: %v", rangeParam, err)
			}

			if _, ok := response["stats"]; !ok {
				t.Errorf("range %s: expected stats field", rangeParam)
			}
		})
	}
}

// TestHandler_Insights_Synthetic_WithManyDataPoints exercises more insight paths.
func TestHandler_Insights_Synthetic_WithManyDataPoints(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()

	// Insert enough data to trigger variance and weekly pace insights
	for i := 0; i < 5; i++ {
		s.CreateCycle("subscription", now.Add(-time.Duration(i+1)*24*time.Hour), now.Add(-time.Duration(i)*24*time.Hour))
	}

	snapshot := &api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 800, RenewsAt: now.Add(5 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 100, RenewsAt: now.Add(1 * time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 5000, RenewsAt: now.Add(3 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	for _, rangeParam := range []string{"1d", "7d", "30d"} {
		t.Run(rangeParam, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range="+rangeParam, nil)
			rr := httptest.NewRecorder()
			h.Insights(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("range %s: expected status 200, got %d", rangeParam, rr.Code)
			}

			var response map[string]interface{}
			if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
				t.Fatalf("range %s: failed to parse JSON: %v", rangeParam, err)
			}

			if _, ok := response["insights"]; !ok {
				t.Errorf("range %s: expected insights field", rangeParam)
			}
		})
	}
}

// TestHandler_Insights_Synthetic_WithCycleData exercises the cycle branches.
func TestHandler_Insights_Synthetic_WithCycleData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Insert a snapshot so latest != nil
	renewsAt := time.Now().Add(5 * time.Hour)
	snap := &api.Snapshot{
		CapturedAt: time.Now().UTC(),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 800, RenewsAt: renewsAt},
		Search:     api.QuotaInfo{Limit: 250, Requests: 50, RenewsAt: renewsAt},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 3000, RenewsAt: renewsAt},
	}
	s.InsertSnapshot(snap)

	tr := tracker.New(s, nil)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, tr, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=7d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["stats"]; !ok {
		t.Error("expected stats field")
	}
}

//    (covers the cycle_utilization, weekly_pace, top_session branches)

// TestHandler_Insights_Synthetic_WithCompletedCycles2 exercises the cycle insight branches with completed cycles.
func TestHandler_Insights_Synthetic_WithCompletedCycles2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now()

	// Insert a snapshot with high subscription usage
	renewsAt := now.Add(5 * time.Hour)
	snap := &api.Snapshot{
		CapturedAt: now.UTC(),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 900, RenewsAt: renewsAt},
		Search:     api.QuotaInfo{Limit: 250, Requests: 100, RenewsAt: renewsAt},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 5000, RenewsAt: renewsAt},
	}
	s.InsertSnapshot(snap)

	// Create multiple completed cycles to trigger insights
	for i := 0; i < 5; i++ {
		start := now.Add(time.Duration(-6*(i+1)) * time.Hour)
		end := now.Add(time.Duration(-(i+1)*5) * time.Hour)
		id, _ := s.CreateCycle("subscription", start, renewsAt)
		if id > 0 {
			s.CloseCycle("subscription", end, 1200.0, 1100.0)
		}
	}

	tr := tracker.New(s, nil)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, tr, nil, nil, cfg)

	// Test with 30d range to ensure long-range data paths are hit
	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	// Should have insights from the cycle data
	if _, ok := response["insights"]; !ok {
		t.Error("expected insights field")
	}
}

// TestHandler_Insights_Synthetic_CycleUtilization exercises the cycle_utilization insight
// with different utilization levels to cover all severity branches.
func TestHandler_Insights_Synthetic_CycleUtilization(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		subLimit    float64
		avgPerCycle float64 // approximate, controlled via cycle consumption
		wantSev     string
	}{
		{"low_utilization_under25", 1000, 200, "warning"},
		{"moderate_utilization_25_50", 1000, 400, "info"},
		{"good_utilization_50_80", 1000, 650, "positive"},
		{"high_utilization_80_95", 1000, 850, "warning"},
		{"critical_utilization_over95", 1000, 960, "negative"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := store.New(":memory:")
			defer s.Close()

			cfg := createTestConfigWithSynthetic()
			h := NewHandler(s, nil, nil, nil, cfg)

			now := time.Now().UTC()

			// Insert snapshot with known limit
			snapshot := &api.Snapshot{
				CapturedAt: now,
				Sub:        api.QuotaInfo{Limit: tt.subLimit, Requests: tt.avgPerCycle, RenewsAt: now.Add(5 * time.Hour)},
				Search:     api.QuotaInfo{Limit: 250, Requests: 0, RenewsAt: now.Add(1 * time.Hour)},
				ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 0, RenewsAt: now.Add(3 * time.Hour)},
			}
			s.InsertSnapshot(snapshot)

			// Create completed subscription cycles with known peak consumption
			for i := 0; i < 3; i++ {
				start := now.Add(time.Duration(-(i+1)*6) * time.Hour)
				end := now.Add(time.Duration(-i*6) * time.Hour)
				s.CreateCycle("subscription", start, start.Add(5*time.Hour))
				s.CloseCycle("subscription", end, tt.avgPerCycle, tt.avgPerCycle*0.8)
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
			if !ok || len(insights) == 0 {
				t.Fatal("expected at least one insight")
			}
		})
	}
}

// TestHandler_Insights_Synthetic_WeeklyPace exercises the weekly_pace insight path.
func TestHandler_Insights_Synthetic_WeeklyPace(t *testing.T) {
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

	// Create cycles in last 7 days and last 30 days
	for i := 0; i < 6; i++ {
		start := now.Add(time.Duration(-(i+1)*24) * time.Hour)
		end := now.Add(time.Duration(-i*24) * time.Hour)
		s.CreateCycle("subscription", start, start.Add(5*time.Hour))
		s.CloseCycle("subscription", end, 200, 150)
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
	// Should have weekly_pace insight
	if len(insights) == 0 {
		t.Error("expected at least one insight")
	}
}

// TestHandler_Insights_Synthetic_NilStore exercises nil store in buildSyntheticInsights.
func TestHandler_Insights_Synthetic_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Synthetic_HiddenInsights exercises insights with hidden keys.
func TestHandler_Insights_Synthetic_HiddenInsightsCov(t *testing.T) {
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

	// Set hidden_insights to hide all insights
	s.SetSetting("hidden_insights", `["utilization","weekly_pace","variance","trend"]`)

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=synthetic&range=30d", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}
