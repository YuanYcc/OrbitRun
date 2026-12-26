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

func TestHandler_Cycles_WithCodexProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC().Add(-5 * time.Hour)
	resetsAt := now.Add(5 * time.Hour)
	tkr := tracker.NewCodexTracker(s, nil)
	for i, util := range []float64{10.0, 30.0, 55.0} {
		snap := &api.CodexSnapshot{
			CapturedAt: now.Add(time.Duration(i) * time.Minute),
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: util, ResetsAt: &resetsAt},
			},
			RawJSON: `{"ok":true}`,
		}
		if _, err := s.InsertCodexSnapshot(snap); err != nil {
			t.Fatalf("failed to insert codex snapshot: %v", err)
		}
		if err := tkr.Process(snap); err != nil {
			t.Fatalf("failed to process codex snapshot: %v", err)
		}
	}

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=five_hour", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) != 1 {
		t.Fatalf("expected 1 cycle row, got %d", len(response))
	}
	if response[0]["quotaName"] != "five_hour" {
		t.Errorf("expected quotaName five_hour, got %v", response[0]["quotaName"])
	}
	if _, ok := response[0]["peakUtilization"]; !ok {
		t.Error("expected peakUtilization in codex cycle entry")
	}
}

func TestHandler_Cycles_CodexInvalidType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=invalid", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}
}

func TestHandler_CycleOverview_Codex(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if response["provider"] != "codex" {
		t.Errorf("expected provider codex, got %v", response["provider"])
	}
	if response["groupBy"] != "five_hour" {
		t.Errorf("expected default groupBy five_hour, got %v", response["groupBy"])
	}
}

func TestHandler_CycleOverview_BothCodexRespectsGroupByFallback(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=both&groupBy=seven_day", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	codexRaw, ok := response["codex"]
	if !ok {
		t.Fatal("expected codex field in both cycle overview response")
	}
	codex, ok := codexRaw.(map[string]interface{})
	if !ok {
		t.Fatalf("expected codex overview to be object, got %T", codexRaw)
	}
	if codex["groupBy"] != "seven_day" {
		t.Fatalf("expected codex groupBy seven_day from generic groupBy fallback, got %v", codex["groupBy"])
	}

}

// TestHandler_CycleOverview_Codex_NilStore returns empty cycles.
func TestHandler_CycleOverview_Codex_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithCodex()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=codex", nil)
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

// TestHandler_CycleOverview_Codex_WithStore exercises codex path with data.
func TestHandler_CycleOverview_Codex_WithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["provider"] != "codex" {
		t.Errorf("expected provider codex, got %v", response["provider"])
	}
	// Without data, fall back to default quota names
	quotaNames, ok := response["quotaNames"].([]interface{})
	if !ok {
		t.Fatal("expected quotaNames array")
	}
	if len(quotaNames) == 0 {
		t.Error("expected non-empty quotaNames defaults")
	}
}

// TestHandler_Cycles_Codex_EmptyDB returns empty array for valid type.
func TestHandler_Cycles_Codex_EmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=five_hour", nil)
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

// TestHandler_Cycles_Codex_AllValidTypes exercises all valid quota types.
func TestHandler_Cycles_Codex_AllValidTypes(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	for _, qt := range []string{"five_hour", "seven_day", "code_review"} {
		t.Run(qt, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type="+qt, nil)
			rr := httptest.NewRecorder()
			h.Cycles(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("type %s: expected status 200, got %d", qt, rr.Code)
			}
		})
	}
}

// TestHandler_Cycles_Codex_InvalidType returns 400.
func TestHandler_Cycles_Codex_InvalidType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=invalid", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Codex_DefaultType uses five_hour when no type given.
func TestHandler_Cycles_Codex_DefaultType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200 with default type, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_Codex_WithGroupBy exercises non-default groupBy.
func TestHandler_CycleOverview_Codex_WithGroupBy(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=codex&groupBy=seven_day", nil)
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
}

// TestHandler_Cycles_Codex_WithValidType covers the codex cycle path.
func TestHandler_Cycles_Codex_WithValidType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	for _, qtype := range []string{"five_hour", "seven_day", "code_review"} {
		req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type="+qtype, nil)
		rr := httptest.NewRecorder()
		h.Cycles(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("type=%s: expected 200, got %d", qtype, rr.Code)
		}
	}
}

// TestHandler_Cycles_Codex_InvalidType2 covers the 400 for invalid codex type (second variant).
func TestHandler_Cycles_Codex_InvalidType2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=invalid", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_Codex_WithStore2 tests the codex overview path (second variant).
func TestHandler_CycleOverview_Codex_WithStore2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if response["provider"] != "codex" {
		t.Errorf("expected provider=codex, got %v", response["provider"])
	}
}

// TestHandler_CycleOverview_Codex_WithGroupBy2 exercises the codex groupBy path (second variant).
func TestHandler_CycleOverview_Codex_WithGroupBy2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=codex&groupBy=seven_day", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Codex_WithActiveCycle covers the active cycle branch.
func TestHandler_Cycles_Codex_WithActiveCycle(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Create an active (unclosed) codex cycle
	cycleStart := time.Now().Add(-2 * time.Hour)
	resetsAt := time.Now().Add(3 * time.Hour)
	id, err := s.CreateCodexCycle(store.DefaultCodexAccountID, "five_hour", cycleStart, &resetsAt)
	if err != nil || id == 0 {
		t.Fatalf("failed to create codex cycle: %v", err)
	}

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=five_hour", nil)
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

// TestHandler_Cycles_Codex_WithHistory covers the completed cycle history loop.
func TestHandler_Cycles_Codex_WithHistory(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Create and close a codex cycle
	cycleStart := time.Now().Add(-10 * time.Hour)
	resetsAt := time.Now().Add(-1 * time.Hour)
	id, err := s.CreateCodexCycle(store.DefaultCodexAccountID, "seven_day", cycleStart, &resetsAt)
	if err != nil || id == 0 {
		t.Fatalf("failed to create codex cycle: %v", err)
	}
	cycleEnd := time.Now().Add(-1 * time.Hour)
	if err := s.CloseCodexCycle(store.DefaultCodexAccountID, "seven_day", cycleEnd, 65.0, 60.0); err != nil {
		t.Fatalf("failed to close codex cycle: %v", err)
	}

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=seven_day", nil)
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

// TestHandler_Cycles_Codex_CodeReviewType covers the code_review type.
func TestHandler_Cycles_Codex_CodeReviewType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=code_review", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

//    (covers the data query path - already tested but at 65%)

// TestHandler_CycleOverview_Codex_WithLimit exercises the limit parameter.
func TestHandler_CycleOverview_Codex_WithLimit(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=codex&groupBy=code_review&limit=5", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_CycleOverview_CodexWithStore exercises cycleOverviewCodex happy path.
func TestHandler_CycleOverview_CodexWithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=codex&groupBy=five_hour", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "codex" {
		t.Errorf("expected provider codex, got %v", resp["provider"])
	}
}

// TestHandler_CycleOverview_CodexNilStore exercises nil store branch.
func TestHandler_CycleOverview_CodexNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Codex_WithDataCov exercises cyclesCodex with active and historical data.
func TestHandler_Cycles_Codex_WithDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)

	// Create closed + active cycles
	s.CreateCodexCycle(store.DefaultCodexAccountID, "five_hour", now.Add(-6*time.Hour), &resetsAt)
	s.CloseCodexCycle(store.DefaultCodexAccountID, "five_hour", now.Add(-1*time.Hour), 70, 50)
	s.CreateCodexCycle(store.DefaultCodexAccountID, "five_hour", now, &resetsAt)

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=five_hour", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp []interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if len(resp) < 1 {
		t.Error("expected at least 1 cycle in response")
	}
}

// TestHandler_Cycles_Codex_NilStoreCov exercises nil store branch.
func TestHandler_Cycles_Codex_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=five_hour", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Codex_InvalidType exercises invalid type validation.
func TestHandler_Cycles_Codex_InvalidTypeCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=invalid", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestHandler_CycleOverviewCodex_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.cycleOverviewCodex(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}

func TestHandler_CyclesCodex_StoreQueryError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=codex&type=five_hour", nil)
	rr := httptest.NewRecorder()
	h.cyclesCodex(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
