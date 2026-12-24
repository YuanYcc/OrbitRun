package web

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// Grok insights must use the severities the dashboard styles (positive, info,
// warning, negative; not "high"/"medium") and carry a metric, so no card renders
// as an unstyled bare title.
func TestHandler_GrokInsightsUseFrontendSeveritiesAndMetrics(t *testing.T) {
	t.Parallel()
	styled := map[string]bool{"positive": true, "info": true, "warning": true, "negative": true}
	reset := time.Now().Add(36 * time.Hour).UTC()
	cases := []struct {
		name      string
		util      float64
		wantTitle string
		wantSev   string
	}{
		{name: "idle", util: 0, wantTitle: "Next Reset", wantSev: "info"},
		{name: "moderate", util: 80, wantTitle: "Moderate Credit Usage", wantSev: "warning"},
		{name: "high", util: 95, wantTitle: "High Credit Usage", wantSev: "negative"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := store.New(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			_, err = s.InsertGrokSnapshot(&api.GrokSnapshot{
				CapturedAt: time.Now().UTC(),
				AccountID:  store.DefaultGrokAccountID,
				Quotas:     []api.GrokQuota{{Name: "credits", Utilization: tc.util, ResetsAt: &reset}},
			})
			if err != nil {
				t.Fatal(err)
			}
			h := NewHandler(s, nil, nil, nil, &config.Config{})
			got := h.buildGrokInsights(map[string]bool{}).Insights
			if len(got) == 0 || got[0].Title != tc.wantTitle || got[0].Severity != tc.wantSev {
				t.Fatalf("first insight = %#v, want %q with severity %q", got, tc.wantTitle, tc.wantSev)
			}
			for _, in := range got {
				if !styled[in.Severity] {
					t.Errorf("%q has severity %q, which the dashboard does not style", in.Title, in.Severity)
				}
				if in.Metric == "" {
					t.Errorf("%q has no metric and renders as a bare title", in.Title)
				}
				if in.Key == "" {
					t.Errorf("%q has no key, so its hide button never renders", in.Title)
				}
			}
		})
	}
}

// Without a snapshot Grok returns no insights, so the dashboard shows its own
// "keep tracking" text instead of a title-only "Getting Started" card.
func TestHandler_GrokInsightsEmptyWithoutSnapshot(t *testing.T) {
	t.Parallel()
	s, err := store.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h := NewHandler(s, nil, nil, nil, &config.Config{})
	if got := h.buildGrokInsights(map[string]bool{}).Insights; len(got) != 0 {
		t.Fatalf("insights = %#v, want none", got)
	}
}
