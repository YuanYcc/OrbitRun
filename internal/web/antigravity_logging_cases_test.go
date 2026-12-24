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

func TestHandler_LoggingHistory_AntigravityReturnsSnapshots(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	snapshot1 := &api.AntigravitySnapshot{
		CapturedAt: now.Add(-2 * time.Minute),
		Models: []api.AntigravityModelQuota{
			{ModelID: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", Label: "GPT-OSS 120B", RemainingFraction: 0.8, RemainingPercent: 80},
		},
	}
	snapshot2 := &api.AntigravitySnapshot{
		CapturedAt: now.Add(-1 * time.Minute),
		Models: []api.AntigravityModelQuota{
			{ModelID: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", Label: "GPT-OSS 120B", RemainingFraction: 0.7, RemainingPercent: 70},
		},
	}
	if _, err := s.InsertAntigravitySnapshot(snapshot1); err != nil {
		t.Fatalf("failed to insert snapshot1: %v", err)
	}
	if _, err := s.InsertAntigravitySnapshot(snapshot2); err != nil {
		t.Fatalf("failed to insert snapshot2: %v", err)
	}

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["provider"] != "antigravity" {
		t.Fatalf("expected provider 'antigravity', got %v", response["provider"])
	}

	logs, ok := response["logs"].([]interface{})
	if !ok {
		t.Fatalf("expected logs array, got %T", response["logs"])
	}
	if len(logs) != 2 {
		t.Fatalf("expected 2 logging entries, got %d", len(logs))
	}

	// Verify logs are ordered newest first
	log1 := logs[0].(map[string]interface{})
	log2 := logs[1].(map[string]interface{})
	if log1["id"].(float64) < log2["id"].(float64) {
		t.Fatalf("expected logs to be ordered newest first")
	}
}

func TestHandler_LoggingHistory_AntigravityCalculatesDeltas(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	// First snapshot: 80% remaining (20% used)
	snapshot1 := &api.AntigravitySnapshot{
		CapturedAt: now.Add(-2 * time.Minute),
		Models: []api.AntigravityModelQuota{
			{ModelID: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", Label: "GPT-OSS 120B", RemainingFraction: 0.8, RemainingPercent: 80},
		},
	}
	// Second snapshot: 70% remaining (30% used) - delta should be +10%
	snapshot2 := &api.AntigravitySnapshot{
		CapturedAt: now.Add(-1 * time.Minute),
		Models: []api.AntigravityModelQuota{
			{ModelID: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", Label: "GPT-OSS 120B", RemainingFraction: 0.7, RemainingPercent: 70},
		},
	}
	if _, err := s.InsertAntigravitySnapshot(snapshot1); err != nil {
		t.Fatalf("failed to insert snapshot1: %v", err)
	}
	if _, err := s.InsertAntigravitySnapshot(snapshot2); err != nil {
		t.Fatalf("failed to insert snapshot2: %v", err)
	}

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	logs := response["logs"].([]interface{})
	// logs[0] is the newest (snapshot2), logs[1] is older (snapshot1)
	// The delta should show in the second snapshot (snapshot2) relative to first

	// First log (older, snapshot1) should have delta 0 (no previous)
	log1 := logs[1].(map[string]interface{})
	cq1 := log1["crossQuotas"].([]interface{})[0].(map[string]interface{})
	delta1 := cq1["delta"].(float64)
	if delta1 != 0 {
		t.Fatalf("expected first snapshot delta to be 0, got %v", delta1)
	}

	// Second log (newer, snapshot2) should have delta +10 (usage went from 20% to 30%)
	log2 := logs[0].(map[string]interface{})
	cq2 := log2["crossQuotas"].([]interface{})[0].(map[string]interface{})
	delta2 := cq2["delta"].(float64)
	expectedDelta := 10.0 // 30% - 20% = 10%
	if math.Abs(delta2-expectedDelta) > 0.001 {
		t.Fatalf("expected second snapshot delta to be %v, got %v", expectedDelta, delta2)
	}
}

func TestHandler_LoggingHistory_Antigravity(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=antigravity&range=7d", nil)
	w := httptest.NewRecorder()

	h.LoggingHistory(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// TestHandler_LoggingHistory_Antigravity_Extra returns logging history for antigravity.
func TestHandler_LoggingHistory_Antigravity_Extra(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_LoggingHistory_Antigravity_WithSnapshots exercises the antigravity snapshot loop.
func TestHandler_LoggingHistory_Antigravity_WithSnapshots(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	for i := 0; i < 3; i++ {
		snap := &api.AntigravitySnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			Email:      "user@example.com",
			PlanName:   "Pro",
			Models: []api.AntigravityModelQuota{
				{
					ModelID:           "claude-3-opus-20240229",
					Label:             "Claude 3 Opus",
					RemainingFraction: 0.8 - float64(i)*0.1,
					RemainingPercent:  80 - float64(i)*10,
					ResetTime:         &resetTime,
				},
			},
		}
		s.InsertAntigravitySnapshot(snap)
	}

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging?provider=antigravity", nil)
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

// TestHandler_LoggingHistory_AntigravityWithData exercises loggingHistoryAntigravity with snapshots.
func TestHandler_LoggingHistory_AntigravityWithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetTime := now.Add(6 * time.Hour)
	s.InsertAntigravitySnapshot(&api.AntigravitySnapshot{
		CapturedAt: now.Add(-1 * time.Hour),
		Email:      "test@example.com",
		PlanName:   "Pro",
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.8, RemainingPercent: 80, ResetTime: &resetTime},
		},
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=antigravity&range=7", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "antigravity" {
		t.Errorf("expected provider antigravity, got %v", resp["provider"])
	}
}

// TestHandler_LoggingHistory_AntigravityNilStore exercises nil store branch.
func TestHandler_LoggingHistory_AntigravityNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_LoggingHistoryAntigravity_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.loggingHistoryAntigravity(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
