package web

import (
	"fmt"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestHandler_SetAnthropicTracker(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	tr := tracker.NewAnthropicTracker(s, nil)
	h.SetAnthropicTracker(tr)

	if h.anthropicTracker == nil {
		t.Error("expected anthropicTracker to be set")
	}
}

func TestHandler_AnthropicUtilStatus(t *testing.T) {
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
			got := anthropicUtilStatus(tt.util)
			if got != tt.status {
				t.Errorf("anthropicUtilStatus(%.1f) = %q, want %q", tt.util, got, tt.status)
			}
		})
	}
}
