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

func TestHandler_Cycles_Copilot_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestCopilotCycleToMap(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	endTime := now.Add(1 * time.Hour)
	resetDate := now.Add(24 * time.Hour)
	cycle := &store.CopilotResetCycle{
		ID:         1,
		QuotaName:  "premium_interactions",
		CycleStart: now,
		CycleEnd:   &endTime,
		ResetDate:  &resetDate,
		PeakUsed:   500,
		TotalDelta: 100,
	}

	result := copilotCycleToMap(cycle)
	if result["quotaName"] != "premium_interactions" {
		t.Errorf("expected quotaName premium_interactions, got %v", result["quotaName"])
	}
	if result["cycleEnd"] == nil {
		t.Error("expected cycleEnd to be set")
	}
	if result["resetDate"] == nil {
		t.Error("expected resetDate to be set")
	}
}

func TestCopilotCycleToMap_NilEnds(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cycle := &store.CopilotResetCycle{
		ID:         1,
		QuotaName:  "premium_interactions",
		CycleStart: now,
		PeakUsed:   100,
		TotalDelta: 50,
	}

	result := copilotCycleToMap(cycle)
	if result["cycleEnd"] != nil {
		t.Errorf("expected nil cycleEnd, got %v", result["cycleEnd"])
	}
	if _, ok := result["resetDate"]; ok {
		t.Error("expected resetDate to not be set when nil")
	}
}

func TestHandler_CycleOverview_Copilot_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestHandler_Cycles_Copilot_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetDate := time.Now().UTC().Add(24 * time.Hour)
	for i := 0; i < 10; i++ {
		snapshot := &api.CopilotSnapshot{
			CapturedAt: time.Now().UTC().Add(-time.Duration(10-i) * 10 * time.Minute),
			ResetDate:  &resetDate,
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 1000, Remaining: 1000 - i*50, PercentRemaining: float64(100 - i*5)},
			},
		}
		s.InsertCopilotSnapshot(snapshot)
	}

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=copilot&type=premium_interactions&range=7d", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)
	if len(response) == 0 {
		t.Error("expected non-empty cycles response with data")
	}
}

func TestHandler_CycleOverview_Copilot_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetDate := time.Now().UTC().Add(24 * time.Hour)
	for i := 0; i < 5; i++ {
		snapshot := &api.CopilotSnapshot{
			CapturedAt: time.Now().UTC().Add(-time.Duration(5-i) * 10 * time.Minute),
			ResetDate:  &resetDate,
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 1000, Remaining: 900 - i*50, PercentRemaining: float64(90 - i*5)},
			},
		}
		s.InsertCopilotSnapshot(snapshot)
	}

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot&limit=10", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestHandler_CycleOverview_Copilot(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot", nil)
	w := httptest.NewRecorder()

	h.CycleOverview(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// TestHandler_CycleOverview_Copilot_NilStore returns empty cycles.
func TestHandler_CycleOverview_Copilot_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithCopilot()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot", nil)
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

// TestHandler_CycleOverview_Copilot_WithStore exercises normal copilot path.
func TestHandler_CycleOverview_Copilot_WithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["provider"] != "copilot" {
		t.Errorf("expected provider copilot, got %v", response["provider"])
	}
	// No cycles yet, should fall back to default quota names
	quotaNames, ok := response["quotaNames"].([]interface{})
	if !ok {
		t.Fatal("expected quotaNames array")
	}
	if len(quotaNames) == 0 {
		t.Error("expected non-empty quotaNames defaults")
	}
}

// TestHandler_CycleOverview_Copilot_WithGroupBy exercises non-default groupBy.
func TestHandler_CycleOverview_Copilot_WithGroupBy(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot&groupBy=chat", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["groupBy"] != "chat" {
		t.Errorf("expected groupBy chat, got %v", response["groupBy"])
	}
}

// TestHandler_CycleOverview_Copilot_WithStore2 tests the copilot overview path (second variant).
func TestHandler_CycleOverview_Copilot_WithStore2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if response["provider"] != "copilot" {
		t.Errorf("expected provider=copilot, got %v", response["provider"])
	}
}

// TestHandler_CycleOverview_Copilot_WithGroupBy2 exercises the copilot groupBy path (second variant).
func TestHandler_CycleOverview_Copilot_WithGroupBy2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot&groupBy=chat", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_Copilot_WithCompletions exercises copilot completions groupBy.
func TestHandler_CycleOverview_Copilot_WithCompletions(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot&groupBy=completions&limit=10", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if response["provider"] != "copilot" {
		t.Errorf("expected provider=copilot, got %v", response["provider"])
	}
}

// TestHandler_Cycles_Both_WithCopilotData exercises the copilot branch in cyclesBoth.
func TestHandler_Cycles_Both_WithCopilotData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=both&type=subscription&codexType=five_hour", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	// All providers should appear
	for _, key := range []string{"synthetic", "zai", "anthropic", "codex", "antigravity"} {
		if _, ok := response[key]; !ok {
			t.Errorf("expected %s key in both response", key)
		}
	}
}

// TestHandler_Cycles_Copilot_WithStore exercises copilot cycles path.
func TestHandler_Cycles_Copilot_WithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=copilot&type=chat", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Copilot_NilStore returns empty array.
func TestHandler_Cycles_Copilot_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithCopilot()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=copilot&type=chat", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Both_WithCopilotActiveCycle exercises copilot branch in cyclesBoth
// with active and history copilot cycles.
func TestHandler_Cycles_Both_WithCopilotActiveCycleCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Insert copilot snapshot to create cycle data
	now := time.Now().UTC()
	resetDate := now.Add(24 * time.Hour)
	copilotSnapshot := &api.CopilotSnapshot{
		CapturedAt: now,
		Quotas: []api.CopilotQuota{
			{Name: "chat", Entitlement: 300, Remaining: 150, PercentRemaining: 50.0},
		},
		ResetDate: &resetDate,
	}
	s.InsertCopilotSnapshot(copilotSnapshot)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=both&copilotType=chat", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	// cyclesBoth handles synthetic, zai, anthropic, codex, antigravity (NOT copilot)
	// Verify at least one of those keys is present
	foundKey := false
	for _, key := range []string{"synthetic", "zai", "anthropic", "codex", "antigravity"} {
		if _, ok := response[key]; ok {
			foundKey = true
			break
		}
	}
	if !foundKey {
		t.Error("expected at least one provider key in both response")
	}
}

// TestHandler_CycleOverview_CopilotWithStore exercises cycleOverviewCopilot happy path.
func TestHandler_CycleOverview_CopilotWithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot&groupBy=premium_interactions", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "copilot" {
		t.Errorf("expected provider copilot, got %v", resp["provider"])
	}
}

// TestHandler_CycleOverview_CopilotNilStore exercises nil store branch.
func TestHandler_CycleOverview_CopilotNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Copilot_WithDataCov exercises cyclesCopilot with data.
func TestHandler_Cycles_Copilot_WithDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetDate := now.Add(24 * time.Hour)

	for i := 0; i < 3; i++ {
		s.InsertCopilotSnapshot(&api.CopilotSnapshot{
			CapturedAt: now.Add(-time.Duration(3-i) * time.Hour),
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 300, Remaining: 300 - i*80, PercentRemaining: float64(100 - i*27)},
			},
			ResetDate:   &resetDate,
			CopilotPlan: "business",
		})
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=copilot&type=premium_interactions", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Copilot_NilStoreCov exercises nil store branch.
func TestHandler_Cycles_Copilot_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_CycleOverviewCopilot_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.cycleOverviewCopilot(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
