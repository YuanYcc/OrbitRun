package web

import (
	"fmt"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestHandler_SetAntigravityTracker(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	tr := tracker.NewAntigravityTracker(s, nil)
	h.SetAntigravityTracker(tr)

	if h.antigravityTracker == nil {
		t.Error("expected antigravityTracker to be set")
	}
}

func TestAntigravityUsageStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		pct      float64
		expected string
	}{
		{0, "healthy"},
		{49, "healthy"},
		{50, "warning"},
		{79, "warning"},
		{80, "danger"},
		{94, "danger"},
		{95, "critical"},
		{100, "critical"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("pct_%.0f", tt.pct), func(t *testing.T) {
			result := antigravityUsageStatus(tt.pct)
			if result != tt.expected {
				t.Errorf("antigravityUsageStatus(%.0f) = %q, want %q", tt.pct, result, tt.expected)
			}
		})
	}
}

func TestNormalizeAntigravityGroupBy(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		input  string
		expect string
	}{
		{
			name:   "passes through canonical gemini group",
			input:  api.AntigravityQuotaGroupGemini,
			expect: api.AntigravityQuotaGroupGemini,
		},
		{
			name:   "maps legacy pro group to shared gemini",
			input:  api.AntigravityQuotaGroupGeminiPro,
			expect: api.AntigravityQuotaGroupGemini,
		},
		{
			name:   "maps model id to shared gemini group",
			input:  "gemini-2.5-flash",
			expect: api.AntigravityQuotaGroupGemini,
		},
		{
			name:   "falls back for unknown",
			input:  "unknown-model",
			expect: api.AntigravityQuotaGroupClaudeGPT,
		},
		{
			name:   "falls back for empty input",
			input:  "",
			expect: api.AntigravityQuotaGroupClaudeGPT,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeAntigravityGroupBy(tt.input)
			if got != tt.expect {
				t.Fatalf("normalizeAntigravityGroupBy(%q) = %q, want %q", tt.input, got, tt.expect)
			}
		})
	}
}
