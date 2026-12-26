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

func TestHandler_Current_WithAnthropicProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 45.0, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 20.0, ResetsAt: &resetsAt},
		},
		RawJSON: `{"five_hour":{"utilization":0.45},"seven_day":{"utilization":0.20}}`,
	}
	s.InsertAnthropicSnapshot(snapshot)

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["capturedAt"]; !ok {
		t.Error("expected capturedAt field")
	}

	quotas, ok := response["quotas"].([]interface{})
	if !ok {
		t.Fatal("expected quotas array")
	}

	if len(quotas) != 2 {
		t.Errorf("expected 2 quotas, got %d", len(quotas))
	}

	// Verify first quota has expected fields
	q0, ok := quotas[0].(map[string]interface{})
	if !ok {
		t.Fatal("expected first quota to be a map")
	}
	if q0["name"] != "five_hour" {
		t.Errorf("expected first quota name 'five_hour', got %v", q0["name"])
	}
	if q0["displayName"] != "5-Hour Limit" {
		t.Errorf("expected displayName '5-Hour Limit', got %v", q0["displayName"])
	}
	if _, ok := q0["status"]; !ok {
		t.Error("expected status field")
	}
}

func TestHandler_Current_AnthropicEmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200 for empty DB, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["capturedAt"]; !ok {
		t.Error("expected capturedAt field even with empty DB")
	}

	quotas, ok := response["quotas"].([]interface{})
	if !ok {
		t.Fatal("expected quotas array")
	}
	if len(quotas) != 0 {
		t.Errorf("expected 0 quotas with empty DB, got %d", len(quotas))
	}
}

func TestHandler_Summary_WithAnthropicProvider(t *testing.T) {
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

	tr := tracker.NewAnthropicTracker(s, nil)
	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetAnthropicTracker(tr)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	// Summary should be keyed by quota name
	if _, ok := response["five_hour"]; !ok {
		t.Error("expected five_hour summary")
	}
}

func TestHandler_Current_Anthropic_WithData(t *testing.T) {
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

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	quotas, ok := response["quotas"].([]interface{})
	if !ok {
		t.Fatal("expected quotas array in response")
	}
	if len(quotas) != 2 {
		t.Errorf("expected 2 quotas, got %d", len(quotas))
	}

	// Verify first quota structure
	q0, ok := quotas[0].(map[string]interface{})
	if !ok {
		t.Fatal("expected quota to be a map")
	}
	if q0["name"] != "five_hour" {
		t.Errorf("expected first quota name 'five_hour', got %v", q0["name"])
	}
	if q0["utilization"].(float64) != 45.2 {
		t.Errorf("expected utilization 45.2, got %v", q0["utilization"])
	}
}

func TestHandler_Current_Anthropic_EmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	quotas, ok := response["quotas"].([]interface{})
	if !ok {
		t.Fatal("expected quotas array in response")
	}
	if len(quotas) != 0 {
		t.Errorf("expected empty quotas for empty DB, got %d", len(quotas))
	}
}

func TestBuildAnthropicSummaryResponse(t *testing.T) {
	t.Parallel()
	resetsAt := time.Now().UTC().Add(3 * time.Hour)
	summary := &tracker.AnthropicSummary{
		QuotaName:       "five_hour",
		CurrentUtil:     45.0,
		ResetsAt:        &resetsAt,
		TimeUntilReset:  3 * time.Hour,
		CurrentRate:     5.0,
		ProjectedUtil:   80.0,
		CompletedCycles: 10,
		AvgPerCycle:     55.0,
		PeakCycle:       90.0,
		TotalTracked:    500.0,
		TrackingSince:   time.Now().UTC().Add(-7 * 24 * time.Hour),
	}

	result := buildAnthropicSummaryResponse(summary)

	if result["quotaName"] != "five_hour" {
		t.Errorf("expected quotaName five_hour, got %v", result["quotaName"])
	}
	if result["resetsAt"] == nil {
		t.Error("expected resetsAt to be set")
	}
	if result["trackingSince"] == nil {
		t.Error("expected trackingSince to be set")
	}
	if result["currentRate"] != 5.0 {
		t.Errorf("expected currentRate 5.0, got %v", result["currentRate"])
	}
}

func TestBuildAnthropicSummaryResponse_NoResetsAt(t *testing.T) {
	t.Parallel()
	summary := &tracker.AnthropicSummary{
		QuotaName:   "daily",
		CurrentUtil: 20.0,
	}
	result := buildAnthropicSummaryResponse(summary)
	if _, ok := result["resetsAt"]; ok {
		t.Error("expected no resetsAt when nil")
	}
	if result["trackingSince"] != nil {
		t.Error("expected nil trackingSince for zero time")
	}
}

// TestHandler_Current_Anthropic_WithHighUtilization exercises critical status path.
func TestHandler_Current_Anthropic_WithHighUtilization(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(1 * time.Hour)
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 97.5, ResetsAt: &resetsAt},
		},
		RawJSON: `{}`,
	}
	s.InsertAnthropicSnapshot(snapshot)

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	quotas, ok := response["quotas"].([]interface{})
	if !ok || len(quotas) == 0 {
		t.Fatal("expected quotas array")
	}

	q := quotas[0].(map[string]interface{})
	if q["status"] != "critical" {
		t.Errorf("expected status critical for 97.5%% utilization, got %v", q["status"])
	}
}

// TestHandler_Current_Anthropic_WithNoResetsAt exercises the path without reset time.
func TestHandler_Current_Anthropic_WithNoResetsAt(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	snapshot := &api.AnthropicSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 45.0, ResetsAt: nil},
		},
		RawJSON: `{}`,
	}
	s.InsertAnthropicSnapshot(snapshot)

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	quotas, ok := response["quotas"].([]interface{})
	if !ok || len(quotas) == 0 {
		t.Fatal("expected quotas array")
	}

	q := quotas[0].(map[string]interface{})
	// resetsAt should not be present when nil
	if _, ok := q["resetsAt"]; ok {
		t.Error("expected no resetsAt when ResetsAt is nil")
	}
}

// TestHandler_Summary_Anthropic_WithData exercises the anthropic summary data path.
func TestHandler_Summary_Anthropic_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(2 * time.Hour)
	for i := 0; i < 5; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * 10 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(20 + i*5), ResetsAt: &resetsAt},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Current_Anthropic_AllStatusLevels exercises all utilization status levels.
func TestHandler_Current_Anthropic_AllStatusLevels(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		utilization    float64
		expectedStatus string
	}{
		{"healthy", 30.0, "healthy"},
		{"warning", 55.0, "warning"},
		{"danger", 85.0, "danger"},
		{"critical", 96.0, "critical"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := store.New(":memory:")
			defer s.Close()

			resetsAt := time.Now().Add(3 * time.Hour)
			snapshot := &api.AnthropicSnapshot{
				CapturedAt: time.Now().UTC(),
				Quotas: []api.AnthropicQuota{
					{Name: "five_hour", Utilization: tt.utilization, ResetsAt: &resetsAt},
				},
				RawJSON: `{}`,
			}
			s.InsertAnthropicSnapshot(snapshot)

			cfg := createTestConfigWithAnthropic()
			h := NewHandler(s, nil, nil, nil, cfg)

			req := httptest.NewRequest(http.MethodGet, "/api/current?provider=anthropic", nil)
			rr := httptest.NewRecorder()
			h.Current(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("expected status 200, got %d", rr.Code)
			}

			var response map[string]interface{}
			json.Unmarshal(rr.Body.Bytes(), &response)

			quotas, ok := response["quotas"].([]interface{})
			if !ok || len(quotas) == 0 {
				t.Fatal("expected quotas array")
			}

			q := quotas[0].(map[string]interface{})
			if q["status"] != tt.expectedStatus {
				t.Errorf("expected status %s for %.0f%% utilization, got %v", tt.expectedStatus, tt.utilization, q["status"])
			}
		})
	}
}

// TestHandler_Current_Anthropic_WithTrackerData exercises buildAnthropicCurrent
// with an anthropicTracker that has usage summary data.
func TestHandler_Current_Anthropic_WithTrackerData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Insert several snapshots so the tracker has data
	for i := 0; i < 3; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: now.Add(time.Duration(-10+i*5) * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(20 + i*10), ResetsAt: &resetsAt},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	cfg := createTestConfigWithAnthropic()
	anthTracker := tracker.NewAnthropicTracker(s, nil)

	// Process snapshots through tracker
	latest, _ := s.QueryLatestAnthropic()
	if latest != nil {
		anthTracker.Process(latest)
	}

	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetAnthropicTracker(anthTracker)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	quotas, ok := response["quotas"].([]interface{})
	if !ok || len(quotas) == 0 {
		t.Fatal("expected quotas array")
	}
}
