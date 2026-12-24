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

func TestHandlerBuildAntigravitySummaryMapCoverage(t *testing.T) {
	t.Run("nil store", func(t *testing.T) {
		h := NewHandler(nil, nil, nil, nil, createTestConfigWithAntigravity())
		got := h.buildAntigravitySummaryMap()
		if len(got) != 0 {
			t.Fatalf("expected empty map, got %v", got)
		}
	})

	t.Run("snapshot without tracker", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		now := time.Now().UTC().Add(-30 * time.Minute).Truncate(time.Second)
		reset := now.Add(3 * time.Hour)
		if _, err := s.InsertAntigravitySnapshot(testAntigravitySnapshot(now, 0.55, reset)); err != nil {
			t.Fatalf("InsertAntigravitySnapshot: %v", err)
		}

		h := NewHandler(s, nil, nil, nil, createTestConfigWithAntigravity())
		summary := h.buildAntigravitySummaryMap()
		if len(summary) == 0 {
			t.Fatal("expected non-empty antigravity summary")
		}

		raw, ok := summary[api.AntigravityQuotaGroupClaudeGPT]
		if !ok {
			t.Fatalf("missing %s group in summary: %v", api.AntigravityQuotaGroupClaudeGPT, summary)
		}
		item, ok := raw.(map[string]interface{})
		if !ok {
			t.Fatalf("unexpected item type: %T", raw)
		}
		if item["displayName"] == "" || item["resetTime"] == nil {
			t.Fatalf("expected displayName/resetTime in summary item: %+v", item)
		}
	})

	t.Run("tracker enriched summary", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		tr := tracker.NewAntigravityTracker(s, nil)
		base := time.Now().UTC().Add(-4 * time.Hour).Truncate(time.Second)
		resetOne := base.Add(2 * time.Hour)
		resetTwo := base.Add(6 * time.Hour)

		snaps := []*api.AntigravitySnapshot{
			testAntigravitySnapshot(base, 0.70, resetOne),
			testAntigravitySnapshot(base.Add(40*time.Minute), 0.50, resetOne),
			testAntigravitySnapshot(base.Add(3*time.Hour), 0.90, resetTwo),
		}
		for i, snap := range snaps {
			if _, err := s.InsertAntigravitySnapshot(snap); err != nil {
				t.Fatalf("InsertAntigravitySnapshot(%d): %v", i, err)
			}
			if err := tr.Process(snap); err != nil {
				t.Fatalf("Process(%d): %v", i, err)
			}
		}

		h := NewHandler(s, nil, nil, nil, createTestConfigWithAntigravity())
		h.SetAntigravityTracker(tr)
		summary := h.buildAntigravitySummaryMap()

		raw, ok := summary[api.AntigravityQuotaGroupClaudeGPT]
		if !ok {
			t.Fatalf("missing %s group in summary: %v", api.AntigravityQuotaGroupClaudeGPT, summary)
		}
		item := raw.(map[string]interface{})
		completed, ok := item["completedCycles"].(int)
		if !ok {
			t.Fatalf("unexpected completedCycles type: %T", item["completedCycles"])
		}
		if completed < 1 {
			t.Fatalf("expected completedCycles >= 1, got %d", completed)
		}
		if item["trackingSince"] == nil {
			t.Fatalf("expected trackingSince in tracker-enriched summary: %+v", item)
		}
	})
}

func TestHandler_Current_BothIncludesAnthropicAndAntigravity(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetsAt := time.Now().Add(5 * time.Hour)
	snapshot := &api.AnthropicSnapshot{
		CapturedAt: time.Now().UTC(),
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 45.0, ResetsAt: &resetsAt},
		},
		RawJSON: `{"five_hour":{"utilization":0.45}}`,
	}
	s.InsertAnthropicSnapshot(snapshot)

	agSnapshot := &api.AntigravitySnapshot{
		CapturedAt: time.Now().UTC(),
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.8, RemainingPercent: 80},
			{ModelID: "gemini-3-pro", Label: "Gemini 3 Pro", RemainingFraction: 0.7, RemainingPercent: 70},
			{ModelID: "gemini-3-flash", Label: "Gemini 3 Flash", RemainingFraction: 0.6, RemainingPercent: 60},
		},
	}
	if _, err := s.InsertAntigravitySnapshot(agSnapshot); err != nil {
		t.Fatalf("failed to insert antigravity snapshot: %v", err)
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

	if _, ok := response["anthropic"]; !ok {
		t.Error("expected anthropic field in 'both' response")
	}

	agRaw, ok := response["antigravity"]
	if !ok {
		t.Fatal("expected antigravity field in 'both' response")
	}
	ag, ok := agRaw.(map[string]interface{})
	if !ok {
		t.Fatalf("expected antigravity payload object, got %T", agRaw)
	}
	quotas, ok := ag["quotas"].([]interface{})
	if !ok {
		t.Fatalf("expected antigravity quotas array, got %T", ag["quotas"])
	}
	if len(quotas) != 2 {
		t.Fatalf("expected 2 antigravity quota groups (Claude+GPT, Gemini), got %d", len(quotas))
	}
}

func TestHandler_History_Antigravity_UsesRFC3339Labels(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	reset := now.Add(2 * time.Hour)
	first := &api.AntigravitySnapshot{
		CapturedAt: now.Add(-30 * time.Minute),
		Models: []api.AntigravityModelQuota{
			{ModelID: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", Label: "GPT-OSS 120B (Medium)", RemainingFraction: 0.80, RemainingPercent: 80, ResetTime: &reset},
			{ModelID: "MODEL_PLACEHOLDER_M36", Label: "Gemini 3.1 Pro (Low)", RemainingFraction: 0.90, RemainingPercent: 90, ResetTime: &reset},
			{ModelID: "MODEL_PLACEHOLDER_M18", Label: "Gemini 3 Flash", RemainingFraction: 0.95, RemainingPercent: 95, ResetTime: &reset},
		},
	}
	second := &api.AntigravitySnapshot{
		CapturedAt: now,
		Models: []api.AntigravityModelQuota{
			{ModelID: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", Label: "GPT-OSS 120B (Medium)", RemainingFraction: 0.70, RemainingPercent: 70, ResetTime: &reset},
			{ModelID: "MODEL_PLACEHOLDER_M36", Label: "Gemini 3.1 Pro (Low)", RemainingFraction: 0.85, RemainingPercent: 85, ResetTime: &reset},
			{ModelID: "MODEL_PLACEHOLDER_M18", Label: "Gemini 3 Flash", RemainingFraction: 0.90, RemainingPercent: 90, ResetTime: &reset},
		},
	}

	if _, err := s.InsertAntigravitySnapshot(first); err != nil {
		t.Fatalf("failed to insert first antigravity snapshot: %v", err)
	}
	if _, err := s.InsertAntigravitySnapshot(second); err != nil {
		t.Fatalf("failed to insert second antigravity snapshot: %v", err)
	}

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=antigravity&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	labelsRaw, ok := response["labels"].([]interface{})
	if !ok || len(labelsRaw) == 0 {
		t.Fatalf("expected non-empty labels array, got %#v", response["labels"])
	}

	firstLabel, ok := labelsRaw[0].(string)
	if !ok || firstLabel == "" {
		t.Fatalf("expected first label to be non-empty string, got %#v", labelsRaw[0])
	}

	if _, err := time.Parse(time.RFC3339, firstLabel); err != nil {
		t.Fatalf("expected RFC3339 label, got %q: %v", firstLabel, err)
	}
}

func TestHandler_Current_Antigravity_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=antigravity", nil)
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
	if _, ok := response["pools"]; !ok {
		t.Error("expected pools field")
	}
}

func TestHandler_Current_Antigravity_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().UTC().Add(3 * time.Hour)
	snapshot := &api.AntigravitySnapshot{
		CapturedAt: time.Now().UTC(),
		Email:      "test@example.com",
		PlanName:   "pro",
		Models: []api.AntigravityModelQuota{
			{
				ModelID:           "claude-sonnet",
				RemainingFraction: 0.75,
				IsExhausted:       false,
				ResetTime:         &resetTime,
			},
		},
	}
	s.InsertAntigravitySnapshot(snapshot)

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["email"] != "test@example.com" {
		t.Errorf("expected email test@example.com, got %v", response["email"])
	}
	if response["planName"] != "pro" {
		t.Errorf("expected planName pro, got %v", response["planName"])
	}
}

func TestHandler_Summary_Antigravity_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if len(response) != 0 {
		t.Fatalf("expected empty response map for no snapshots, got %v", response)
	}
}

func TestHandler_History_Antigravity_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestHandler_History_Antigravity_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetTime := now.Add(3 * time.Hour)
	for i := 0; i < 5; i++ {
		snapshot := &api.AntigravitySnapshot{
			CapturedAt: now.Add(-time.Duration(i) * 10 * time.Minute),
			Models: []api.AntigravityModelQuota{
				{
					ModelID:           "claude-sonnet",
					RemainingFraction: 0.8 - float64(i)*0.1,
					IsExhausted:       false,
					ResetTime:         &resetTime,
				},
			},
		}
		s.InsertAntigravitySnapshot(snapshot)
	}

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=antigravity&range=1h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if _, ok := response["labels"]; !ok {
		t.Error("expected labels key in antigravity history response")
	}
	if _, ok := response["datasets"]; !ok {
		t.Error("expected datasets key in antigravity history response")
	}
}

func TestHandler_History_Antigravity_InvalidRange(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=antigravity&range=invalid", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

// TestHandler_Summary_WithAntigravityProvider returns summary for antigravity.
func TestHandler_Summary_WithAntigravityProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_History_Antigravity_EmptyDB returns empty labels/datasets map.
func TestHandler_History_Antigravity_EmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=antigravity&range=6h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	// Antigravity history returns {labels:[], datasets:[]} not an array
	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["labels"]; !ok {
		t.Error("expected labels key in antigravity history response")
	}
	if _, ok := response["datasets"]; !ok {
		t.Error("expected datasets key in antigravity history response")
	}
}

// TestHandler_Current_Antigravity_WithEmptyDB returns empty response.
func TestHandler_Current_Antigravity_WithEmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Current_Antigravity_WithData2 exercises the full data path (second variant).
func TestHandler_Current_Antigravity_WithData2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	snap := &api.AntigravitySnapshot{
		CapturedAt: time.Now().UTC(),
		Email:      "user@example.com",
		PlanName:   "Pro",
		Models: []api.AntigravityModelQuota{
			{
				ModelID:           "claude-3-opus-20240229",
				Label:             "Claude 3 Opus",
				RemainingFraction: 0.75,
				RemainingPercent:  75.0,
				ResetTime:         &resetTime,
			},
		},
	}
	s.InsertAntigravitySnapshot(snap)

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["email"] != "user@example.com" {
		t.Errorf("expected email field, got: %v", response["email"])
	}
}

// TestHandler_Current_Antigravity_WithSnapshotData exercises buildAntigravityCurrent
// with a real snapshot containing model quota data.
func TestHandler_Current_Antigravity_WithSnapshotData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetTime := now.Add(6 * time.Hour)

	s.InsertAntigravitySnapshot(&api.AntigravitySnapshot{
		CapturedAt:     now,
		Email:          "user@example.com",
		PlanName:       "Pro",
		PromptCredits:  42.5,
		MonthlyCredits: 100,
		Models: []api.AntigravityModelQuota{
			{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.7, RemainingPercent: 70, ResetTime: &resetTime},
			{ModelID: "gpt-5", Label: "GPT-5", RemainingFraction: 0.5, RemainingPercent: 50, ResetTime: &resetTime},
		},
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)

	if resp["email"] != "user@example.com" {
		t.Errorf("expected email user@example.com, got %v", resp["email"])
	}
	if resp["planName"] != "Pro" {
		t.Errorf("expected planName Pro, got %v", resp["planName"])
	}
	quotas, ok := resp["quotas"].([]interface{})
	if !ok || len(quotas) == 0 {
		t.Error("expected non-empty quotas array")
	}
}

// TestHandler_Current_Antigravity_NilStore exercises nil store branch.
func TestHandler_Current_Antigravity_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_History_Antigravity_WithDataCov exercises historyAntigravity with snapshot data.
func TestHandler_History_Antigravity_WithDataCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	resetTime := now.Add(6 * time.Hour)

	for i := 0; i < 3; i++ {
		s.InsertAntigravitySnapshot(&api.AntigravitySnapshot{
			CapturedAt: now.Add(-time.Duration(3-i) * time.Hour),
			Email:      "test@example.com",
			PlanName:   "Pro",
			Models: []api.AntigravityModelQuota{
				{ModelID: "claude-4-5-sonnet", Label: "Claude 4.5 Sonnet", RemainingFraction: 0.9 - float64(i)*0.1, RemainingPercent: float64(90 - i*10), ResetTime: &resetTime},
			},
		})
	}

	h := NewHandler(s, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=antigravity&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_History_Antigravity_NilStoreCov exercises nil store branch.
func TestHandler_History_Antigravity_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAntigravity())

	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=antigravity&range=24h", nil)
	rr := httptest.NewRecorder()
	h.History(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_HistoryAntigravity_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/history?provider=antigravity&range=6h", nil)
	rr := httptest.NewRecorder()
	h.historyAntigravity(rr, req)
	// A failed read is an error status like the other history endpoints: the
	// dashboard keeps its last chart, and the response cache never stores it.
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
