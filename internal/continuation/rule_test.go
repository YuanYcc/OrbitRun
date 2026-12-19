// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"testing"
	"time"
)

func TestTypedRuleEvidenceNeverTurnsUnknownIntoPermission(t *testing.T) {
	now := time.Date(2032, 1, 1, 0, 0, 0, 0, time.UTC)
	base := Example(now)
	a, b := now.Add(-15*time.Second), now.Add(-time.Second)
	short, weekly := now.Add(time.Hour), now.Add(time.Hour*24*6)
	f := Facts{Source: base.Source, ObservedAt: now, State: "stopped", Milestones: []string{"backend-ready"}, Quota: []Crossing{
		{Window: "short", PreviousBPS: 5500, CurrentBPS: 5000, PreviousAt: a, CurrentAt: b, PreviousReset: short, CurrentReset: short},
		{Window: "weekly", PreviousBPS: 3800, CurrentBPS: 2999, PreviousAt: a, CurrentAt: b, PreviousReset: weekly, CurrentReset: weekly},
	}}
	for _, tc := range []struct {
		name, why string
		match     bool
		change    func(*Spec, *Facts)
	}{
		{"all-three-exact", "trigger_matched_not_permission", true, func(_ *Spec, _ *Facts) {}},
		{"off", "rules_off", false, func(s *Spec, _ *Facts) { s.Rules = Rules{} }},
		{"stopped", "trigger_matched_not_permission", true, func(s *Spec, _ *Facts) { s.Rules = Rules{Match: "all", Conditions: []Rule{{Kind: "source-stopped"}}} }},
		{"failed", "trigger_matched_not_permission", true, func(s *Spec, f *Facts) {
			s.Rules = Rules{Match: "all", Conditions: []Rule{{Kind: "source-failed"}}}
			f.State = "failed"
		}},
		{"running-is-not-stopped", "conditions_not_matched", false, func(s *Spec, f *Facts) {
			s.Rules = Rules{Match: "any", Conditions: []Rule{{Kind: "source-stopped"}}}
			f.State = "running"
		}},
		{"too-old-identity", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.ObservedAt = now.Add(-3 * time.Minute) }},
		{"wrong-model", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.Source.Model = "different" }},
		{"wrong-account", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.Source.Account = "different" }},
		{"invalid-state", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.State = "untrusted" }},
		{"unconfirmed-milestone", "conditions_not_matched", false, func(_ *Spec, f *Facts) { f.Milestones = nil }},
		{"weekly-missing-all", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.Quota = f.Quota[:1] }},
		{"weekly-missing-any", "unknown_blocks_execution", false, func(s *Spec, f *Facts) { s.Rules.Match = "any"; f.Quota = f.Quota[:1] }},
		{"weekly-ambiguous", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.Quota = append(f.Quota, f.Quota[1]) }},
		{"quota-malformed", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.Quota[1].CurrentBPS = -1 }},
		{"quota-reset-rolled", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.Quota[1].CurrentReset = weekly.Add(time.Hour) }},
		{"quota-stale", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.Quota[1].PreviousAt = now.Add(-time.Hour) }},
		{"quota-expired-reset", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.Quota[1].PreviousReset = now; f.Quota[1].CurrentReset = now }},
		{"same-time-is-not-crossing", "unknown_blocks_execution", false, func(_ *Spec, f *Facts) { f.Quota[1].PreviousAt = f.Quota[1].CurrentAt }},
		{"below-at-both-observations", "conditions_not_matched", false, func(_ *Spec, f *Facts) { f.Quota[0].PreviousBPS = 4800; f.Quota[0].CurrentBPS = 4700 }},
		{"wrong-side-of-threshold", "conditions_not_matched", false, func(_ *Spec, f *Facts) { f.Quota[0].CurrentBPS = 5001 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, f := base, f
			f.Quota = append([]Crossing(nil), f.Quota...)
			tc.change(&s, &f)
			p := judge(s, f, now)
			if p.Matched != tc.match || p.Why != tc.why {
				t.Fatalf("unexpected grade %+v", p)
			}
			if tc.why == "unknown_blocks_execution" {
				found := false
				for _, d := range p.Decisions {
					found = found || d.Outcome == "unknown" && d.Why != ""
				}
				if !found {
					t.Fatal("unknown trigger must identify why")
				}
			}
		})
	}
}

func TestTypedRulesRejectAmbiguousOrOutOfRangeValues(t *testing.T) {
	for _, rr := range []Rules{
		{Match: "none", Conditions: []Rule{{Kind: "source-stopped"}}},
		{Match: "all", Conditions: []Rule{{Kind: "milestone", Name: "unscoped\nrule"}}},
		{Match: "all", Conditions: []Rule{{Kind: "quota-crossing", Window: "monthly", BelowBPS: 5000}}},
		{Match: "all", Conditions: []Rule{{Kind: "quota-crossing", Window: "short", BelowBPS: 10000}}},
		{Match: "any", Conditions: []Rule{{Kind: "quota-crossing", Window: "short", BelowBPS: -1}}},
		{Match: "any", Conditions: []Rule{{Kind: "source-stopped"}, {Kind: "source-stopped"}}},
		{Match: "all", Conditions: []Rule{{Kind: "source-failed", Window: "weekly"}}},
		{Match: "all", Conditions: []Rule{{Kind: "free-form prompt"}}},
	} {
		if e := rr.validate(); e == nil {
			t.Fatalf("accepted malformed rules %+v", rr)
		}
	}
}
