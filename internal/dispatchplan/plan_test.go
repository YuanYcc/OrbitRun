// SPDX-License-Identifier: AGPL-3.0-only
package dispatchplan

import (
	"reflect"
	"testing"
	"time"
)

func TestQuotaAndPermissionBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	id := Target{"codex", "local-account-a", "model-a"}
	fresh := func(w string, bps int) WindowSample {
		return WindowSample{w, id, bps, now.Add(-time.Minute), now.Add(5 * time.Hour)}
	}
	for _, tc := range []struct {
		name  string
		edit  func(*Candidate, *Request)
		code  string
		field string
	}{
		{"both healthy", nil, "", ""},
		{"five hour full but weekly empty", func(c *Candidate, _ *Request) { c.Samples[1].RemainingBPS = 0 }, "window_exhausted", "weekly"},
		{"weekly one percent", func(c *Candidate, _ *Request) { c.Samples[1].RemainingBPS = 100 }, "below_window_floor", "weekly"},
		{"missing weekly", func(c *Candidate, _ *Request) { c.Samples = c.Samples[:1] }, "sample_unknown", "weekly"},
		{"wrong account", func(c *Candidate, _ *Request) { c.Samples[1].Target.Account = "local-account-b" }, "sample_unknown", "weekly"},
		{"wrong exact model", func(c *Candidate, _ *Request) { c.Samples[1].Target.Model = "other" }, "sample_unknown", "weekly"},
		{"at reset needs refresh", func(c *Candidate, _ *Request) { c.Samples[1].ResetsAt = now }, "sample_stale", "weekly"},
		{"predated wrong clock", func(c *Candidate, _ *Request) { c.Samples[1].ObservedAt = now.Add(time.Second) }, "sample_stale", "weekly"},
		{"incomplete applicability", func(c *Candidate, _ *Request) { c.ApplicableLimitsKnown = false }, "applicable_limits_unknown", ""},
		{"not authorized", func(_ *Candidate, r *Request) { r.AuthorizedTargets = nil }, "target_not_authorized", ""},
		{"no automatic account rotation", func(c *Candidate, r *Request) {
			alt := c.Target
			alt.Account = "other"
			r.AuthorizedTargets = append(r.AuthorizedTargets, alt)
		}, "account_selection_required", ""},
		{"paid fallback needs budget", func(c *Candidate, _ *Request) { c.EstimatedChargeMicros = 1 }, "charge_exceeds_budget", ""},
		{"unknown charge", func(c *Candidate, _ *Request) { c.ChargeKnown = false }, "charge_unknown", ""},
		{"keep remaining reserve after estimate", func(c *Candidate, _ *Request) { c.Windows[1].ReserveBPS = 4500 }, "task_would_use_reserve", "weekly"},
		{"invalid reserve", func(c *Candidate, _ *Request) { c.Windows[1].ReserveBPS = -1 }, "invalid_window", "weekly"},
		{"unknown cost", func(c *Candidate, _ *Request) { c.Windows[1].EstimateKnown = false }, "task_cost_unknown", "weekly"},
		{"known cost beyond available", func(c *Candidate, _ *Request) { c.Windows[1].EstimatedBPS = 5001 }, "task_exceeds_window", "weekly"},
		{"context too large", func(c *Candidate, _ *Request) { c.MaxContextTokens = 2 }, "context_capacity_missing", ""},
		{"capability missing", func(c *Candidate, _ *Request) { c.Capabilities = nil }, "capability_missing", "edit"},
		{"explicitly no windows", func(c *Candidate, _ *Request) { c.Windows, c.Samples = nil, nil }, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Candidate{Target: id, Healthy: true, CanStart: true, ApplicableLimitsKnown: true,
				ChargeKnown: true, Capabilities: []string{"edit"}, MaxContextTokens: 1024,
				Windows: []WindowRule{{"short", 200, 2000, true, 0}, {"weekly", 500, 1000, true, 0}},
				Samples: []WindowSample{fresh("short", 10000), fresh("weekly", 5000)}}
			r := Request{AuthorizedTargets: []Target{id}, MaxSampleAge: 2 * time.Minute, Capabilities: []string{"edit"}, ContextTokens: 100}
			if tc.edit != nil {
				tc.edit(&c, &r)
			}
			p := Evaluate(r, []Candidate{c}, now)
			want := tc.code == ""
			if (p.Suggested != nil) != want || len(p.Assessments) != 1 || p.Assessments[0].Eligible != want {
				t.Fatalf("unexpected plan %+v", p)
			}
			if !want && !includes(p.Assessments[0].Reasons, Reason{tc.code, tc.field}) {
				t.Fatalf("missing reason: %+v", p.Assessments)
			}
		})
	}
}

func TestRankingDeterministicAndDuplicateCannotDispatch(t *testing.T) {
	a := Candidate{Target: Target{"a", "local", "m"}, Healthy: true, CanStart: true, ChargeKnown: true, ApplicableLimitsKnown: true}
	b := a
	b.Platform = "b"
	r := Request{AuthorizedTargets: []Target{a.Target, b.Target}, MaxSampleAge: time.Minute}
	now := time.Now()
	x, y := Evaluate(r, []Candidate{a, b}, now), Evaluate(r, []Candidate{b, a}, now)
	if !reflect.DeepEqual(x, y) || x.Suggested == nil || *x.Suggested != a.Target {
		t.Fatalf("unstable ordering %+v %+v", x, y)
	}
	if d := Evaluate(r, []Candidate{a, a}, now); d.Suggested != nil || !includes(d.Assessments[0].Reasons, Reason{Code: "ambiguous_target"}) {
		t.Fatalf("duplicate target accepted: %+v", d)
	}
}
