// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
)

// Only the local native owner supplies this evidence while holding the real
// leases and pipe. Advice cannot assert any of the observed facts, budget or
// user opt-in. In particular, there is no browser/model request shape for it.
type b3AutoEvidence struct {
	Advice b3Advice
	Source Facts
	Target dispatchplan.Candidate
}

type b3Advice struct {
	Pair, SourceRun string
	Destination     Target
	ObservedAt      time.Time
}

// A distinct, durable grant binds automatic sending to this reviewed pair
// and these particular runs. The existing endpoint/receipt grants are not it.
func b3AutoOptIn(v b3Intent) string {
	return hash([]any{"orbitrun:b3:automatic-opt-in:v1", v.Relay, v.Pair, v.SourceRun, v.DestTask, v.DestRun, v.Target, v.HostBinding})
}

func b3BudgetProof(v b3Intent, candidate dispatchplan.Candidate) string {
	return hash([]any{"orbitrun:b3:measured-budget:v1", v.Pair, v.SourceRun, v.DestTask, v.DestRun, candidate})
}

func checkB3AutoEvidence(v b3Intent, m meta, e b3AutoEvidence, now time.Time) error {
	a := e.Advice
	if a.Pair != v.Pair || a.SourceRun != v.SourceRun || a.Destination != v.Target || !fresh(a.ObservedAt, now) {
		return ErrApproval
	}
	if e.Source.State != "stopped" || !judge(m.spec, e.Source, now).Matched {
		return ErrBlocked
	}
	// The AI cannot expand the destination or fill in an unknown cost/window.
	// Keep this automatic edge on the independently enforced zero-charge
	// contract; the existing held-owner check still has to prove that cap.
	c := e.Target
	if m.spec.DestinationLimitMicros == nil || *m.spec.DestinationLimitMicros != 0 ||
		c.Target != v.Target.t() || len(c.Windows) == 0 || len(c.Windows) > 8 || len(c.Samples) != len(c.Windows) ||
		v.BudgetProof != b3BudgetProof(v, c) {
		return ErrBlocked
	}
	p := dispatchplan.Evaluate(planRequest(v.Target, 0), []dispatchplan.Candidate{c}, now)
	if len(p.Assessments) != 1 || !p.Assessments[0].Eligible {
		return ErrBlocked
	}
	return nil
}

// Bound the actual pipe write as well as the eligibility check. A target
// blocked at the instant its quota window resets must not receive the prompt.
func b3EvidenceExpires(e b3AutoEvidence, rules Rules) time.Time {
	horizon := e.Advice.ObservedAt.Add(2 * time.Minute)
	take := func(t time.Time) {
		if t.Before(horizon) {
			horizon = t
		}
	}
	take(e.Source.ObservedAt.Add(2 * time.Minute))
	for _, w := range e.Target.Samples {
		take(w.ObservedAt.Add(2 * time.Minute))
		take(w.ResetsAt)
	}
	for _, r := range rules.Conditions {
		if r.Kind != "quota-crossing" {
			continue
		}
		for _, q := range e.Source.Quota {
			if q.Window == r.Window {
				take(q.PreviousAt.Add(2 * time.Minute))
				take(q.CurrentAt.Add(2 * time.Minute))
				take(q.CurrentReset)
			}
		}
	}
	return horizon
}
