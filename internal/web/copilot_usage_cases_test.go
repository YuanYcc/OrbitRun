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

func TestHandler_Current_Copilot_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if _, ok := response["capturedAt"]; !ok {
		t.Error("expected capturedAt field")
	}
	if _, ok := response["quotas"]; !ok {
		t.Error("expected quotas field")
	}
}

func TestHandler_Current_Copilot_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetDate := time.Now().UTC().Add(24 * time.Hour)
	snapshot := &api.CopilotSnapshot{
		CapturedAt:  time.Now().UTC(),
		CopilotPlan: "copilot_for_business",
		ResetDate:   &resetDate,
		Quotas: []api.CopilotQuota{
			{
				Name:             "premium_interactions",
				Entitlement:      1000,
				Remaining:        750,
				PercentRemaining: 75,
				Unlimited:        false,
			},
		},
	}
	s.InsertCopilotSnapshot(snapshot)

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["copilotPlan"] != "copilot_for_business" {
		t.Errorf("expected copilotPlan copilot_for_business, got %v", response["copilotPlan"])
	}

	quotas, ok := response["quotas"].([]interface{})
	if !ok || len(quotas) == 0 {
		t.Fatal("expected non-empty quotas array")
	}

	q := quotas[0].(map[string]interface{})
	if q["name"] != "premium_interactions" {
		t.Errorf("expected name premium_interactions, got %v", q["name"])
	}
	if _, ok := q["usagePercent"]; !ok {
		t.Error("expected usagePercent field")
	}
	if _, ok := q["status"]; !ok {
		t.Error("expected status field")
	}
	if _, ok := q["timeUntilReset"]; !ok {
		t.Error("expected timeUntilReset field")
	}
}

func TestHandler_History_Copilot_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestHandler_History_Copilot_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	for i := 0; i < 5; i++ {
		snapshot := &api.CopilotSnapshot{
			CapturedAt: time.Now().UTC().Add(-time.Duration(i) * time.Minute),
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 1000, Remaining: 1000 - i*50, PercentRemaining: float64(100 - i*5)},
			},
		}
		s.InsertCopilotSnapshot(snapshot)
	}

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=copilot&range=1h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if len(response) == 0 {
		t.Error("expected non-empty history response")
	}
}

func TestHandler_Summary_Copilot_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)
	// Should be empty map when no data
	if len(response) != 0 {
		t.Errorf("expected empty response, got %v", response)
	}
}

func TestHandler_History_Copilot_InvalidRange(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=copilot&range=invalid", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

func TestHandler_Summary_Copilot_WithTrackerData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetDate := time.Now().UTC().Add(24 * time.Hour)
	snapshot := &api.CopilotSnapshot{
		CapturedAt:  time.Now().UTC(),
		CopilotPlan: "copilot_for_business",
		ResetDate:   &resetDate,
		Quotas: []api.CopilotQuota{
			{Name: "premium_interactions", Entitlement: 1000, Remaining: 750, PercentRemaining: 75},
		},
	}
	s.InsertCopilotSnapshot(snapshot)

	cfg := createTestConfigWithCopilot()
	ctr := tracker.NewCopilotTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetCopilotTracker(ctr)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestBuildCopilotSummaryResponse(t *testing.T) {
	t.Parallel()
	resetDate := time.Now().UTC().Add(24 * time.Hour)
	summary := &tracker.CopilotSummary{
		QuotaName:        "premium_interactions",
		Entitlement:      1000,
		CurrentRemaining: 750,
		CurrentUsed:      250,
		UsagePercent:     25.0,
		Unlimited:        false,
		ResetDate:        &resetDate,
		TimeUntilReset:   24 * time.Hour,
		CurrentRate:      10.5,
		ProjectedUsage:   500,
		CompletedCycles:  3,
		AvgPerCycle:      300.0,
		PeakCycle:        450,
		TotalTracked:     900,
		TrackingSince:    time.Now().UTC().Add(-72 * time.Hour),
	}

	result := buildCopilotSummaryResponse(summary)

	if result["quotaName"] != "premium_interactions" {
		t.Errorf("expected quotaName premium_interactions, got %v", result["quotaName"])
	}
	if result["resetDate"] == nil {
		t.Error("expected resetDate to be set")
	}
	if result["trackingSince"] == nil {
		t.Error("expected trackingSince to be set")
	}
	if result["timeUntilReset"] == nil {
		t.Error("expected timeUntilReset to be set")
	}
}

func TestBuildCopilotSummaryResponse_NoResetDate(t *testing.T) {
	t.Parallel()
	summary := &tracker.CopilotSummary{
		QuotaName: "test",
	}
	result := buildCopilotSummaryResponse(summary)
	if _, ok := result["resetDate"]; ok {
		t.Error("expected no resetDate when nil")
	}
	if result["trackingSince"] != nil {
		t.Error("expected nil trackingSince for zero time")
	}
}

// TestHandler_Summary_WithCopilotProvider returns summary for copilot.
func TestHandler_Summary_WithCopilotProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_History_Copilot_EmptyDB returns empty array.
func TestHandler_History_Copilot_EmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=copilot&range=6h", nil)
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

// TestHandler_Current_Copilot_WithEmptyDB returns empty quotas.
func TestHandler_Current_Copilot_WithEmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=copilot", nil)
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
}

// TestHandler_History_Copilot_WithData2 exercises the copilot history path (second variant).
func TestHandler_History_Copilot_WithData2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetDate := time.Now().Add(30 * 24 * time.Hour)
	for i := 0; i < 5; i++ {
		snap := &api.CopilotSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 300, Remaining: 300 - i*10},
			},
			ResetDate: &resetDate,
		}
		s.InsertCopilotSnapshot(snap)
	}

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Summary_Copilot_WithStore exercises the copilot summary path.
func TestHandler_Summary_Copilot_WithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_History_Both_WithCodexAndCopilot exercises historyBoth codex+copilot branches.
func TestHandler_History_Both_WithCodexAndCopilot(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Insert codex snapshot
	resetsAt := time.Now().Add(5 * time.Hour)
	s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: time.Now().UTC(),
		PlanType:   "pro",
		Quotas:     []api.CodexQuota{{Name: "five_hour", Utilization: 30, ResetsAt: &resetsAt}},
	})

	// Insert copilot snapshot
	resetDate := time.Now().Add(30 * 24 * time.Hour)
	s.InsertCopilotSnapshot(&api.CopilotSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas:     []api.CopilotQuota{{Name: "premium_interactions", Entitlement: 300, Remaining: 200}},
		ResetDate:  &resetDate,
	})

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=both&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["codex"]; !ok {
		t.Error("expected codex key in all-providers history response")
	}
}

// TestHandler_Summary_Both_WithCodexAndCopilot exercises summaryBoth with codex/copilot.
func TestHandler_Summary_Both_WithCodexAndCopilot(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["codex"]; !ok {
		t.Error("expected codex key in summaryBoth all-providers response")
	}
}

// TestHandler_History_Copilot_WithDataCov exercises historyCopilot with snapshots.
func TestHandler_History_Copilot_WithDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetDate := now.Add(24 * time.Hour)

	for i := 0; i < 5; i++ {
		s.InsertCopilotSnapshot(&api.CopilotSnapshot{
			CapturedAt: now.Add(-time.Duration(5-i) * time.Hour),
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 300, Remaining: 300 - i*50, PercentRemaining: float64(100 - i*17)},
			},
			ResetDate:   &resetDate,
			CopilotPlan: "business",
		})
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=copilot&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp []interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if len(resp) < 1 {
		t.Error("expected at least one history entry")
	}
}

// TestHandler_History_Copilot_NilStoreCov exercises nil store branch.
func TestHandler_History_Copilot_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=copilot&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Current_Copilot_WithSnapshotDataCov exercises buildCopilotCurrent
// with a snapshot containing quotas, reset date, and plan.
func TestHandler_Current_Copilot_WithSnapshotDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetDate := now.Add(24 * time.Hour)

	s.InsertCopilotSnapshot(&api.CopilotSnapshot{
		CapturedAt: now,
		Quotas: []api.CopilotQuota{
			{Name: "premium_interactions", Entitlement: 300, Remaining: 200, PercentRemaining: 66.7},
			{Name: "chat", Entitlement: 0, Remaining: 0, PercentRemaining: 0, Unlimited: true},
		},
		ResetDate:   &resetDate,
		CopilotPlan: "business",
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)

	quotas, ok := resp["quotas"].([]interface{})
	if !ok || len(quotas) < 1 {
		t.Error("expected non-empty quotas")
	}
}

// TestHandler_Current_Copilot_NilStoreCov exercises nil store in buildCopilotCurrent.
func TestHandler_Current_Copilot_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Current_Copilot_WithUnlimitedQuota exercises buildCopilotCurrent
// with an unlimited quota that hits different branches.
func TestHandler_Current_Copilot_WithUnlimitedQuota(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetDate := now.Add(24 * time.Hour)

	s.InsertCopilotSnapshot(&api.CopilotSnapshot{
		CapturedAt: now,
		Quotas: []api.CopilotQuota{
			{Name: "premium_interactions", Entitlement: 300, Remaining: 200, PercentRemaining: 66.7},
			{Name: "chat", Entitlement: 0, Remaining: 0, PercentRemaining: 0, Unlimited: true},
			{Name: "completions", Entitlement: 0, Remaining: 0, PercentRemaining: 0, Unlimited: true},
		},
		ResetDate:   &resetDate,
		CopilotPlan: "business",
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	quotas, ok := resp["quotas"].([]interface{})
	if !ok || len(quotas) < 3 {
		t.Errorf("expected at least 3 quotas, got %d", len(quotas))
	}
}

func TestHandler_HistoryCopilot_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=copilot&range=6h", nil)
	rr := httptest.NewRecorder()
	h.historyCopilot(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
