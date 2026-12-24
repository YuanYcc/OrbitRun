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

func TestHandler_CycleOverview_AntigravityReturnsCycleOverview(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["provider"] != "antigravity" {
		t.Fatalf("expected antigravity provider field, got %v", response["provider"])
	}
	// Default groupBy should be antigravity_claude_gpt
	if response["groupBy"] != api.AntigravityQuotaGroupClaudeGPT {
		t.Fatalf("expected antigravity groupBy '%s', got %v", api.AntigravityQuotaGroupClaudeGPT, response["groupBy"])
	}

	quotaNames, ok := response["quotaNames"].([]interface{})
	if !ok {
		t.Fatalf("expected antigravity quotaNames array, got %T", response["quotaNames"])
	}
	want := api.AntigravityQuotaGroupOrder()
	if len(quotaNames) != len(want) {
		t.Fatalf("expected %d antigravity quota names, got %d", len(want), len(quotaNames))
	}
	for i, w := range want {
		if quotaNames[i] != w {
			t.Fatalf("expected quotaNames[%d]=%s, got %v", i, w, quotaNames[i])
		}
	}
}

func TestHandler_CycleOverview_AntigravityReturnsEmptyWhenNoCycles(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Insert a snapshot but no reset cycles
	now := time.Now().UTC()
	snapshot := &api.AntigravitySnapshot{
		CapturedAt: now,
		Models: []api.AntigravityModelQuota{
			{ModelID: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", Label: "GPT-OSS 120B (Medium)", RemainingFraction: 0.6, RemainingPercent: 60},
			{ModelID: "MODEL_PLACEHOLDER_M36", Label: "Gemini 3.1 Pro", RemainingFraction: 0.8, RemainingPercent: 80},
		},
	}
	if _, err := s.InsertAntigravitySnapshot(snapshot); err != nil {
		t.Fatalf("failed to insert antigravity snapshot: %v", err)
	}

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	// Antigravity returns cycle overview with groupBy matching the query
	if response["groupBy"] != api.AntigravityQuotaGroupClaudeGPT {
		t.Fatalf("expected antigravity groupBy '%s', got %v", api.AntigravityQuotaGroupClaudeGPT, response["groupBy"])
	}

	// Should return empty cycles array when no reset cycles exist
	cycles, ok := response["cycles"].([]interface{})
	if !ok {
		t.Fatalf("expected cycles array, got %T", response["cycles"])
	}
	if len(cycles) != 0 {
		t.Fatalf("expected 0 cycles when no reset cycles exist, got %d", len(cycles))
	}
}

func TestHandler_CycleOverview_AntigravityReturnsSingleActiveCycleRowPerGroup(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	reset := now.Add(4 * time.Hour)
	snapshot := &api.AntigravitySnapshot{
		CapturedAt: now,
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.75, RemainingPercent: 75, ResetTime: &reset},
			{ModelID: "gpt-4o", Label: "GPT 4o", RemainingFraction: 0.65, RemainingPercent: 65, ResetTime: &reset},
		},
	}
	if _, err := s.InsertAntigravitySnapshot(snapshot); err != nil {
		t.Fatalf("failed to insert antigravity snapshot: %v", err)
	}

	if _, err := s.CreateAntigravityCycle("claude-4-5-sonnet", now.Add(-2*time.Hour), &reset); err != nil {
		t.Fatalf("failed to create claude active cycle: %v", err)
	}
	if err := s.UpdateAntigravityCycle("claude-4-5-sonnet", 0.30, 0.10); err != nil {
		t.Fatalf("failed to update claude active cycle: %v", err)
	}

	if _, err := s.CreateAntigravityCycle("gpt-4o", now.Add(-90*time.Minute), &reset); err != nil {
		t.Fatalf("failed to create gpt active cycle: %v", err)
	}
	if err := s.UpdateAntigravityCycle("gpt-4o", 0.40, 0.12); err != nil {
		t.Fatalf("failed to update gpt active cycle: %v", err)
	}

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=antigravity&groupBy=antigravity_claude_gpt", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	cyclesRaw, ok := response["cycles"].([]interface{})
	if !ok {
		t.Fatalf("expected cycles array, got %T", response["cycles"])
	}

	activeCount := 0
	for _, item := range cyclesRaw {
		cycle, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if cycle["cycleEnd"] == nil {
			activeCount++
		}
	}
	if activeCount > 1 {
		t.Fatalf("expected at most 1 active cycle row for antigravity group, got %d", activeCount)
	}
}

func TestAntigravityCycleToMap(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	endTime := now.Add(1 * time.Hour)
	resetTime := now.Add(3 * time.Hour)
	cycle := &store.AntigravityResetCycle{
		ID:         1,
		ModelID:    "claude-sonnet",
		CycleStart: now,
		CycleEnd:   &endTime,
		ResetTime:  &resetTime,
		PeakUsage:  85.5,
		TotalDelta: 10.2,
	}

	result := antigravityCycleToMap(cycle)
	if result["modelId"] != "claude-sonnet" {
		t.Errorf("expected modelId claude-sonnet, got %v", result["modelId"])
	}
	if result["cycleEnd"] == nil {
		t.Error("expected cycleEnd to be set")
	}
	if result["resetTime"] == nil {
		t.Error("expected resetTime to be set")
	}
	if result["peakUsage"] != 85.5 {
		t.Errorf("expected peakUsage 85.5, got %v", result["peakUsage"])
	}
}

func TestAntigravityCycleToMap_NilEnds(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cycle := &store.AntigravityResetCycle{
		ID:         1,
		ModelID:    "gpt-4",
		CycleStart: now,
		PeakUsage:  50.0,
		TotalDelta: 5.0,
	}
	result := antigravityCycleToMap(cycle)
	if result["cycleEnd"] != nil {
		t.Errorf("expected nil cycleEnd, got %v", result["cycleEnd"])
	}
	if _, ok := result["resetTime"]; ok {
		t.Error("expected resetTime to not be set when nil")
	}
}

func TestHandler_Cycles_Antigravity_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity&type=claude-sonnet", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestHandler_Cycles_Antigravity_NoType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)
	if len(response) != 0 {
		t.Errorf("expected empty array when no type specified, got %d items", len(response))
	}
}

func TestHandler_CycleOverview_Antigravity_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestHandler_CycleOverview_Antigravity(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=antigravity", nil)
	w := httptest.NewRecorder()

	h.CycleOverview(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// TestHandler_CycleOverview_Antigravity_NilStore returns empty cycles.
func TestHandler_CycleOverview_Antigravity_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithAntigravity()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	cycles, ok := response["cycles"].([]interface{})
	if !ok {
		t.Fatal("expected cycles array")
	}
	if len(cycles) != 0 {
		t.Errorf("expected empty cycles, got %d", len(cycles))
	}
}

// TestHandler_Cycles_Antigravity_WithType exercises the Antigravity cycles path.
func TestHandler_Cycles_Antigravity_WithType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity&type=claude-gpt", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	// No cycles inserted, so we get empty array
	if response == nil {
		t.Error("expected empty array, not null")
	}
}

// TestHandler_Cycles_Antigravity_NoTypeExtra returns empty array when no type given.
func TestHandler_Cycles_Antigravity_NoTypeExtra(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) != 0 {
		t.Errorf("expected empty array when no type, got %d", len(response))
	}
}

// TestHandler_Cycles_Antigravity_NilStore returns empty array.
func TestHandler_Cycles_Antigravity_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithAntigravity()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity&type=claude-gpt", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Both_WithCodexAndAntigravity exercises codex+antigravity paths.
func TestHandler_Cycles_Both_WithCodexAndAntigravity(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=both&type=five_hour", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["codex"]; !ok {
		t.Error("expected codex key in both cycles response")
	}
}

// TestHandler_Cycles_Antigravity_WithModelID covers the antigravity cycle data path.
func TestHandler_Cycles_Antigravity_WithModelID(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity&type=claude-3-opus-20240229", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_Antigravity_WithStore tests the antigravity overview path.
func TestHandler_CycleOverview_Antigravity_WithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_Cycles_Antigravity_WithActiveCycle covers the active cycle branch.
func TestHandler_Cycles_Antigravity_WithActiveCycle(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Create an active antigravity cycle
	modelID := "claude-3-opus-20240229"
	cycleStart := time.Now().Add(-1 * time.Hour)
	resetTime := time.Now().Add(23 * time.Hour)
	id, err := s.CreateAntigravityCycle(modelID, cycleStart, &resetTime)
	if err != nil || id == 0 {
		t.Fatalf("failed to create antigravity cycle: %v", err)
	}

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity&type="+modelID, nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var cycles []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &cycles); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if len(cycles) == 0 {
		t.Error("expected non-empty cycles (active cycle should be present)")
	}
}

// TestHandler_Cycles_Antigravity_WithHistory covers the history loop branch.
func TestHandler_Cycles_Antigravity_WithHistory(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Create and close an antigravity cycle
	modelID := "claude-3-sonnet-20240229"
	cycleStart := time.Now().Add(-25 * time.Hour)
	resetTime := time.Now().Add(-1 * time.Hour)
	id, err := s.CreateAntigravityCycle(modelID, cycleStart, &resetTime)
	if err != nil || id == 0 {
		t.Fatalf("failed to create antigravity cycle: %v", err)
	}
	cycleEnd := time.Now().Add(-1 * time.Hour)
	if err := s.CloseAntigravityCycle(modelID, cycleEnd, 0.6, 0.4); err != nil {
		t.Fatalf("failed to close antigravity cycle: %v", err)
	}

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity&type="+modelID, nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var cycles []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &cycles); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if len(cycles) == 0 {
		t.Error("expected non-empty cycles (history should be present)")
	}
}

// TestHandler_CycleOverview_AntigravityWithStore exercises cycleOverviewAntigravity happy path.
func TestHandler_CycleOverview_AntigravityWithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "antigravity" {
		t.Errorf("expected provider antigravity, got %v", resp["provider"])
	}
}

// TestHandler_CycleOverview_AntigravityNilStore exercises nil store branch.
func TestHandler_CycleOverview_AntigravityNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Antigravity_WithDataCov exercises cyclesAntigravity with data.
func TestHandler_Cycles_Antigravity_WithDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetTime := now.Add(6 * time.Hour)

	s.CreateAntigravityCycle("claude-4-5-sonnet", now.Add(-6*time.Hour), &resetTime)
	s.CloseAntigravityCycle("claude-4-5-sonnet", now.Add(-1*time.Hour), 80, 60)
	s.CreateAntigravityCycle("claude-4-5-sonnet", now, &resetTime)

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity&type=claude-4-5-sonnet", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp []interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if len(resp) < 1 {
		t.Error("expected at least 1 cycle")
	}
}

// TestHandler_Cycles_Antigravity_NilStoreCov exercises nil store branch.
func TestHandler_Cycles_Antigravity_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity&type=test-model", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Antigravity_NoType exercises empty type branch (returns empty).
func TestHandler_Cycles_Antigravity_NoTypeCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_CycleOverviewAntigravity_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.cycleOverviewAntigravity(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}

func TestHandler_CyclesAntigravity_StoreQueryError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=antigravity&type=claude-3-5-sonnet", nil)
	rr := httptest.NewRecorder()
	h.cyclesAntigravity(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
