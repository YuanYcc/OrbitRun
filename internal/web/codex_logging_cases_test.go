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

func TestHandler_LoggingHistory_CodexReturnsSnapshots(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	base := time.Now().UTC().Add(-5 * time.Minute)
	for i, util := range []float64{10, 25, 45} {
		snap := &api.CodexSnapshot{
			CapturedAt: base.Add(time.Duration(i) * time.Minute),
			PlanType:   "pro",
			RawJSON:    "{}",
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: util},
				{Name: "seven_day", Utilization: 5 + float64(i)},
				{Name: "code_review", Utilization: 2 + float64(i)},
			},
		}
		if _, err := s.InsertCodexSnapshot(snap); err != nil {
			t.Fatalf("InsertCodexSnapshot[%d]: %v", i, err)
		}
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=codex&limit=2", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["provider"] != "codex" {
		t.Fatalf("expected provider codex, got %v", response["provider"])
	}

	quotaNames := response["quotaNames"].([]interface{})
	expectedQuotaNames := []string{"five_hour", "seven_day", "code_review"}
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

	olderFiveHour := older["crossQuotas"].([]interface{})[0].(map[string]interface{})
	if olderFiveHour["delta"].(float64) != 0 {
		t.Fatalf("expected older delta 0, got %.2f", olderFiveHour["delta"].(float64))
	}

	newestFiveHour := newest["crossQuotas"].([]interface{})[0].(map[string]interface{})
	expectedDelta := 20.0 // 45 - 25
	if math.Abs(newestFiveHour["delta"].(float64)-expectedDelta) > 0.001 {
		t.Fatalf("expected delta %.2f, got %.2f", expectedDelta, newestFiveHour["delta"].(float64))
	}
}

func TestHandler_LoggingHistory_Codex(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=codex&range=7d", nil)
	w := httptest.NewRecorder()

	h.LoggingHistory(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// TestHandler_LoggingHistory_Codex_Extra returns logging history for codex.
func TestHandler_LoggingHistory_Codex_Extra(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_LoggingHistory_Codex_WithSnapshots exercises the codex snapshot loop.
func TestHandler_LoggingHistory_Codex_WithSnapshots(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)
	for i := 0; i < 3; i++ {
		snap := &api.CodexSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			PlanType:   "pro",
			Quotas: []api.CodexQuota{
				{Name: "five_hour", Utilization: float64(i) * 20, ResetsAt: &resetsAt},
				{Name: "seven_day", Utilization: float64(i) * 5},
			},
		}
		s.InsertCodexSnapshot(snap)
	}

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging?provider=codex", nil)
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

// TestHandler_LoggingHistory_CodexWithData exercises loggingHistoryCodex with snapshots.
func TestHandler_LoggingHistory_CodexWithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetsAt := now.Add(3 * time.Hour)
	s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: now.Add(-1 * time.Hour),
		Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 30.0, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 10.0},
		},
		PlanType: "pro",
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=codex&range=7", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "codex" {
		t.Errorf("expected provider codex, got %v", resp["provider"])
	}
}

// TestHandler_LoggingHistory_CodexNilStore exercises nil store branch.
func TestHandler_LoggingHistory_CodexNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithCodex())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_LoggingHistoryCodex_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.loggingHistoryCodex(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
