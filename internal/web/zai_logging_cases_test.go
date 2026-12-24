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

func TestHandler_LoggingHistory_ZaiReturnsSnapshots(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	base := time.Now().UTC().Add(-5 * time.Minute)
	for i, pct := range []int{10, 25, 40} {
		snap := &api.ZaiSnapshot{
			CapturedAt:       base.Add(time.Duration(i) * time.Minute),
			TimeLimit:        1000,
			TimeUnit:         1,
			TimeNumber:       1000,
			TimeUsage:        float64(100 + (i * 10)),
			TimeCurrentValue: float64(100 + (i * 10)),
			TimeRemaining:    float64(900 - (i * 10)),
			TimePercentage:   10 + i,
			TokensLimit:      200,
			TokensUnit:       1,
			TokensNumber:     200,
			TokensUsage:      float64(20 + (i * 30)),
			TokensPercentage: pct,
		}
		if _, err := s.InsertZaiSnapshot(snap); err != nil {
			t.Fatalf("InsertZaiSnapshot[%d]: %v", i, err)
		}
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithZai())
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=zai&limit=2", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["provider"] != "zai" {
		t.Fatalf("expected provider zai, got %v", response["provider"])
	}

	quotaNames := response["quotaNames"].([]interface{})
	expectedQuotaNames := []string{"tokens", "time"}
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

	olderToken := older["crossQuotas"].([]interface{})[0].(map[string]interface{})
	if olderToken["name"].(string) != "tokens" {
		t.Fatalf("expected tokens first, got %s", olderToken["name"].(string))
	}
	if olderToken["delta"].(float64) != 0 {
		t.Fatalf("expected older delta 0, got %.2f", olderToken["delta"].(float64))
	}

	newestToken := newest["crossQuotas"].([]interface{})[0].(map[string]interface{})
	expectedDelta := 15.0 // 40 - 25
	if math.Abs(newestToken["delta"].(float64)-expectedDelta) > 0.001 {
		t.Fatalf("expected delta %.2f, got %.2f", expectedDelta, newestToken["delta"].(float64))
	}
}

// TestHandler_LoggingHistory_Zai returns logging history for zai.
func TestHandler_LoggingHistory_Zai(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_LoggingHistory_Zai_WithData exercises the snapshot loop.
func TestHandler_LoggingHistory_Zai_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	resetTime := time.Now().Add(24 * time.Hour)
	for i := 0; i < 3; i++ {
		zaiSnapshot := &api.ZaiSnapshot{
			CapturedAt:          time.Now().UTC().Add(-time.Duration(i) * 10 * time.Minute),
			TokensLimit:         100000000,
			TokensUsage:         float64(i * 10000000),
			TokensCurrentValue:  float64(i * 10000000),
			TokensPercentage:    i * 10,
			TimeLimit:           1000,
			TimeUsage:           float64(i * 100),
			TimeCurrentValue:    float64(i * 100),
			TimePercentage:      i * 10,
			TokensNextResetTime: &resetTime,
		}
		s.InsertZaiSnapshot(zaiSnapshot)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=zai&range=1", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["provider"] != "zai" {
		t.Errorf("expected provider zai, got %v", response["provider"])
	}
}

// TestHandler_LoggingHistory_Zai_WithSnapshots exercises the snapshot loop.
func TestHandler_LoggingHistory_Zai_WithSnapshots(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	for i := 0; i < 3; i++ {
		snap := &api.ZaiSnapshot{
			CapturedAt:          time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			TokensUsage:         100000000,
			TokensCurrentValue:  float64(i) * 1000000,
			TokensPercentage:    i * 10,
			TimeUsage:           3600000,
			TimeCurrentValue:    float64(i) * 100000,
			TimePercentage:      i * 5,
			TokensNextResetTime: &resetTime,
		}
		s.InsertZaiSnapshot(snap)
	}

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging?provider=zai", nil)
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

// TestHandler_LoggingHistory_Zai_WithRange exercises the range param parsing.
func TestHandler_LoggingHistory_Zai_WithRange(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	for i := 0; i < 3; i++ {
		snap := &api.ZaiSnapshot{
			CapturedAt:          time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			TokensUsage:         100000000,
			TokensCurrentValue:  float64(i) * 1000000,
			TokensNextResetTime: &resetTime,
		}
		s.InsertZaiSnapshot(snap)
	}

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging?provider=zai&range=7", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_LoggingHistory_ZaiWithData exercises loggingHistoryZai with snapshots.
func TestHandler_LoggingHistory_ZaiWithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertZaiSnapshot(&api.ZaiSnapshot{
		CapturedAt:         now.Add(-1 * time.Hour),
		TokensUsage:        5000,
		TokensCurrentValue: 5000,
		TokensPercentage:   3,
		TimeUsage:          600,
		TimeCurrentValue:   600,
		TimePercentage:     8,
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithZai())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=zai&range=7", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "zai" {
		t.Errorf("expected provider zai, got %v", resp["provider"])
	}
}

// TestHandler_LoggingHistory_ZaiNilStore exercises nil store branch.
func TestHandler_LoggingHistory_ZaiNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithZai())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_LoggingHistoryZai_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.loggingHistoryZai(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
