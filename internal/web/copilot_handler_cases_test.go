package web

import (
	"fmt"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestHandler_SetCopilotTracker(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	tr := tracker.NewCopilotTracker(s, nil)
	h.SetCopilotTracker(tr)

	if h.copilotTracker == nil {
		t.Error("expected copilotTracker to be set")
	}
}

func TestCopilotUsageStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		pct       float64
		unlimited bool
		expected  string
	}{
		{0, false, "healthy"},
		{49, false, "healthy"},
		{50, false, "warning"},
		{79, false, "warning"},
		{80, false, "danger"},
		{94, false, "danger"},
		{95, false, "critical"},
		{100, false, "critical"},
		{100, true, "healthy"},
		{0, true, "healthy"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("pct_%.0f_unlimited_%v", tt.pct, tt.unlimited), func(t *testing.T) {
			result := copilotUsageStatus(tt.pct, tt.unlimited)
			if result != tt.expected {
				t.Errorf("copilotUsageStatus(%.0f, %v) = %q, want %q", tt.pct, tt.unlimited, result, tt.expected)
			}
		})
	}
}
