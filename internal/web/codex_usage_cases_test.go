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

func TestHandler_Current_WithCodexProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	capturedAt := time.Now().UTC()
	resetsAt := capturedAt.Add(5 * time.Hour)
	snapshot := &api.CodexSnapshot{
		CapturedAt: capturedAt,
		PlanType:   "plus",
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 42.5, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 18.0, ResetsAt: &resetsAt},
			{Name: "code_review", Utilization: 35.0, ResetsAt: &resetsAt},
		},
		RawJSON: `{"plan_type":"plus"}`,
	}
	if _, err := s.InsertCodexSnapshot(snapshot); err != nil {
		t.Fatalf("failed to insert codex snapshot: %v", err)
	}

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["planType"] != "plus" {
		t.Errorf("expected planType plus, got %v", response["planType"])
	}

	quotas, ok := response["quotas"].([]interface{})
	if !ok {
		t.Fatal("expected quotas array")
	}
	if len(quotas) != 3 {
		t.Fatalf("expected 3 codex quotas, got %d", len(quotas))
	}

	q0, ok := quotas[0].(map[string]interface{})
	if !ok {
		t.Fatal("expected first quota to be a map")
	}
	if q0["displayName"] != "5-Hour Limit" {
		t.Errorf("expected 5-Hour Limit displayName, got %v", q0["displayName"])
	}

	foundCodeReview := false
	for _, raw := range quotas {
		q, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		if q["name"] != "code_review" {
			continue
		}
		foundCodeReview = true
		if q["displayName"] != "Review Requests" {
			t.Errorf("expected code_review displayName Review Requests, got %v", q["displayName"])
		}
		if q["cardLabel"] != "Remaining" {
			t.Errorf("expected code_review cardLabel Remaining, got %v", q["cardLabel"])
		}
		cardPercent, ok := q["cardPercent"].(float64)
		if !ok || cardPercent != 65.0 {
			t.Errorf("expected code_review cardPercent 65.0, got %v", q["cardPercent"])
		}
		if q["status"] != "healthy" {
			t.Errorf("expected code_review status healthy, got %v", q["status"])
		}
	}
	if !foundCodeReview {
		t.Error("expected code_review quota in codex response")
	}
}

func TestHandler_History_WithCodexProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	capturedAt := time.Now().UTC()
	snap := &api.CodexSnapshot{
		CapturedAt: capturedAt,
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 22.0},
			{Name: "seven_day", Utilization: 11.5},
			{Name: "code_review", Utilization: 7.0},
		},
		RawJSON: `{"ok":true}`,
	}
	if _, err := s.InsertCodexSnapshot(snap); err != nil {
		t.Fatalf("failed to insert codex snapshot: %v", err)
	}

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=codex&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) != 1 {
		t.Fatalf("expected 1 history entry, got %d", len(response))
	}
	if _, ok := response[0]["capturedAt"]; !ok {
		t.Error("expected capturedAt in codex history entry")
	}
	if _, ok := response[0]["five_hour"]; !ok {
		t.Error("expected five_hour value in codex history entry")
	}
	if _, ok := response[0]["code_review"]; !ok {
		t.Error("expected code_review value in codex history entry")
	}
}

func TestHandler_Summary_WithCodexProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(4 * time.Hour)
	tkr := tracker.NewCodexTracker(s, nil)
	for i, util := range []float64{20.0, 40.0} {
		snap := &api.CodexSnapshot{
			CapturedAt: now.Add(time.Duration(i) * time.Minute),
			Quotas:     []api.CodexQuota{{Name: "five_hour", Utilization: util, ResetsAt: &resetsAt}},
			RawJSON:    `{"ok":true}`,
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
	h.SetCodexTracker(tkr)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["five_hour"]; !ok {
		t.Error("expected five_hour summary")
	}
}

func TestHandler_Current_BothIncludesCodex(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	snap := &api.CodexSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas:     []api.CodexQuota{{Name: "five_hour", Utilization: 25.0}},
		RawJSON:    `{"ok":true}`,
	}
	if _, err := s.InsertCodexSnapshot(snap); err != nil {
		t.Fatalf("failed to insert codex snapshot: %v", err)
	}

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["codex"]; !ok {
		t.Error("expected codex field in both response")
	}
}

func TestBuildCodexCurrent_ProUsageNoteKeepsAPIReportedUtilization(t *testing.T) {
	t.Parallel()
	s, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer s.Close()

	if _, err := s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: time.Now().UTC(),
		PlanType:   "pro",
		Quotas:     []api.CodexQuota{{Name: "seven_day", Utilization: 87}},
	}); err != nil {
		t.Fatalf("InsertCodexSnapshot: %v", err)
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())
	response := h.buildCodexCurrent(DefaultCodexAccountID)
	if got := response["planLabel"]; got != "Pro (More)" {
		t.Fatalf("planLabel = %v, want Pro (More)", got)
	}
	if got := response["usageSourceNote"]; got != codexProUsageSourceNote {
		t.Fatalf("usageSourceNote = %v, want %q", got, codexProUsageSourceNote)
	}

	quotas, ok := response["quotas"].([]map[string]interface{})
	if !ok || len(quotas) != 1 {
		t.Fatalf("quotas = %#v, want one quota", response["quotas"])
	}
	if got := quotas[0]["utilization"]; got != float64(87) {
		t.Fatalf("utilization = %v, want API-reported 87", got)
	}
}

// TestHandler_History_Codex_EmptyDB returns empty array.
func TestHandler_History_Codex_EmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=codex&range=6h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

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

// TestHandler_History_Codex_NilStore returns empty array.
func TestHandler_History_Codex_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithCodex()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=codex&range=6h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_History_Codex_InvalidRange returns 400.
func TestHandler_History_Codex_InvalidRange(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=codex&range=bad", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

// TestHandler_Summary_WithCodexProvider_Extra returns summary for codex with empty DB.
func TestHandler_Summary_WithCodexProvider_Extra(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Current_Codex_WithEmptyDB returns empty response.
func TestHandler_Current_Codex_WithEmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_History_Codex_WithData exercises the codex history path with data.
func TestHandler_History_Codex_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	for i := 0; i < 5; i++ {
		snap := &api.CodexSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			PlanType:   "pro",
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: float64(i) * 15},
			},
		}
		s.InsertCodexSnapshot(snap)
	}

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Summary_Codex_WithStore exercises the codex summary path.
func TestHandler_Summary_Codex_WithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Current_Codex_WithData exercises buildCodexCurrent with data.
func TestHandler_Current_Codex_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)
	snap := &api.CodexSnapshot{
		CapturedAt: time.Now().UTC(),
		PlanType:   "pro",
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 45.0, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 10.0},
		},
	}
	s.InsertCodexSnapshot(snap)

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["quotas"]; !ok {
		t.Error("expected quotas field in Codex current response")
	}
}

// TestHandler_Current_Codex_WithSnapshotData exercises buildCodexCurrent
// with a snapshot containing quotas and credits.
func TestHandler_Current_Codex_WithSnapshotData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)
	balance := 42.5

	s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: now,
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 30.0, ResetsAt: &resetsAt, Status: "normal"},
			{Name: "seven_day", Utilization: 15.0, Status: "normal"},
			{Name: "code_review", Utilization: 40.0, Status: "normal"},
		},
		PlanType:       "pro",
		CreditsBalance: &balance,
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)

	if resp["planType"] != "pro" {
		t.Errorf("expected planType pro, got %v", resp["planType"])
	}
	if resp["creditsBalance"] != 42.5 {
		t.Errorf("expected creditsBalance 42.5, got %v", resp["creditsBalance"])
	}
	quotas, ok := resp["quotas"].([]interface{})
	if !ok || len(quotas) < 3 {
		t.Errorf("expected at least 3 quotas, got %d", len(quotas))
	}
}

// TestHandler_Current_Codex_NilStoreCov exercises nil store branch.
func TestHandler_Current_Codex_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_History_Codex_WithDataCov exercises historyCodex with snapshot data.
func TestHandler_History_Codex_WithDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	for i := 0; i < 3; i++ {
		s.InsertCodexSnapshot(&api.CodexSnapshot{
			CapturedAt: now.Add(-time.Duration(3-i) * time.Hour),
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: float64(20 + i*15)},
			},
			PlanType: "pro",
		})
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=codex&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_History_Codex_NilStoreCov exercises nil store branch.
func TestHandler_History_Codex_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=codex&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_HistoryCodex_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=codex&range=6h", nil)
	rr := httptest.NewRecorder()
	h.historyCodex(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}

func TestHandler_BuildCodexCurrent_UsageMode(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)
	snap := &api.CodexSnapshot{
		CapturedAt: time.Now().UTC(),
		PlanType:   "pro",
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 45.0, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 10.0},
		},
	}
	s.InsertCodexSnapshot(snap)

	cfg := createTestConfigWithCodex()
	cfg.CodexShowAvailable = "usage"
	h := NewHandler(s, nil, nil, nil, cfg)

	result := h.buildCodexCurrent(0)
	quotas, ok := result["quotas"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected quotas array, got %T", result["quotas"])
	}

	for _, q := range quotas {
		name := q["name"].(string)
		if name == "five_hour" || name == "seven_day" {
			// In usage mode, five_hour and seven_day should NOT have cardPercent
			if _, hasCard := q["cardPercent"]; hasCard {
				t.Errorf("quota %q should NOT have cardPercent in usage mode", name)
			}
		}
	}
}

func TestHandler_BuildCodexCurrent_AvailableMode(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)
	snap := &api.CodexSnapshot{
		CapturedAt: time.Now().UTC(),
		PlanType:   "pro",
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 45.0, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 10.0},
		},
	}
	s.InsertCodexSnapshot(snap)

	cfg := createTestConfigWithCodex()
	cfg.CodexShowAvailable = "available"
	h := NewHandler(s, nil, nil, nil, cfg)

	result := h.buildCodexCurrent(0)
	quotas, ok := result["quotas"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected quotas array, got %T", result["quotas"])
	}

	for _, q := range quotas {
		name := q["name"].(string)
		if name == "five_hour" {
			cardPercent, hasCard := q["cardPercent"].(float64)
			if !hasCard {
				t.Fatal("five_hour should have cardPercent in available mode")
			}
			// 100 - 45 = 55
			if cardPercent != 55.0 {
				t.Errorf("five_hour cardPercent = %f, want 55.0", cardPercent)
			}
			cardLabel, _ := q["cardLabel"].(string)
			if cardLabel != "Remaining" {
				t.Errorf("five_hour cardLabel = %q, want %q", cardLabel, "Remaining")
			}
		}
		if name == "seven_day" {
			cardPercent, hasCard := q["cardPercent"].(float64)
			if !hasCard {
				t.Fatal("seven_day should have cardPercent in available mode")
			}
			// 100 - 10 = 90
			if cardPercent != 90.0 {
				t.Errorf("seven_day cardPercent = %f, want 90.0", cardPercent)
			}
		}
	}
}

func TestHandler_BuildCodexCurrent_AvailableMode_ClampsNegative(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	snap := &api.CodexSnapshot{
		CapturedAt: time.Now().UTC(),
		PlanType:   "pro",
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 120.0}, // over 100%
		},
	}
	s.InsertCodexSnapshot(snap)

	cfg := createTestConfigWithCodex()
	cfg.CodexShowAvailable = "available"
	h := NewHandler(s, nil, nil, nil, cfg)

	result := h.buildCodexCurrent(0)
	quotas, ok := result["quotas"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected quotas array, got %T", result["quotas"])
	}

	for _, q := range quotas {
		if q["name"] == "five_hour" {
			cardPercent := q["cardPercent"].(float64)
			if cardPercent < 0 {
				t.Errorf("cardPercent should be clamped to 0, got %f", cardPercent)
			}
		}
	}
}

func TestHandler_BuildCodexCurrent_CodeReviewAlwaysRemaining(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	snap := &api.CodexSnapshot{
		CapturedAt: time.Now().UTC(),
		PlanType:   "pro",
		Quotas: []api.CodexQuota{
			{Name: "code_review", Utilization: 30.0},
		},
	}
	s.InsertCodexSnapshot(snap)

	// In "usage" mode, code_review should still show remaining
	cfg := createTestConfigWithCodex()
	cfg.CodexShowAvailable = "usage"
	h := NewHandler(s, nil, nil, nil, cfg)

	result := h.buildCodexCurrent(0)
	quotas, ok := result["quotas"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected quotas array, got %T", result["quotas"])
	}

	for _, q := range quotas {
		if q["name"] == "code_review" {
			cardPercent, hasCard := q["cardPercent"].(float64)
			if !hasCard {
				t.Fatal("code_review should ALWAYS have cardPercent regardless of display mode")
			}
			// 100 - 30 = 70
			if cardPercent != 70.0 {
				t.Errorf("code_review cardPercent = %f, want 70.0", cardPercent)
			}
			cardLabel, _ := q["cardLabel"].(string)
			if cardLabel != "Remaining" {
				t.Errorf("code_review cardLabel = %q, want %q", cardLabel, "Remaining")
			}
		}
	}
}
