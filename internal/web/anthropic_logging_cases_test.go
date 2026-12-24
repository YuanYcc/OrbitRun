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

func TestHandler_LoggingHistory_AnthropicReturnsSnapshots(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	base := time.Now().UTC().Add(-5 * time.Minute)
	for i, util := range []float64{20, 35, 55} {
		snap := &api.AnthropicSnapshot{
			CapturedAt: base.Add(time.Duration(i) * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: util},
				{Name: "seven_day", Utilization: 10 + float64(i)},
				{Name: "seven_day_sonnet", Utilization: 5 + float64(i)},
			},
			RawJSON: "{}",
		}
		if _, err := s.InsertAnthropicSnapshot(snap); err != nil {
			t.Fatalf("InsertAnthropicSnapshot[%d]: %v", i, err)
		}
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAnthropic())
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=anthropic&limit=2", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["provider"] != "anthropic" {
		t.Fatalf("expected provider anthropic, got %v", response["provider"])
	}

	quotaNames := response["quotaNames"].([]interface{})
	expectedQuotaNames := []string{"five_hour", "seven_day", "seven_day_sonnet"}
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
	expectedDelta := 20.0 // 55 - 35
	if math.Abs(newestFiveHour["delta"].(float64)-expectedDelta) > 0.001 {
		t.Fatalf("expected delta %.2f, got %.2f", expectedDelta, newestFiveHour["delta"].(float64))
	}
}

// TestHandler_LoggingHistory_Anthropic returns logging history for anthropic.
func TestHandler_LoggingHistory_Anthropic(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_LoggingHistory_Anthropic_WithData exercises the snapshot loop.
func TestHandler_LoggingHistory_Anthropic_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	resetsAt := time.Now().Add(3 * time.Hour)
	for i := 0; i < 3; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: time.Now().UTC().Add(-time.Duration(i) * 10 * time.Minute),
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(i * 10), ResetsAt: &resetsAt},
			},
			RawJSON: `{}`,
		}
		s.InsertAnthropicSnapshot(snapshot)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=anthropic&range=1", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["provider"] != "anthropic" {
		t.Errorf("expected provider anthropic, got %v", response["provider"])
	}
}

// TestHandler_LoggingHistory_Anthropic_WithRange exercises the anthropic range param.
func TestHandler_LoggingHistory_Anthropic_WithRange(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(2 * time.Hour)
	for i := 0; i < 3; i++ {
		snap := &api.AnthropicSnapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			Quotas:     []api.AnthropicQuota{{Name: "five_hour", Utilization: float64(20 + i*5), ResetsAt: &resetsAt}},
			RawJSON:    `{}`,
		}
		s.InsertAnthropicSnapshot(snap)
	}

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging?provider=anthropic&range=3", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_LoggingHistory_AnthropicWithData exercises loggingHistoryAnthropic with snapshots.
func TestHandler_LoggingHistory_AnthropicWithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
		CapturedAt: now.Add(-1 * time.Hour),
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 40.0},
			{Name: "seven_day", Utilization: 20.0},
		},
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=anthropic&range=7", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["provider"] != "anthropic" {
		t.Errorf("expected provider anthropic, got %v", resp["provider"])
	}
}

// TestHandler_LoggingHistory_AnthropicNilStore exercises nil store branch.
func TestHandler_LoggingHistory_AnthropicNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAnthropic())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_LoggingHistoryAnthropic_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.loggingHistoryAnthropic(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
