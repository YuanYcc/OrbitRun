package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_Cycles_WithSyntheticProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.CreateCycle("subscription", now, now.Add(5*time.Hour))

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=subscription", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) == 0 {
		t.Fatal("expected at least one cycle")
	}

	if response[0]["quotaType"] != "subscription" {
		t.Errorf("expected quotaType to be subscription, got %v", response[0]["quotaType"])
	}
}

func TestHandler_Cycles_SyntheticActiveAndCompleted(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()

	// Create an active cycle
	s.CreateCycle("subscription", now, now.Add(5*time.Hour))

	// Note: We can't easily create a completed cycle through the Store API
	// as cycles are typically closed automatically by the tracker
	// But we can verify the active cycle is present

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=subscription", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) == 0 {
		t.Fatal("expected at least one cycle")
	}

	// The active cycle should have nil cycleEnd
	if response[0]["cycleEnd"] != nil {
		t.Error("expected active cycle to have nil cycleEnd")
	}
}

func TestHandler_CycleOverview_Synthetic(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["provider"] != "synthetic" {
		t.Errorf("expected provider synthetic, got %v", response["provider"])
	}
	if response["groupBy"] != "subscription" {
		t.Errorf("expected default groupBy subscription, got %v", response["groupBy"])
	}
}

func TestHandler_CyclesSynthetic_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()

	// Create an active cycle and closed cycles
	s.CreateCycle("subscription", now.Add(-1*time.Hour), now.Add(23*time.Hour))

	s.CreateCycle("subscription", now.Add(-48*time.Hour), now.Add(-24*time.Hour))
	s.CloseCycle("subscription", now.Add(-24*time.Hour), 300, 300)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=subscription", nil)
	w := httptest.NewRecorder()

	h.Cycles(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result []map[string]interface{}
	json.NewDecoder(w.Body).Decode(&result)
	if len(result) == 0 {
		t.Error("expected non-empty cycles response")
	}
}

func TestHandler_CyclesSynthetic_InvalidType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=invalid", nil)
	w := httptest.NewRecorder()

	h.Cycles(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

// TestHandler_CycleOverview_Synthetic_WithGroupBy exercises non-default groupBy.
func TestHandler_CycleOverview_Synthetic_WithGroupBy(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=synthetic&groupBy=search", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["groupBy"] != "search" {
		t.Errorf("expected groupBy search, got %v", response["groupBy"])
	}
}

// TestHandler_CycleOverview_Synthetic_NilStore returns empty cycles.
func TestHandler_CycleOverview_Synthetic_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=synthetic", nil)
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

// TestHandler_Cycles_Synthetic_WithLimitParam exercises the limit param.
func TestHandler_Cycles_Synthetic_WithLimitParam(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()
	s.CreateCycle("subscription", now.Add(-2*time.Hour), now.Add(-1*time.Hour))
	s.CreateCycle("subscription", now.Add(-1*time.Hour), now)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=subscription&limit=1", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Synthetic_WithActiveCycle exercises the active != nil path.
func TestHandler_Cycles_Synthetic_WithActiveCycle(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()
	// Create an active cycle (no end time)
	s.CreateCycle("subscription", now.Add(-1*time.Hour), now.Add(4*time.Hour))

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=subscription", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) == 0 {
		t.Error("expected at least one cycle (the active one)")
	}
}

// TestHandler_Cycles_Synthetic_NilStore returns empty array.
func TestHandler_Cycles_Synthetic_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=subscription", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

//    with real store data (covers active+history branches)

// TestHandler_Cycles_Synthetic_WithTypeSearch covers the search quota type path.
func TestHandler_Cycles_Synthetic_WithTypeSearch(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=search", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Synthetic_InvalidType covers the 400 invalid type path.
func TestHandler_Cycles_Synthetic_InvalidType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=invalid_type", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_Synthetic_WithStore exercises the synthetic path.
func TestHandler_CycleOverview_Synthetic_WithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

//    (covers the active cycle and history loop branches)

// TestHandler_Cycles_Synthetic_WithCompletedCycles covers the history loop.
func TestHandler_Cycles_Synthetic_WithCompletedCycles(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Create and close a cycle so history is non-empty
	cycleStart := time.Now().Add(-6 * time.Hour)
	cycleEnd := time.Now().Add(-1 * time.Hour)
	renewsAt := time.Now().Add(5 * time.Hour)

	id, err := s.CreateCycle("subscription", cycleStart, renewsAt)
	if err != nil {
		t.Fatalf("failed to create cycle: %v", err)
	}
	if id == 0 {
		t.Fatal("expected non-zero cycle ID")
	}
	if err := s.CloseCycle("subscription", cycleEnd, 800.0, 850.0); err != nil {
		t.Fatalf("failed to close cycle: %v", err)
	}

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=subscription", nil)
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
		t.Error("expected non-empty cycles list")
	}
}

// TestHandler_Cycles_Synthetic_WithActiveCycle2 covers the active cycle branch.
func TestHandler_Cycles_Synthetic_WithActiveCycle2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Create an active (unclosed) cycle
	cycleStart := time.Now().Add(-1 * time.Hour)
	renewsAt := time.Now().Add(5 * time.Hour)
	_, err := s.CreateCycle("subscription", cycleStart, renewsAt)
	if err != nil {
		t.Fatalf("failed to create cycle: %v", err)
	}

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=subscription", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var cycles []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &cycles); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	// Should have the active cycle
	if len(cycles) == 0 {
		t.Error("expected non-empty cycles list (active cycle)")
	}
}

// TestHandler_Cycles_Synthetic_ToolcallType covers the toolcall type path.
func TestHandler_Cycles_Synthetic_ToolcallType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=toolcall", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Synthetic_WithActiveAndHistory exercises active cycle + history path.
func TestHandler_Cycles_Synthetic_WithActiveAndHistory(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()

	// Create completed cycle
	s.CreateCycle("subscription", now.Add(-10*time.Hour), now.Add(-5*time.Hour))

	// Create active cycle (no end time)
	s.CreateCycle("subscription", now.Add(-2*time.Hour), now.Add(3*time.Hour))

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=subscription", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) < 1 {
		t.Error("expected at least one cycle")
	}
}

// TestHandler_Cycles_Synthetic_SearchTypeCov exercises the search type path.
func TestHandler_Cycles_Synthetic_SearchTypeCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()
	s.CreateCycle("search", now.Add(-5*time.Hour), now)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=search", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Synthetic_ToolcallTypeCov exercises the toolcall type path with data.
func TestHandler_Cycles_Synthetic_ToolcallTypeCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()
	s.CreateCycle("toolcall", now.Add(-5*time.Hour), now)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=toolcall", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_SyntheticWithStore exercises cycleOverviewSynthetic happy path.
func TestHandler_CycleOverview_SyntheticWithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=synthetic&groupBy=subscription", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "synthetic" {
		t.Errorf("expected provider synthetic, got %v", resp["provider"])
	}
}

// TestHandler_CycleOverview_SyntheticNilStore exercises nil store branch.
func TestHandler_CycleOverview_SyntheticNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_CyclesSynthetic_WithActiveCycle(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	renewsAt := now.Add(24 * time.Hour)
	s.CreateCycle("subscription", now.Add(-1*time.Hour), renewsAt)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}

	var response []interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("json parse: %v", err)
	}
	if len(response) == 0 {
		t.Error("expected at least one cycle in response")
	}
}

func TestHandler_CyclesSynthetic_SearchType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=search", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_CyclesSynthetic_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_CycleOverviewSynthetic_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.cycleOverviewSynthetic(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}

func TestHandler_CyclesSynthetic_StoreQueryError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=synthetic&type=subscription", nil)
	rr := httptest.NewRecorder()
	h.cyclesSynthetic(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
