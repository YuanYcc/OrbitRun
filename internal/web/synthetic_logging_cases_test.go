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

func TestHandler_LoggingHistory_SyntheticReturnsSnapshots(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	base := time.Now().UTC().Add(-5 * time.Minute)
	for i, sub := range []float64{10, 25, 40} {
		snap := &api.Snapshot{
			CapturedAt: base.Add(time.Duration(i) * time.Minute),
			Sub:        api.QuotaInfo{Limit: 100, Requests: sub, RenewsAt: base.Add(5 * time.Hour)},
			Search:     api.QuotaInfo{Limit: 50, Requests: float64(5 + i), RenewsAt: base.Add(time.Hour)},
			ToolCall:   api.QuotaInfo{Limit: 200, Requests: float64(20 + i), RenewsAt: base.Add(3 * time.Hour)},
		}
		if _, err := s.InsertSnapshot(snap); err != nil {
			t.Fatalf("InsertSnapshot[%d]: %v", i, err)
		}
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=synthetic&limit=2", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["provider"] != "synthetic" {
		t.Fatalf("expected provider synthetic, got %v", response["provider"])
	}

	quotaNames := response["quotaNames"].([]interface{})
	expectedQuotaNames := []string{"subscription", "search", "toolcall"}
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

	newestCQ := newest["crossQuotas"].([]interface{})
	olderCQ := older["crossQuotas"].([]interface{})
	if len(newestCQ) == 0 || len(olderCQ) == 0 {
		t.Fatal("expected crossQuotas in logs")
	}

	olderSub := olderCQ[0].(map[string]interface{})
	if olderSub["name"].(string) != "subscription" {
		t.Fatalf("expected first quota subscription, got %s", olderSub["name"].(string))
	}
	if olderSub["delta"].(float64) != 0 {
		t.Fatalf("expected older delta 0, got %.2f", olderSub["delta"].(float64))
	}

	newestSub := newestCQ[0].(map[string]interface{})
	expectedDelta := 15.0 // 40% - 25%
	if math.Abs(newestSub["delta"].(float64)-expectedDelta) > 0.001 {
		t.Fatalf("expected newest delta %.2f, got %.2f", expectedDelta, newestSub["delta"].(float64))
	}
}

// TestHandler_LoggingHistory_Synthetic returns logging history for synthetic.
func TestHandler_LoggingHistory_Synthetic(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	snapshot := &api.Snapshot{
		CapturedAt: time.Now().UTC().Add(-30 * time.Minute),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 200},
		Search:     api.QuotaInfo{Limit: 250, Requests: 20},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 1000},
	}
	s.InsertSnapshot(snapshot)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=synthetic&range=7", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["provider"] != "synthetic" {
		t.Errorf("expected provider synthetic, got %v", response["provider"])
	}
}

// TestHandler_LoggingHistory_NilStoreSynthetic returns empty logs.
func TestHandler_LoggingHistory_NilStoreSynthetic(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_LoggingHistory_Synthetic_WithData exercises the snapshot loop.
func TestHandler_LoggingHistory_Synthetic_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	for i := 0; i < 3; i++ {
		snapshot := &api.Snapshot{
			CapturedAt: time.Now().UTC().Add(-time.Duration(i) * 10 * time.Minute),
			Sub:        api.QuotaInfo{Limit: 1350, Requests: float64(i * 100)},
			Search:     api.QuotaInfo{Limit: 250, Requests: float64(i * 10)},
			ToolCall:   api.QuotaInfo{Limit: 16200, Requests: float64(i * 500)},
		}
		s.InsertSnapshot(snapshot)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=synthetic&range=1", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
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

// TestHandler_LoggingHistory_SyntheticWithData exercises loggingHistorySynthetic with snapshots.
func TestHandler_LoggingHistory_SyntheticWithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: now.Add(-1 * time.Hour),
		Sub:        api.QuotaInfo{Requests: 50, Limit: 500},
		Search:     api.QuotaInfo{Requests: 10, Limit: 50},
		ToolCall:   api.QuotaInfo{Requests: 100, Limit: 2000},
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=synthetic&range=7", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "synthetic" {
		t.Errorf("expected provider synthetic, got %v", resp["provider"])
	}
	logs, ok := resp["logs"].([]interface{})
	if !ok || len(logs) == 0 {
		t.Error("expected non-empty logs array")
	}
}

// TestHandler_LoggingHistory_SyntheticNilStore exercises nil store branch.
func TestHandler_LoggingHistory_SyntheticNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_LoggingHistorySynthetic_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.loggingHistorySynthetic(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
