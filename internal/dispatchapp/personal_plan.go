// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
)

// PlanQuote is an adapter's conservative, local measurement/estimate for ONE
// immutable draft, exact choice and verifier. Capability labels come from the
// bound host profile. A model's proposed token count is never trusted as a cap.
type PlanQuote struct {
	Task, InputDigest, VerifierDigest string
	Choice                            Choice
	RequiredContext                   int64
	EstimatedBPS                      map[string]int
	ChargeMicros                      int64
	ObservedAt                        time.Time
}

// This optional extension is cache-only just like Resolver. No probing or
// inference is allowed when a caller asks for a suggestion. Not HTTP-supplied.
type PlanningQuoter interface {
	PlanQuote(context.Context, string, Choice, string, string) (PlanQuote, error)
}
type PlanningEvidence struct {
	Candidate       dispatchplan.Candidate
	Verifier        string
	RequiredContext int64
	PriceObservedAt time.Time
	Ready           Readiness
}

// PlanningSnapshot returns only a redacted local, read-only projection; never
// export a complete Profile (which holds executable, environment and paths).
func (s *Service) PlanningSnapshot(ctx context.Context, id string) (Task, PlanningEvidence, error) {
	t, e := s.Read(ctx, id)
	if e != nil {
		return Task{}, PlanningEvidence{}, e
	}
	var v PlanningEvidence
	e = s.db.QueryRowContext(ctx, "SELECT digest FROM dispatch_verifiers WHERE task=?", id).Scan(&v.Verifier)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return Task{}, PlanningEvidence{}, e
	}
	p, r := s.assess(ctx, t.Choice)
	v.Candidate, v.Ready = p.Candidate, r
	if !r.Eligible {
		return t, v, nil
	}
	if p.Binding.ID == "" || p.Binding.Executable == "" || p.Binding.Workspace == "" || !slices.Contains(p.Binding.ExactModels, t.Choice.Model) {
		v.Ready = blocked("exact_binding_missing")
		return t, v, nil
	}
	v.Ready = blocked("task_estimate_missing")
	host, ok := s.res.(PlanningQuoter)
	if !ok || v.Verifier == "" {
		return t, v, nil
	}
	q, e := host.PlanQuote(ctx, id, t.Choice, t.Digest, v.Verifier)
	now := time.Now()
	if e != nil || q.Task != id || q.InputDigest != t.Digest || q.VerifierDigest != v.Verifier || q.Choice != t.Choice || q.RequiredContext < 1 || q.RequiredContext > 1000000 || q.ChargeMicros != 0 || q.ObservedAt.IsZero() || q.ObservedAt.After(now) || now.Sub(q.ObservedAt) > 2*time.Minute || len(q.EstimatedBPS) != len(v.Candidate.Windows) {
		return t, v, nil
	}
	v.Candidate.Windows = slices.Clone(v.Candidate.Windows)
	for i, w := range v.Candidate.Windows {
		cost, ok := q.EstimatedBPS[w.ID]
		if !ok || cost < 0 || cost > 10000 {
			return t, v, nil
		}
		v.Candidate.Windows[i].EstimatedBPS = cost
		v.Candidate.Windows[i].EstimateKnown = true
	}
	v.Candidate.ChargeKnown = true
	v.Candidate.EstimatedChargeMicros = q.ChargeMicros
	v.RequiredContext = q.RequiredContext
	v.PriceObservedAt = q.ObservedAt
	v.Ready = r
	return t, v, nil
}
func (s *Service) PlanIn(ctx context.Context, tx *sql.Tx, entries []dispatchqueue.Entry) error {
	return s.queue.PlanIn(ctx, tx, entries)
}
