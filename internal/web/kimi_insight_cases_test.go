package web

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// Kimi insights follow the same contract as Grok: styled severities, a metric,
// and the key the hidden-insight check uses so the card can be hidden.
func TestHandler_KimiInsightsUseFrontendSeveritiesMetricsAndKeys(t *testing.T) {
	t.Parallel()
	styled := map[string]bool{"positive": true, "info": true, "warning": true, "negative": true}
	reset := time.Now().Add(3 * time.Hour).UTC()
	cases := []struct {
		util    float64
		wantKey string
		wantSev string
	}{
		{util: 80, wantKey: "moderate_usage", wantSev: "warning"},
		{util: 95, wantKey: "high_usage", wantSev: "negative"},
	}
	for _, tc := range cases {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.InsertKimiSnapshot(&api.KimiSnapshot{
			CapturedAt: time.Now().UTC(),
			AccountID:  store.DefaultKimiAccountID,
			Quotas:     []api.KimiQuota{{Name: "weekly", Utilization: tc.util, ResetsAt: &reset}},
		})
		if err != nil {
			t.Fatal(err)
		}
		h := NewHandler(s, nil, nil, nil, &config.Config{})
		got := h.buildKimiInsights(map[string]bool{}).Insights
		if len(got) != 2 || got[0].Key != tc.wantKey || got[0].Severity != tc.wantSev || got[1].Key != "resets_at" {
			t.Fatalf("util %.0f: insights = %#v, want %q (%s) then resets_at", tc.util, got, tc.wantKey, tc.wantSev)
		}
		for _, in := range got {
			if !styled[in.Severity] || in.Metric == "" {
				t.Errorf("util %.0f: %q has severity %q, metric %q", tc.util, in.Title, in.Severity, in.Metric)
			}
		}
		if hidden := h.buildKimiInsights(map[string]bool{tc.wantKey: true}).Insights; len(hidden) != 1 {
			t.Errorf("util %.0f: hiding %q left %d insights, want 1", tc.util, tc.wantKey, len(hidden))
		}
		s.Close()
	}
	s, err := store.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := NewHandler(s, nil, nil, nil, &config.Config{}).buildKimiInsights(map[string]bool{}).Insights; len(got) != 0 {
		t.Fatalf("no snapshot: insights = %#v, want none", got)
	}
}
