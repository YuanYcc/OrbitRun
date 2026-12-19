// SPDX-License-Identifier: AGPL-3.0-only
package personalai

import (
	"encoding/json"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"reflect"
	"strings"
	"testing"
	"time"
)

var moment = time.Unix(1800000000, 0)

func id(n string) string { return strings.Repeat(n, 32) }
func fixture(key, platform, account, model string, price int64, remaining int) Draft {
	target := dispatchplan.Target{Platform: platform, Account: account, Model: model}
	return Draft{RequiredContext: 64, PriceObservedAt: moment, ID: id(key), Revision: 1, Pending: true, InputHash: strings.Repeat("0", 64), VerifyHash: strings.Repeat("1", 64), Workspace: "fixture", Binding: true,
		Candidate: dispatchplan.Candidate{Target: target, Healthy: true, CanStart: true, ChargeKnown: true, EstimatedChargeMicros: price, ApplicableLimitsKnown: true, MaxContextTokens: 16000, Capabilities: []string{"read-only-native-turn", "analysis", "editorial", "review"},
			Windows: []dispatchplan.WindowRule{{ID: "five-hour", FloorBPS: 2000, EstimatedBPS: 1000, EstimateKnown: true, ReserveBPS: 1500}}, Samples: []dispatchplan.WindowSample{{ID: "five-hour", Target: target, ObservedAt: moment, ResetsAt: moment.Add(time.Hour), RemainingBPS: remaining}}}}
}
func solo() Blueprint {
	return Blueprint{Version: 1, Steps: []Step{{ID: "inspect", Role: "analyze", ContextTokens: 1000, Priority: 50}}}
}
func TestCostCapabilityPermissionAndMasking(t *testing.T) {
	a := fixture("a", "codex", "own", "model-1", 10, 9000)
	a.Candidate.Preference = 20
	b := fixture("b", "claude-code", "work", "model-2", 3, 7000)
	c := fixture("c", "codex", "other", "model-3", 0, 9500)
	ds := map[string]Draft{a.ID: a, b.ID: b, c.ID: c}
	p := Policy{Drafts: map[string][]string{"inspect": {a.ID, b.ID}}, BudgetMicros: 13}
	r, e := Evaluate(solo(), p, ds, moment)
	if e != nil || r.Steps[0].Selected != b.ID || r.EstimatedMicros != 3 || r.Queueable {
		t.Fatal(r, e)
	}
	for _, s := range r.Steps[0].Options {
		if s.ID == c.ID {
			t.Fatal("unauthorized draft leaked")
		}
	}
	p.BudgetMicros = 0
	r, e = Evaluate(solo(), p, ds, moment)
	if e != nil || r.Steps[0].Selected != "" {
		t.Fatal(r, e)
	}
	b.Candidate.EstimatedChargeMicros = 0
	b.Candidate.Capabilities = []string{"review", "read-only-native-turn"}
	ds[b.ID] = b
	r, _ = Evaluate(solo(), p, ds, moment)
	if r.Steps[0].Selected != "" {
		t.Fatal(r)
	}
	b.Candidate.Capabilities = []string{"analysis", "read-only-native-turn"}
	ds[b.ID] = b
	r, _ = Evaluate(solo(), p, ds, moment)
	if !r.Queueable {
		t.Fatal(r)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), b.VerifyHash) || strings.Contains(string(raw), b.InputHash) {
		t.Fatal("content fingerprint leaked")
	}
}
func TestDAGAndReproducibleRanking(t *testing.T) {
	a := fixture("a", "codex", "local", "model-1", 0, 5000)
	b := fixture("b", "claude-code", "local", "model-2", 0, 7000)
	p := Policy{Drafts: map[string][]string{"inspect": {a.ID, b.ID}}}
	r, _ := Evaluate(solo(), p, map[string]Draft{a.ID: a, b.ID: b}, moment)
	p.Drafts["inspect"] = []string{b.ID, a.ID}
	q, _ := Evaluate(solo(), p, map[string]Draft{b.ID: b, a.ID: a}, moment)
	if r.Steps[0].Selected != b.ID || !reflect.DeepEqual(r, q) {
		t.Fatal(r, q)
	}
	for _, steps := range [][]Step{{{ID: "a", Role: "review", DependsOn: []string{"b"}}, {ID: "b", Role: "review", DependsOn: []string{"a"}}}, {{ID: "a", Role: "shell"}}, {{ID: "a", Role: "review", DependsOn: []string{"missing"}}}} {
		if _, e := Evaluate(Blueprint{Version: 1, Steps: steps}, Policy{}, nil, moment); e == nil {
			t.Fatal(steps)
		}
	}
}

func TestConservativeWholeDAGBudgetAndSharedAccount(t *testing.T) {
	a := fixture("a", "codex", "owner", "exact-1", 5, 6000)
	b := fixture("b", "codex", "owner", "exact-2", 5, 6000)
	second := Step{ID: "verify", Role: "verify", Priority: 1, ContextTokens: 50, DependsOn: []string{"inspect"}}
	blue := solo()
	blue.Steps = append(blue.Steps, second)
	b.Candidate.Capabilities = append(b.Candidate.Capabilities, "verification")
	ds := map[string]Draft{a.ID: a, b.ID: b}
	p := Policy{BudgetMicros: 9, Drafts: map[string][]string{"inspect": {a.ID}, "verify": {b.ID}}}
	r, _ := Evaluate(blue, p, ds, moment)
	if r.EstimatedMicros != 5 || r.Steps[1].Selected != "" {
		t.Fatal(r)
	}
	p.BudgetMicros = 10
	a.Candidate.Windows[0].EstimatedBPS = 4000
	b.Candidate.Windows[0].EstimatedBPS = 2000
	ds[a.ID] = a
	ds[b.ID] = b
	r, _ = Evaluate(blue, p, ds, moment)
	if r.Steps[0].Selected != a.ID || r.Steps[1].Selected != "" {
		t.Fatal(r)
	}
	if !strings.Contains(r.Steps[1].Options[0].Reasons[0], "reserve") {
		t.Fatal(r)
	}
}
func TestBoundaries(t *testing.T) {
	a := fixture("a", "codex", "me", "exact-1", 0, 9000)
	b := fixture("b", "codex", "other", "exact-2", 0, 8000)
	ds := map[string]Draft{a.ID: a, b.ID: b}
	p := Policy{Drafts: map[string][]string{"inspect": {a.ID, b.ID}}}
	r, _ := Evaluate(solo(), p, ds, moment)
	if r.Queueable || r.ManualQueueable || r.Steps[0].Options[0].Reasons[0] != "account_selection_required" {
		t.Fatal(r)
	}
	b.Candidate.Target = a.Candidate.Target
	ds[b.ID] = b
	r, _ = Evaluate(solo(), p, ds, moment)
	if r.Queueable || r.Steps[0].Options[0].Reasons[0] != "ambiguous_target" {
		t.Fatal(r)
	}
	b.InputHash = strings.Repeat("2", 64)
	ds[b.ID] = b
	r, _ = Evaluate(solo(), p, ds, moment)
	if r.Steps[0].Reasons[0] != "alternatives_not_equivalent" {
		t.Fatal(r)
	}
	p.Drafts["inspect"] = []string{a.ID}
	for _, mutate := range []func(*Draft){
		func(d *Draft) { d.Candidate.Samples[0].ObservedAt = moment.Add(-3 * time.Minute) },
		func(d *Draft) { d.Candidate.Samples[0].ObservedAt = moment.Add(time.Second) },
		func(d *Draft) { d.Candidate.Samples[0].ResetsAt = moment },
		func(d *Draft) { d.Candidate.Samples = nil },
		func(d *Draft) { d.Candidate.Windows = nil },
		func(d *Draft) { d.Candidate.Capabilities = nil },
		func(d *Draft) { d.Candidate.ApplicableLimitsKnown = false },
		func(d *Draft) { d.Candidate.MaxContextTokens = 2 },
		func(d *Draft) { d.Candidate.ChargeKnown = false },
		func(d *Draft) { d.Binding = false }, func(d *Draft) { d.Queued = true }, func(d *Draft) { d.VerifyHash = "" }, func(d *Draft) { d.Pending = false },
	} {
		d := fixture("a", "codex", "me", "exact-1", 0, 9000)
		mutate(&d)
		ds[d.ID] = d
		r, e := Evaluate(solo(), p, ds, moment)
		if e != nil || r.Queueable || r.Steps[0].Selected != "" {
			t.Fatal(r, e)
		}
	}
	for _, i := range []Blueprint{
		{Version: 1, Steps: []Step{{ID: "s1", Role: "review", ContextTokens: 1, DependsOn: []string{"s2"}}, {ID: "s2", Role: "review", ContextTokens: 1, DependsOn: []string{"s1"}}}},
		{Version: 1, Steps: []Step{{ID: "s1", Role: "review", ContextTokens: 1, DependsOn: []string{"s2"}}}},
		{Version: 1, Steps: []Step{{ID: "s1", Role: "review", ContextTokens: 1, IndependentOf: "s2"}}},
		{Version: 1, Steps: []Step{{ID: "s1", Role: "shell", ContextTokens: 1}}},
		{Version: 1, Steps: []Step{{ID: "not-a-content-channel", Role: "review", ContextTokens: 1}}},
	} {
		if _, e := Evaluate(i, Policy{}, nil, moment); e == nil {
			t.Fatal(i)
		}
	}
}
func TestNoImplicitSubstitutionIndependentOrOffline(t *testing.T) {
	b := solo()
	b.Steps = append(b.Steps, Step{ID: "review", Role: "review", ContextTokens: 64, DependsOn: []string{"inspect"}, IndependentOf: "inspect"})
	d := fixture("a", "codex", "one", "exact-1", 0, 8000)
	e := fixture("b", "codex", "one", "exact-1", 0, 8000)
	ds := map[string]Draft{d.ID: d, e.ID: e}
	p := Policy{Drafts: map[string][]string{"inspect": {d.ID}, "review": {e.ID}}}
	r, err := Evaluate(b, p, ds, moment)
	if err != nil || r.Queueable || r.ManualQueueable {
		t.Fatal(r, err)
	}
	e = fixture("b", "claude-code", "two", "exact-2", 0, 8000)
	e.Binding = false
	d.Binding = false
	ds[e.ID] = e
	ds[d.ID] = d
	r, _ = Evaluate(b, p, ds, moment)
	if r.Queueable || !r.ManualQueueable || r.Steps[1].Selected != "" || r.Steps[1].Manual != e.ID {
		t.Fatal(r)
	}
	e.Workspace = "different"
	ds[e.ID] = e
	r, _ = Evaluate(b, p, ds, moment)
	if r.ManualQueueable {
		t.Fatal(r)
	}
}

func TestPositivePriceFreshnessAndExplanations(t *testing.T) {
	a := fixture("a", "codex", "one", "model-1", 9, 8000)
	p := Policy{BudgetMicros: 9, Drafts: map[string][]string{"inspect": {a.ID}}}
	for _, at := range []time.Time{{}, moment.Add(time.Second), moment.Add(-5 * time.Minute)} {
		d := a
		d.PriceObservedAt = at
		r, e := Evaluate(solo(), p, map[string]Draft{d.ID: d}, moment)
		if e != nil || r.Steps[0].Selected != "" || r.EstimateComplete {
			t.Fatal(r, e)
		}
	}
	r, _ := Evaluate(solo(), p, map[string]Draft{a.ID: a}, moment)
	o := r.Steps[0].Options[0]
	if !r.EstimateComplete || o.QuoteMicros == nil || *o.QuoteMicros != 9 || o.HeadroomBPS == nil || *o.HeadroomBPS != 5500 || r.Queueable || r.ManualQueueable {
		t.Fatal(r)
	}
}

func TestUntrustedProposalCannotUnderstateContext(t *testing.T) {
	d := fixture("a", "codex", "one", "model-1", 0, 9000)
	d.RequiredContext = 80000
	p := Policy{Drafts: map[string][]string{"inspect": {d.ID}}}
	b := solo()
	b.Steps[0].ContextTokens = 1
	r, e := Evaluate(b, p, map[string]Draft{d.ID: d}, moment)
	if e != nil || r.Queueable || r.Steps[0].Options[0].Reasons[0] != "context_capacity_missing" {
		t.Fatal(r, e)
	}
}
