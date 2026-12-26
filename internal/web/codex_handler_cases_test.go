package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestHandlerCodexProfilesCoverage(t *testing.T) {
	t.Run("nil store returns empty profiles", func(t *testing.T) {
		h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
		rr := httptest.NewRecorder()
		h.CodexProfiles(rr, httptest.NewRequest(http.MethodGet, "/api/codex/profiles", nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
		if !strings.Contains(rr.Body.String(), `"profiles":[]`) {
			t.Fatalf("unexpected body: %s", rr.Body.String())
		}
	})

	t.Run("store query error", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		if err := s.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}

		h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())
		rr := httptest.NewRecorder()
		h.CodexProfiles(rr, httptest.NewRequest(http.MethodGet, "/api/codex/profiles", nil))
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
	})
}

func TestHandler_SetCodexTracker(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	tr := tracker.NewCodexTracker(s, nil)
	h.SetCodexTracker(tr)

	if h.codexTracker == nil {
		t.Error("expected codexTracker to be set")
	}
}

func TestHandler_CodexUtilStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		util   float64
		status string
	}{
		{0, "healthy"},
		{49.9, "healthy"},
		{50, "warning"},
		{79.9, "warning"},
		{80, "danger"},
		{94.9, "danger"},
		{95, "critical"},
		{100, "critical"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("util_%.0f", tt.util), func(t *testing.T) {
			got := codexUtilStatus(tt.util)
			if got != tt.status {
				t.Errorf("codexUtilStatus(%.1f) = %q, want %q", tt.util, got, tt.status)
			}
		})
	}
}

func TestHandler_CodexRemainingStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		remaining float64
		status    string
	}{
		{100, "healthy"},
		{50, "warning"},
		{20, "danger"},
		{5, "critical"},
		{0, "critical"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("remaining_%.0f", tt.remaining), func(t *testing.T) {
			got := codexRemainingStatus(tt.remaining)
			if got != tt.status {
				t.Errorf("codexRemainingStatus(%.1f) = %q, want %q", tt.remaining, got, tt.status)
			}
		})
	}
}

func TestCodexPlanLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input, expected string
	}{
		{"pro", "Pro (More)"},
		{"prolite", "Pro"},
		{"promax", "Pro (Max)"},
		{"self_serve_business_prolite", "Self Serve Business Prolite"},
		{"  PRO  ", "Pro (More)"},
		{"pro_plan", "Pro Plan"},
		{"free_tier", "Free Tier"},
		{"", ""},
		{"ENTERPRISE", "Enterprise"},
	}

	for _, tt := range tests {
		result := codexPlanLabel(tt.input)
		if result != tt.expected {
			t.Errorf("codexPlanLabel(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestCodexQuotaDisplayOrder(t *testing.T) {
	t.Parallel()
	if got := codexQuotaDisplayOrder("five_hour"); got != 0 {
		t.Fatalf("codexQuotaDisplayOrder(five_hour) = %d, want 0", got)
	}
	if got := codexQuotaDisplayOrder("seven_day"); got != 1 {
		t.Fatalf("codexQuotaDisplayOrder(seven_day) = %d, want 1", got)
	}
	if got := codexQuotaDisplayOrder("code_review"); got != 2 {
		t.Fatalf("codexQuotaDisplayOrder(code_review) = %d, want 2", got)
	}
	if got := codexQuotaDisplayOrder("other"); got != 100 {
		t.Fatalf("codexQuotaDisplayOrder(other) = %d, want 100", got)
	}
}

func TestHandler_GetCodexDisplayMode_DefaultUsage(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	mode := h.getCodexDisplayMode()
	if mode != "usage" {
		t.Errorf("getCodexDisplayMode() = %q, want %q", mode, "usage")
	}
}

func TestHandler_GetCodexDisplayMode_EnvOverride(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	cfg.CodexShowAvailable = "available"
	h := NewHandler(s, nil, nil, nil, cfg)

	mode := h.getCodexDisplayMode()
	if mode != "available" {
		t.Errorf("getCodexDisplayMode() = %q, want %q", mode, "available")
	}
}

func TestHandler_GetCodexDisplayMode_DBOverridesEnv(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Set env to "usage"
	cfg := createTestConfigWithCodex()
	cfg.CodexShowAvailable = "usage"

	// Set DB to "available" - should take priority
	s.SetSetting("provider_settings", `{"codex":{"display_mode":"available"}}`)

	h := NewHandler(s, nil, nil, nil, cfg)

	mode := h.getCodexDisplayMode()
	if mode != "available" {
		t.Errorf("getCodexDisplayMode() = %q, want %q (DB should override env)", mode, "available")
	}
}

func TestHandler_GetCodexDisplayMode_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithCodex()
	cfg.CodexShowAvailable = "available"
	h := NewHandler(nil, nil, nil, nil, cfg)

	mode := h.getCodexDisplayMode()
	if mode != "available" {
		t.Errorf("getCodexDisplayMode() = %q, want %q (nil store should fall back to env)", mode, "available")
	}
}
