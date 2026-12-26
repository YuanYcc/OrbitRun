package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_Cycles_FilterByType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()
	s.CreateCycle("subscription", now, now.Add(5*time.Hour))
	s.CreateCycle("search", now, now.Add(1*time.Hour))
	s.CreateCycle("toolcall", now, now.Add(3*time.Hour))

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?type=subscription", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	for _, cycle := range response {
		if cycle["quotaType"] != "subscription" {
			t.Errorf("expected only subscription cycles, got %v", cycle["quotaType"])
		}
	}
}

func TestHandler_Cycles_AllTypes(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()
	s.CreateCycle("subscription", now, now.Add(5*time.Hour))
	s.CreateCycle("search", now, now.Add(1*time.Hour))
	s.CreateCycle("toolcall", now, now.Add(3*time.Hour))

	types := []string{"subscription", "search", "toolcall"}
	for _, quotaType := range types {
		t.Run(quotaType, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/cycles?type="+quotaType, nil)
			rr := httptest.NewRecorder()
			h.Cycles(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("type %s: expected status 200, got %d", quotaType, rr.Code)
			}
		})
	}
}

func TestHandler_Cycles_InvalidType(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?type=invalid", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

func TestHandler_Cycles_IncludesActiveCycle(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()
	s.CreateCycle("subscription", now, now.Add(5*time.Hour))

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?type=subscription", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	var response []map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if len(response) == 0 {
		t.Fatal("expected at least one cycle")
	}

	cycle := response[0]
	if cycle["cycleEnd"] != nil {
		t.Error("active cycle should have nil cycleEnd")
	}
}

func TestHandler_CycleOverview_Both(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithBoth()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=both", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if _, ok := response["synthetic"]; !ok {
		t.Error("expected synthetic field in 'both' response")
	}
	if _, ok := response["zai"]; !ok {
		t.Error("expected zai field in 'both' response")
	}
}

func TestParseCycleOverviewLimit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query    string
		expected int
	}{
		{"", 50},             // default
		{"?limit=10", 10},    // valid
		{"?limit=500", 500},  // max
		{"?limit=1000", 500}, // capped
		{"?limit=-1", 50},    // invalid negative
		{"?limit=abc", 50},   // invalid string
		{"?limit=0", 50},     // zero treated as invalid
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview"+tt.query, nil)
			result := parseCycleOverviewLimit(req)
			if result != tt.expected {
				t.Errorf("parseCycleOverviewLimit(%q) = %d, want %d", tt.query, result, tt.expected)
			}
		})
	}
}

func TestGroupBillingPeriods_MultiCyclesSamePeriod(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	// DESC order (newest first) - all have similar peaks so same period
	cycles := []*store.ResetCycle{
		{CycleStart: now, PeakRequests: 120},
		{CycleStart: now.Add(-1 * time.Hour), PeakRequests: 110},
		{CycleStart: now.Add(-2 * time.Hour), PeakRequests: 100},
	}
	result := groupBillingPeriods(cycles)
	if len(result) != 1 {
		t.Fatalf("expected 1 period (no reset), got %d", len(result))
	}
	if result[0].maxPeak != 120 {
		t.Errorf("expected maxPeak 120, got %.0f", result[0].maxPeak)
	}
}

func TestCycleSumConsumptionSince(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cycles := []*store.ResetCycle{
		{CycleStart: now, PeakRequests: 100},
		{CycleStart: now.Add(-2 * time.Hour), PeakRequests: 200},
	}
	// Only include cycles since 1 hour ago
	since := now.Add(-1 * time.Hour)
	result := cycleSumConsumptionSince(cycles, since)
	if result != 100 {
		t.Errorf("expected 100, got %.1f", result)
	}
}

func TestHandler_CyclesBoth_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithBoth()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if _, ok := response["synthetic"]; !ok {
		t.Error("expected synthetic key in response")
	}
	if _, ok := response["zai"]; !ok {
		t.Error("expected zai key in response")
	}
}

func TestHandler_CyclesBoth_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithBoth()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestHandler_CyclesBoth_WithAllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	// All configured providers should have keys
	for _, provider := range []string{"synthetic", "zai", "anthropic", "codex", "antigravity"} {
		if _, ok := response[provider]; !ok {
			t.Errorf("expected %s key in response", provider)
		}
	}
}

func TestHandler_CycleOverview_WithLimit(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=synthetic&limit=10", nil)
	w := httptest.NewRecorder()

	h.CycleOverview(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestHandler_CycleOverview_WithLargeLimit(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Should be capped at 500
	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=synthetic&limit=1000", nil)
	w := httptest.NewRecorder()

	h.CycleOverview(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// TestHandler_CycleOverview_Both_WithAllProviders exercises the both path.
func TestHandler_CycleOverview_Both_WithAllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=both", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	// With all providers configured, should have keys for each
	if _, ok := response["synthetic"]; !ok {
		t.Error("expected synthetic key in both response")
	}
	if _, ok := response["zai"]; !ok {
		t.Error("expected zai key in both response")
	}
	if _, ok := response["anthropic"]; !ok {
		t.Error("expected anthropic key in both response")
	}
}

// TestHandler_CycleOverview_Both_NilStore returns empty map.
func TestHandler_CycleOverview_Both_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithBoth()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=both", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestParseCycleOverviewLimit_WithLimitParam exercises the limit param parsing.
func TestParseCycleOverviewLimit_WithLimitParam(t *testing.T) {
	t.Parallel()
	tests := []struct {
		url      string
		expected int
	}{
		{"/api/cycle-overview?limit=10", 10},
		{"/api/cycle-overview?limit=0", 50},    // invalid → default
		{"/api/cycle-overview?limit=-1", 50},   // invalid → default
		{"/api/cycle-overview?limit=abc", 50},  // invalid → default
		{"/api/cycle-overview?limit=600", 500}, // exceeds max → capped
		{"/api/cycle-overview", 50},            // no param → default
	}

	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			got := parseCycleOverviewLimit(req)
			if got != tt.expected {
				t.Errorf("parseCycleOverviewLimit(%q) = %d, want %d", tt.url, got, tt.expected)
			}
		})
	}
}

// TestHandler_Cycles_Both_WithAllProviders exercises all providers in cyclesBoth.
func TestHandler_Cycles_Both_WithAllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=both&type=subscription", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["synthetic"]; !ok {
		t.Error("expected synthetic key in both cycles response")
	}
}

// TestHandler_CycleOverview_Both_WithAllProviders_Full exercises all providers in cycleOverviewBoth.
func TestHandler_CycleOverview_Both_WithAllProviders_Full(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=both", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	// cycleOverviewBoth includes synthetic, zai, anthropic, copilot, codex (but NOT antigravity)
	if _, ok := response["codex"]; !ok {
		t.Error("expected codex key in all-provider both response")
	}
	if _, ok := response["copilot"]; !ok {
		t.Error("expected copilot key in all-provider both response")
	}
}

// TestHandler_CycleOverview_Both_WithGroupBy exercises the both with all providers.
func TestHandler_CycleOverview_Both_WithGroupBy(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=both&groupBy=search&limit=10", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_CycleOverview_Both_WithStore exercises cycleOverviewBoth with all configured providers.
func TestHandler_CycleOverview_Both_WithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=both", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_Cycles_Both_AllProviders exercises cyclesBoth with all configured providers.
func TestHandler_Cycles_Both_AllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_Cycles_UnknownProvider returns 400.
func TestHandler_Cycles_UnknownProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=unknown", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_BothWithStore exercises cycleOverviewBoth happy path.
func TestHandler_CycleOverview_BothWithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAllProviders())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=both", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	// Should have at least one provider key
	if len(resp) == 0 {
		t.Error("expected non-empty response for both")
	}
}

// TestHandler_CycleOverview_BothNilStore exercises nil store branch.
func TestHandler_CycleOverview_BothNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAllProviders())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=both", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_CycleOverview_UnknownProvider exercises the default (unknown) branch.
func TestHandler_CycleOverview_UnknownProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=unknown", nil)
	rr := httptest.NewRecorder()
	h.CycleOverview(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

// TestHandler_Cycles_Both_AllProvidersWithData exercises all branches of cyclesBoth
// by creating cycles for synthetic, zai, anthropic, codex, and antigravity.
func TestHandler_Cycles_Both_AllProvidersWithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	renewsAt := now.Add(24 * time.Hour)

	// Synthetic cycle
	s.CreateCycle("subscription", now.Add(-24*time.Hour), renewsAt)

	// Zai cycle
	s.CreateZaiCycle("tokens", now.Add(-24*time.Hour), &renewsAt)

	// Anthropic cycle
	resetsAt := now.Add(3 * time.Hour)
	s.CreateAnthropicCycle("five_hour", now.Add(-5*time.Hour), &resetsAt)

	// Codex cycle
	codexResets := now.Add(4 * time.Hour)
	s.CreateCodexCycle(store.DefaultCodexAccountID, "five_hour", now.Add(-5*time.Hour), &codexResets)

	// Antigravity cycle
	agResets := now.Add(6 * time.Hour)
	s.CreateAntigravityCycle("claude-4-5-sonnet", now.Add(-6*time.Hour), &agResets)

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAllProviders())

	req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=both&type=subscription&zaiType=tokens&anthropicType=five_hour&codexType=five_hour", nil)
	rr := httptest.NewRecorder()
	h.Cycles(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)

	for _, key := range []string{"synthetic", "zai", "anthropic", "codex", "antigravity"} {
		if _, ok := resp[key]; !ok {
			t.Errorf("expected key %q in both response", key)
		}
	}
}
