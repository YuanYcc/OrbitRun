package web

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_LoggingHistory_CopilotReturnsSnapshots(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	base := time.Now().UTC().Add(-5 * time.Minute)
	for i, remaining := range []int{90, 70, 40} {
		snap := &api.CopilotSnapshot{
			CapturedAt:  base.Add(time.Duration(i) * time.Minute),
			CopilotPlan: "individual_pro",
			RawJSON:     "{}",
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 100, Remaining: remaining, PercentRemaining: float64(remaining), Unlimited: false},
				{Name: "chat", Entitlement: 0, Remaining: 0, PercentRemaining: 100, Unlimited: true},
				{Name: "completions", Entitlement: 0, Remaining: 0, PercentRemaining: 100, Unlimited: true},
			},
		}
		if _, err := s.InsertCopilotSnapshot(snap); err != nil {
			t.Fatalf("InsertCopilotSnapshot[%d]: %v", i, err)
		}
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAll())
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=copilot&limit=2", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["provider"] != "copilot" {
		t.Fatalf("expected provider copilot, got %v", response["provider"])
	}

	quotaNames := response["quotaNames"].([]interface{})
	expectedQuotaNames := []string{"premium_interactions", "chat", "completions"}
	if len(quotaNames) != len(expectedQuotaNames) {
		t.Fatalf("expected %d quota names, got %d", len(expectedQuotaNames), len(quotaNames))
	}
	for i, expected := range expectedQuotaNames {
		if quotaNames[i].(string) != expected {
			t.Fatalf("quotaNames[%d]=%s, want %s", i, quotaNames[i].(string), expected)
		}
	}

	logs := response["logs"].([]interface{})
	if len(logs) != 2 {
		t.Fatalf("expected 2 logs, got %d", len(logs))
	}

	newest := logs[0].(map[string]interface{})
	older := logs[1].(map[string]interface{})
	newestTime, _ := time.Parse(time.RFC3339, newest["capturedAt"].(string))
	olderTime, _ := time.Parse(time.RFC3339, older["capturedAt"].(string))
	if !newestTime.After(olderTime) {
		t.Fatalf("expected newest-first order, got %s then %s", newestTime, olderTime)
	}

	olderPremium := older["crossQuotas"].([]interface{})[0].(map[string]interface{})
	if olderPremium["delta"].(float64) != 0 {
		t.Fatalf("expected older delta 0, got %.2f", olderPremium["delta"].(float64))
	}

	newestPremium := newest["crossQuotas"].([]interface{})[0].(map[string]interface{})
	expectedDelta := 30.0 // used 60 - used 30
	if math.Abs(newestPremium["delta"].(float64)-expectedDelta) > 0.001 {
		t.Fatalf("expected delta %.2f, got %.2f", expectedDelta, newestPremium["delta"].(float64))
	}
}

func TestHandler_LoggingHistory_Copilot(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=copilot&range=7d", nil)
	w := httptest.NewRecorder()

	h.LoggingHistory(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// TestHandler_LoggingHistory_Copilot_Extra returns logging history for copilot.
func TestHandler_LoggingHistory_Copilot_Extra(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_LoggingHistory_Copilot_WithSnapshots exercises the copilot snapshot loop.
func TestHandler_LoggingHistory_Copilot_WithSnapshots(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetDate := time.Now().Add(30 * 24 * time.Hour)
	for i := 0; i < 3; i++ {
		snap := &api.CopilotSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			Quotas: []api.CopilotQuota{
				{Name: "premium_interactions", Entitlement: 300, Remaining: 300 - i*10, PercentRemaining: float64(100 - i*3)},
				{Name: "chat", Entitlement: 1000, Remaining: 1000 - i*50},
			},
			ResetDate: &resetDate,
		}
		s.InsertCopilotSnapshot(snap)
	}

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	logs, ok := response["logs"].([]interface{})
	if !ok {
		t.Fatal("expected logs array")
	}
	if len(logs) == 0 {
		t.Error("expected non-empty logs")
	}
}

// TestHandler_LoggingHistory_Copilot_WithRange exercises the copilot range param.
func TestHandler_LoggingHistory_Copilot_WithRange(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetDate := time.Now().Add(30 * 24 * time.Hour)
	for i := 0; i < 3; i++ {
		snap := &api.CopilotSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			Quotas:     []api.CopilotQuota{{Name: "premium_interactions", Entitlement: 300, Remaining: 200 - i*10}},
			ResetDate:  &resetDate,
		}
		s.InsertCopilotSnapshot(snap)
	}

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging?provider=copilot&range=7&limit=100", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["logs"]; !ok {
		t.Error("expected logs key in response")
	}
}

// TestHandler_LoggingHistory_CopilotWithData exercises loggingHistoryCopilot with snapshots.
func TestHandler_LoggingHistory_CopilotWithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetDate := now.Add(24 * time.Hour)
	s.InsertCopilotSnapshot(&api.CopilotSnapshot{
		CapturedAt: now.Add(-1 * time.Hour),
		Quotas: []api.CopilotQuota{
			{Name: "premium_interactions", Entitlement: 300, Remaining: 200, PercentRemaining: 66.7},
		},
		ResetDate:   &resetDate,
		CopilotPlan: "business",
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=copilot&range=7", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "copilot" {
		t.Errorf("expected provider copilot, got %v", resp["provider"])
	}
}

// TestHandler_LoggingHistory_CopilotNilStore exercises nil store branch.
func TestHandler_LoggingHistory_CopilotNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithCopilot())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_LoggingHistoryCopilot_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.loggingHistoryCopilot(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
