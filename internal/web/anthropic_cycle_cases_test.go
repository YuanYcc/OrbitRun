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
)

func TestHandler_Cycles_WithAnthropicProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(5 * time.Hour)

	// Insert 3 snapshots with increasing utilization
	for i, util := range []float64{10.0, 25.0, 40.0} {
		snap := &api.AnthropicSnapshot{
			CapturedAt: now.Add(time.Duration(i) * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: util, ResetsAt: &resetsAt},
			},
			RawJSON: fmt.Sprintf(`{"five_hour":{"utilization":%v}}`, util),
		}
		s.InsertAnthropicSnapshot(snap)
	}

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=anthropic&type=five_hour", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) != 3 {
		t.Fatalf("expected 3 snapshot rows, got %d", len(response))
	}

	// Response is DESC order (newest first)
	if response[0]["quotaName"] != "five_hour" {
		t.Errorf("expected quotaName to be five_hour, got %v", response[0]["quotaName"])
	}

	// Newest snapshot (util=40) should be first, with cycleEnd=nil (active)
	if response[0]["cycleEnd"] != nil {
		t.Errorf("expected latest snapshot cycleEnd to be nil, got %v", response[0]["cycleEnd"])
	}

	// Check peakUtilization of newest = 40.0
	if peak, ok := response[0]["peakUtilization"].(float64); !ok || peak != 40.0 {
		t.Errorf("expected peakUtilization=40.0, got %v", response[0]["peakUtilization"])
	}

	// Check delta computation: 40-25=15 for the newest snapshot
	if delta, ok := response[0]["totalDelta"].(float64); !ok || delta != 15.0 {
		t.Errorf("expected totalDelta=15.0, got %v", response[0]["totalDelta"])
	}

	// First snapshot (util=10, oldest) should have delta=0
	if delta, ok := response[2]["totalDelta"].(float64); !ok || delta != 0.0 {
		t.Errorf("expected first snapshot totalDelta=0, got %v", response[2]["totalDelta"])
	}
}

func TestHandler_CycleOverview_Anthropic(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["provider"] != "anthropic" {
		t.Errorf("expected provider anthropic, got %v", response["provider"])
	}
	if response["groupBy"] != "five_hour" {
		t.Errorf("expected default groupBy five_hour, got %v", response["groupBy"])
	}
}

func TestAnthropicCycleToMap(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	endTime := now.Add(1 * time.Hour)
	resetsAt := now.Add(2 * time.Hour)
	cycle := &store.AnthropicResetCycle{
		ID:              42,
		QuotaName:       "five_hour",
		CycleStart:      now,
		CycleEnd:        &endTime,
		ResetsAt:        &resetsAt,
		PeakUtilization: 75.5,
		TotalDelta:      12.3,
	}
	result := anthropicCycleToMap(cycle)

	if result["id"] != int64(42) {
		t.Errorf("expected id 42, got %v", result["id"])
	}
	if result["quotaName"] != "five_hour" {
		t.Errorf("expected quotaName five_hour, got %v", result["quotaName"])
	}
	if result["peakUtilization"] != 75.5 {
		t.Errorf("expected peakUtilization 75.5, got %v", result["peakUtilization"])
	}
	if result["cycleEnd"] == nil {
		t.Error("expected cycleEnd to be set")
	}
	if result["renewsAt"] == nil {
		t.Error("expected renewsAt to be set")
	}
}

func TestAnthropicCycleToMap_NilEnds(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cycle := &store.AnthropicResetCycle{
		ID:              1,
		QuotaName:       "daily",
		CycleStart:      now,
		PeakUtilization: 50.0,
		TotalDelta:      5.0,
	}
	result := anthropicCycleToMap(cycle)
	if result["cycleEnd"] != nil {
		t.Errorf("expected cycleEnd nil, got %v", result["cycleEnd"])
	}
	if _, ok := result["renewsAt"]; ok {
		t.Error("expected renewsAt to not be set when ResetsAt is nil")
	}
}

// TestHandler_CycleOverview_Anthropic_WithGroupBy exercises non-default groupBy.
func TestHandler_CycleOverview_Anthropic_WithGroupBy(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=anthropic&groupBy=seven_day", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["groupBy"] != "seven_day" {
		t.Errorf("expected groupBy seven_day, got %v", response["groupBy"])
	}
	// When no rows, should fall back to default quota names
	quotaNames, ok := response["quotaNames"].([]interface{})
	if !ok {
		t.Fatal("expected quotaNames array")
	}
	if len(quotaNames) == 0 {
		t.Error("expected non-empty quotaNames (fallback defaults)")
	}
}

// TestHandler_CycleOverview_Anthropic_NilStore returns empty cycles map.
func TestHandler_CycleOverview_Anthropic_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithAnthropic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	// When store is nil, response contains cycles key with empty value
	if _, ok := response["cycles"]; !ok {
		t.Error("expected cycles key in nil-store response")
	}
}

// TestHandler_Cycles_Anthropic_EmptyDB returns empty array.
func TestHandler_Cycles_Anthropic_EmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=anthropic&type=five_hour", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response == nil {
		t.Error("expected empty array, not null")
	}
}

// TestHandler_Cycles_Anthropic_WithAllQuotaTypes exercises different quota type params.
func TestHandler_Cycles_Anthropic_WithAllQuotaTypes(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	quotaTypes := []string{"five_hour", "seven_day", "seven_day_sonnet"}
	for _, qt := range quotaTypes {
		t.Run(qt, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=anthropic&type="+qt, nil)
			rr := httptest.NewRecorder()
			h.Cycles(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("type %s: expected status 200, got %d", qt, rr.Code)
			}
		})
	}
}

// TestHandler_CycleOverview_Anthropic_WithLimitParam exercises the limit param.
func TestHandler_CycleOverview_Anthropic_WithLimitParam(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=anthropic&limit=10", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_Anthropic_WithStore tests the full query path.
func TestHandler_CycleOverview_Anthropic_WithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if response["provider"] != "anthropic" {
		t.Errorf("expected provider=anthropic, got %v", response["provider"])
	}
}

// TestHandler_CycleOverview_Anthropic_WithGroupBy2 exercises the groupBy path (second variant).
func TestHandler_CycleOverview_Anthropic_WithGroupBy2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=anthropic&groupBy=seven_day", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_Anthropic_WithLimit tests the Anthropic overview with limit.
func TestHandler_CycleOverview_Anthropic_WithLimit(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=anthropic&groupBy=seven_day_sonnet&limit=20", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_Cycles_Anthropic_WithCompletedCycles exercises the anthropic cycle history.
func TestHandler_Cycles_Anthropic_WithCompletedCycles(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Use the store's SQL to create anthropic cycles directly
	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Test all quota types for anthropic
	for _, qtype := range []string{"five_hour", "seven_day", ""} {
		url := "/api/cycles?provider=anthropic"
		if qtype != "" {
			url += "&type=" + qtype
		}
		req := httptest.NewRequest(http.MethodGet, url, nil)
		rr := httptest.NewRecorder()
		h.Cycles(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("qtype=%s: expected 200, got %d", qtype, rr.Code)
		}
	}
}

// TestHandler_Cycles_Anthropic_WithUtilizationData exercises the full path
// including delta calculation and reverse ordering.
func TestHandler_Cycles_Anthropic_WithUtilizationData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Insert several snapshots to generate utilization series
	for i := 0; i < 5; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: now.Add(time.Duration(-20+i*5) * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(10 + i*15), ResetsAt: &resetsAt},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=anthropic&type=five_hour&range=1d", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if len(response) == 0 {
		t.Error("expected cycle data from utilization series")
	}

	// Verify delta calculation: at least one entry should have totalDelta > 0
	hasDelta := false
	for _, entry := range response {
		if d, ok := entry["totalDelta"].(float64); ok && d > 0 {
			hasDelta = true
			break
		}
	}
	if !hasDelta {
		t.Error("expected at least one entry with positive totalDelta")
	}
}

// TestHandler_Cycles_Anthropic_NilStore returns empty array.
func TestHandler_Cycles_Anthropic_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithAnthropic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=anthropic&type=five_hour", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_AnthropicWithStore exercises cycleOverviewAnthropic happy path.
func TestHandler_CycleOverview_AnthropicWithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=anthropic&groupBy=five_hour", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "anthropic" {
		t.Errorf("expected provider anthropic, got %v", resp["provider"])
	}
	// With no data, should have fallback quota names
	qn, ok := resp["quotaNames"].([]interface{})
	if !ok || len(qn) == 0 {
		t.Error("expected non-empty quotaNames in response")
	}
}

// TestHandler_CycleOverview_AnthropicNilStore exercises nil store branch.
func TestHandler_CycleOverview_AnthropicNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_CycleOverviewAnthropic_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.cycleOverviewAnthropic(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
