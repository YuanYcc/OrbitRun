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

func TestHandler_InsightsBoth_EmptyStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithBoth()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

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

func TestHandler_InsightsBoth_WithAllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	for _, provider := range []string{"synthetic", "zai", "anthropic", "copilot", "codex", "antigravity"} {
		if _, ok := response[provider]; !ok {
			t.Errorf("expected %s key in response", provider)
		}
	}
}

func TestHandler_Insights_Both_RespectsTelemetryVisibility(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	_ = s.SetSetting("provider_visibility", `{"synthetic":{"polling":false},"zai":{"polling":true}}`)

	cfg := createTestConfigWithBoth()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["synthetic"]; ok {
		t.Error("expected synthetic insights to be excluded when telemetry is disabled")
	}
	if _, ok := response["zai"]; !ok {
		t.Error("expected zai insights to remain visible when telemetry is enabled")
	}
}

// TestHandler_Insights_Both_WithAllProviders exercises the both insights path.
func TestHandler_Insights_Both_WithAllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Insights_Both_WithAllData exercises Insights for "both" with multiple providers.
func TestHandler_Insights_Both_WithAllData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	renewsAt := time.Now().Add(5 * time.Hour)
	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: time.Now().UTC(),
		Sub:        api.QuotaInfo{Limit: 1350, Requests: 500, RenewsAt: renewsAt},
		Search:     api.QuotaInfo{Limit: 250, Requests: 25, RenewsAt: renewsAt},
		ToolCall:   api.QuotaInfo{Limit: 16200, Requests: 1000, RenewsAt: renewsAt},
	})

	// "both" requires multiple providers configured
	cfg := createTestConfigWithBoth()
	tr := tracker.New(s, nil)
	h := NewHandler(s, tr, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/insights?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Insights(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}
