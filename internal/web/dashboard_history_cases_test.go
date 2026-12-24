package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_History_DefaultRange(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	baseTime := time.Now().UTC().Add(-5 * time.Hour)
	for i := 0; i < 10; i++ {
		snapshot := &api.Snapshot{
			CapturedAt: baseTime.Add(time.Duration(i) * time.Minute),
			Sub:        api.QuotaInfo{Limit: 1350, Requests: float64(i * 10), RenewsAt: time.Now().Add(5 * time.Hour)},
			Search:     api.QuotaInfo{Limit: 250, Requests: float64(i), RenewsAt: time.Now().Add(1 * time.Hour)},
			ToolCall:   api.QuotaInfo{Limit: 16200, Requests: float64(i * 5), RenewsAt: time.Now().Add(3 * time.Hour)},
		}
		s.InsertSnapshot(snapshot)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/history", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) == 0 {
		t.Error("expected history data with default 6h range")
	}
}

func TestHandler_History_AllRanges(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	snapshot := &api.Snapshot{
		CapturedAt: time.Now().UTC(),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 100, RenewsAt: time.Now().Add(5 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 10, RenewsAt: time.Now().Add(1 * time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 500, RenewsAt: time.Now().Add(3 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	ranges := []string{"1h", "6h", "24h", "7d", "30d"}
	for _, r := range ranges {
		t.Run(r, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/history?range="+r, nil)
			rr := httptest.NewRecorder()
			h.History(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("range %s: expected status 200, got %d", r, rr.Code)
			}
		})
	}
}

func TestHandler_History_InvalidRange(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?range=invalid", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}

	var response map[string]string
	json.Unmarshal(rr.Body.Bytes(), &response)

	if _, ok := response["error"]; !ok {
		t.Error("expected error field in response")
	}
}

func TestHandler_History_ReturnsPercentages(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	snapshot := &api.Snapshot{
		CapturedAt: time.Now().UTC(),
		Sub:        api.QuotaInfo{Limit: 1000, Requests: 500, RenewsAt: time.Now().Add(5 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 125, RenewsAt: time.Now().Add(1 * time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 2000, Requests: 1000, RenewsAt: time.Now().Add(3 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?range=6h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	var response []map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if len(response) == 0 {
		t.Fatal("expected history data")
	}

	point := response[0]

	for _, field := range []string{"subscriptionPercent", "searchPercent", "toolCallsPercent"} {
		if _, ok := point[field]; !ok {
			t.Errorf("expected %s field", field)
		}
	}

	if subPct, ok := point["subscriptionPercent"].(float64); ok {
		if subPct != 50.0 {
			t.Errorf("subscriptionPercent = %v, want 50.0", subPct)
		}
	}
}

// These tests guard against the range-selector misfire bug where
// insights range pills (data-insights-range) were picked up instead
// of chart range buttons (data-range), sending range=undefined to the API.

func TestHandler_History_UndefinedRange_Returns400(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?range=undefined&provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for range=undefined, got %d", rr.Code)
	}
}

func TestHandler_History_EmptyDB_ReturnsEmptyArrays_Both(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithBoth()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?range=6h&provider=both", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	for _, key := range []string{"synthetic", "zai", "anthropic", "copilot", "codex", "antigravity"} {
		val, ok := response[key]
		if !ok {
			continue
		}
		arr, ok := val.([]interface{})
		if !ok {
			t.Errorf("expected %s to be an array, got %T", key, val)
			continue
		}
		if len(arr) != 0 {
			t.Errorf("expected %s to be empty array, got %d items", key, len(arr))
		}
	}
}

func TestHandler_History_Both_RespectsTelemetryVisibility(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	_ = s.SetSetting("provider_visibility", `{"synthetic":{"polling":false}}`)

	cfg := createTestConfigWithBoth()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=both&range=1h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["synthetic"]; ok {
		t.Error("expected synthetic history to be excluded when telemetry is disabled")
	}
}

func TestHandler_HistoryBoth_WithAllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=both&range=1h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	// Verify all provider keys present (antigravity uses separate historyAntigravity handler)
	for _, provider := range []string{"synthetic", "zai", "anthropic", "copilot", "codex"} {
		if _, ok := response[provider]; !ok {
			t.Errorf("expected %s key in historyBoth response", provider)
		}
	}
}

func TestHandler_HistoryBoth_InvalidRange(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithBoth()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=both&range=invalid", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for invalid range, got %d", rr.Code)
	}
}

// TestHandler_History_Both_WithData exercises the both history path.
func TestHandler_History_Both_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithBoth()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Insert synthetic snapshot
	snapshot := &api.Snapshot{
		CapturedAt: time.Now().UTC().Add(-30 * time.Minute),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 200, RenewsAt: time.Now().Add(5 * time.Hour)},
		Search:     api.QuotaInfo{Limit: 250, Requests: 20, RenewsAt: time.Now().Add(1 * time.Hour)},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 1000, RenewsAt: time.Now().Add(3 * time.Hour)},
	}
	s.InsertSnapshot(snapshot)

	// Insert zai snapshot
	resetTime := time.Now().Add(24 * time.Hour)
	zaiSnapshot := &api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC().Add(-30 * time.Minute),
		TokensUsage:         100000000,
		TokensCurrentValue:  30000000,
		TokensPercentage:    30,
		TimeUsage:           1000,
		TimeCurrentValue:    100,
		TimePercentage:      10,
		TokensNextResetTime: &resetTime,
	}
	s.InsertZaiSnapshot(zaiSnapshot)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=both&range=6h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["synthetic"]; !ok {
		t.Error("expected synthetic key in both history response")
	}
	if _, ok := response["zai"]; !ok {
		t.Error("expected zai key in both history response")
	}
}

// TestHandler_History_Both_AllProviders exercises all-provider both history.
func TestHandler_History_Both_AllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=both&range=6h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	// Config has synthetic, zai, anthropic - check those keys exist
	for _, key := range []string{"synthetic", "zai", "anthropic"} {
		if _, ok := response[key]; !ok {
			t.Errorf("expected %s key in both history response", key)
		}
	}
}

// TestHandler_History_Both_InvalidRange returns 400.
func TestHandler_History_Both_InvalidRange(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithBoth()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=both&range=bad", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

// TestHandler_History_Both_WithAllProviders exercises the historyBoth data path.
func TestHandler_History_Both_WithAllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Insert snapshots for all providers so all branches are covered
	for i := 0; i < 3; i++ {
		snap := &api.Snapshot{
			CapturedAt: time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			Sub:        api.QuotaInfo{Limit: 1350, Requests: float64(i * 100)},
			Search:     api.QuotaInfo{Limit: 250, Requests: float64(i * 10)},
			ToolCall:   api.QuotaInfo{Limit: 16200, Requests: float64(i * 500)},
		}
		s.InsertSnapshot(snap)
	}

	resetTime := time.Now().Add(24 * time.Hour)
	for i := 0; i < 3; i++ {
		zSnap := &api.ZaiSnapshot{
			CapturedAt:          time.Now().UTC().Add(time.Duration(-i) * time.Hour),
			TokensUsage:         100000000,
			TokensCurrentValue:  float64(i) * 1000000,
			TokensNextResetTime: &resetTime,
		}
		s.InsertZaiSnapshot(zSnap)
	}

	cfg := createTestConfigWithBoth()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=both", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["synthetic"]; !ok {
		t.Error("expected synthetic key in both history response")
	}
}

// TestHandler_History_Both_WithMultipleProviders exercises historyBoth with many providers.
func TestHandler_History_Both_WithMultipleProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Insert data for all providers
	renewsAt := time.Now().Add(5 * time.Hour)
	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: time.Now().UTC(),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 500, RenewsAt: renewsAt},
		Search:     api.QuotaInfo{Limit: 250, Requests: 25, RenewsAt: renewsAt},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 1000, RenewsAt: renewsAt},
	})

	resetTime := time.Now().Add(24 * time.Hour)
	s.InsertZaiSnapshot(&api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC(),
		TokensUsage:         100000000,
		TokensCurrentValue:  30000000,
		TokensNextResetTime: &resetTime,
	})

	resetsAt := time.Now().Add(2 * time.Hour)
	s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas:     []api.AnthropicQuota{{Name: "five_hour", Utilization: 25, ResetsAt: &resetsAt}},
		RawJSON:    `{}`,
	})

	cfg := createTestConfigWithAll()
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
	if _, ok := response["synthetic"]; !ok {
		t.Error("expected synthetic key in both history response")
	}
	if _, ok := response["zai"]; !ok {
		t.Error("expected zai key in both history response")
	}
}

// TestHandler_History_Both_WithAllProvidersCov exercises historyBoth with all provider data.
func TestHandler_History_Both_WithAllProvidersCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetDate := now.Add(24 * time.Hour)
	resetsAt := now.Add(3 * time.Hour)

	// Synthetic snapshot
	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: now.Add(-1 * time.Hour),
		Sub:        api.QuotaInfo{Requests: 50, Limit: 500},
		Search:     api.QuotaInfo{Requests: 5, Limit: 50},
		ToolCall:   api.QuotaInfo{Requests: 20, Limit: 2000},
	})

	// Zai snapshot
	s.InsertZaiSnapshot(&api.ZaiSnapshot{
		CapturedAt:         now.Add(-1 * time.Hour),
		TokensUsage:        1000,
		TokensCurrentValue: 1000,
		TokensPercentage:   1,
		TimeUsage:          100,
		TimeCurrentValue:   100,
		TimePercentage:     1,
	})

	// Anthropic snapshot
	s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
		CapturedAt: now.Add(-1 * time.Hour),
		Quotas:     []api.AnthropicQuota{{Name: "five_hour", Utilization: 30.0}},
	})

	// Copilot snapshot
	s.InsertCopilotSnapshot(&api.CopilotSnapshot{
		CapturedAt: now.Add(-1 * time.Hour),
		Quotas:     []api.CopilotQuota{{Name: "premium_interactions", Entitlement: 300, Remaining: 250, PercentRemaining: 83.3}},
		ResetDate:  &resetDate,
	})

	// Codex snapshot
	s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: now.Add(-1 * time.Hour),
		Quotas:     []api.CodexQuota{{Name: "five_hour", Utilization: 20.0, ResetsAt: &resetsAt}},
		PlanType:   "pro",
	})

	// Antigravity snapshot
	s.InsertAntigravitySnapshot(&api.AntigravitySnapshot{
		CapturedAt: now.Add(-1 * time.Hour),
		Email:      "test@example.com",
		PlanName:   "Pro",
		Models:     []api.AntigravityModelQuota{{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.8}},
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAllProviders())

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=both&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	// historyBoth covers synthetic, zai, anthropic, copilot, codex (NOT antigravity)
	for _, key := range []string{"synthetic", "zai", "anthropic", "copilot", "codex"} {
		if _, ok := resp[key]; !ok {
			t.Errorf("expected key %q in both history response", key)
		}
	}
}

// TestHandler_History_BothNilStore exercises nil store in historyBoth.
func TestHandler_History_BothNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAllProviders())

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=both&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_History_UnknownProvider exercises unknown provider in History.
func TestHandler_History_UnknownProviderCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=unknown&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}
