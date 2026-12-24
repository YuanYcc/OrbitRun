// SPDX-License-Identifier: AGPL-3.0-only
package personalai

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
)

type awayFixtureLease struct {
	cap   int64
	step  AwayStep
	start func(context.Context, func() error, func(dispatchplan.Target) error, AwayStep) (AwayReceipt, error)
}

func (l awayFixtureLease) CapMicros() int64 { return l.cap }
func (l awayFixtureLease) Release()         {}
func (l awayFixtureLease) Start(c context.Context, p func() error, a func(dispatchplan.Target) error) (AwayReceipt, error) {
	return l.start(c, p, a, l.step)
}

type awayFixtureHost struct {
	cap   int64
	start func(context.Context, func() error, func(dispatchplan.Target) error, AwayStep) (AwayReceipt, error)
}

func (h awayFixtureHost) Reserve(_ context.Context, s AwayStep, _ int64, _ time.Time) (AwayLease, error) {
	return awayFixtureLease{h.cap, s, h.start}, nil
}
func awayFixture(t *testing.T) (storeFixture, Saved, AwayLimits) {
	t.Helper()
	f := storeSetup(t)
	now := time.Now()
	f.s.now = func() time.Time { return now }
	for k, d := range f.src.drafts {
		d.PriceObservedAt = now
		for i := range d.Candidate.Samples {
			d.Candidate.Samples[i].ObservedAt = now
			d.Candidate.Samples[i].ResetsAt = now.Add(time.Hour)
		}
		f.src.drafts[k] = d
	}
	if e := f.s.SetEnabled(f.ctx, true); e != nil {
		t.Fatal(e)
	}
	v, e := f.s.Create(f.ctx, f.blue, f.policy)
	if e != nil {
		t.Fatal(e)
	}
	budget := int64(0)
	return f, v, AwayLimits{BudgetMicros: &budget, ModelDraftIDs: []string{f.policy.Drafts["inspect"][0], f.policy.Drafts["verify"][0]}, Minutes: 1, MaxSteps: 2, StopOnFailure: true}
}
func authorizeAway(t *testing.T, f storeFixture, p Saved, l AwayLimits) {
	t.Helper()
	a, e := f.s.AwayAuthorize(f.ctx, p.ID, p.Revision, p.Fingerprint, l)
	if e != nil || a.Status != "queued" {
		t.Fatal(a, e)
	}
}
func TestAwayBudgetStopsBeforeStart(t *testing.T) {
	f, p, l := awayFixture(t)
	authorizeAway(t, f, p, l)
	var starts int
	h := awayFixtureHost{cap: 1, start: func(context.Context, func() error, func(dispatchplan.Target) error, AwayStep) (AwayReceipt, error) {
		starts++
		return AwayReceipt{}, nil
	}}
	a, e := f.s.AwayRun(f.ctx, p.ID, h)
	if e != nil || a.Status != "stopped" || a.Reason != "budget_limit" || starts != 0 || a.StartedSteps != 0 {
		t.Fatal(a, starts, e)
	}
}
func TestAwayVerificationStopsLaterSteps(t *testing.T) {
	f, p, l := awayFixture(t)
	authorizeAway(t, f, p, l)
	var starts atomic.Int32
	h := awayFixtureHost{start: func(ctx context.Context, p func() error, a func(dispatchplan.Target) error, s AwayStep) (AwayReceipt, error) {
		if e := p(); e != nil {
			return AwayReceipt{}, e
		}
		if e := a(s.Target); e != nil {
			return AwayReceipt{}, e
		}
		starts.Add(1)
		f.src.phase, f.src.verificationKnown = "failed", true
		zero := int64(0)
		return AwayReceipt{Target: s.Target, VerifierDigest: s.VerifyHash, CostMicros: &zero, Terminal: true}, nil
	}}
	a, e := f.s.AwayRun(f.ctx, p.ID, h)
	if e != nil || starts.Load() != 1 || a.Status != "stopped" || a.Reason != "verification_failed" || !a.Steps[0].VerificationKnown || a.Steps[0].Verified || a.Steps[1].Status != "not_started" {
		t.Fatal(a, e)
	}
	// Reopening the persistent ledger must retain negative evidence, not
	// reconstruct a success or treat it as missing.
	reopened, err := New(f.ctx, f.db, f.src, f.q)
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := reopened.AwayStatus(f.ctx, p.ID)
	if err != nil || persisted.Status != "stopped" || !persisted.Steps[0].VerificationKnown || persisted.Steps[0].Verified || persisted.Steps[1].Status != "not_started" {
		t.Fatal(persisted, err)
	}
}
func TestAwayRevokeActiveStopsLaterSteps(t *testing.T) {
	f, p, l := awayFixture(t)
	authorizeAway(t, f, p, l)
	began := make(chan struct{})
	h := awayFixtureHost{start: func(ctx context.Context, p func() error, a func(dispatchplan.Target) error, s AwayStep) (AwayReceipt, error) {
		if e := p(); e != nil {
			return AwayReceipt{}, e
		}
		if e := a(s.Target); e != nil {
			return AwayReceipt{}, e
		}
		close(began)
		<-ctx.Done()
		return AwayReceipt{}, ctx.Err()
	}}
	type result struct {
		a AwayState
		e error
	}
	done := make(chan result, 1)
	go func() { a, e := f.s.AwayRun(f.ctx, p.ID, h); done <- result{a, e} }()
	select {
	case <-began:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not start")
	}
	observed, e := f.s.AwayStatus(f.ctx, p.ID)
	if e != nil || observed.Steps[0].Status != "running" || observed.Steps[0].ActualModel != "model-1" {
		t.Fatal(observed, e)
	}
	if _, e := f.s.AwayRevoke(f.ctx, p.ID, p.Revision+1, p.Fingerprint); !errors.Is(e, ErrReview) {
		t.Fatal(e)
	}
	a, e := f.s.AwayRevoke(f.ctx, p.ID, p.Revision, p.Fingerprint)
	if e != nil || a.Status != "stopping" {
		t.Fatal(a, e)
	}
	select {
	case r := <-done:
		if r.e != nil || r.a.Status != "stop_unconfirmed" || r.a.Reason != "revoked" || r.a.StartedSteps != 1 || r.a.Steps[1].Status != "not_started" {
			t.Fatal(r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stop not signaled")
	}
}
func TestAwayReplanInvalidatesGrantAndNoHostDoesNotStart(t *testing.T) {
	f, p, l := awayFixture(t)
	authorizeAway(t, f, p, l)
	if _, e := f.s.AwayRun(f.ctx, p.ID, nil); !errors.Is(e, ErrBlocked) {
		t.Fatal(e)
	}
	if _, e := f.s.Replan(f.ctx, p.ID, p.Revision); e != nil {
		t.Fatal(e)
	}
	a, e := f.s.AwayRun(f.ctx, p.ID, awayFixtureHost{})
	if e != nil || a.Status != "stopped" || a.Reason != "authorization_invalid" || a.StartedSteps != 0 {
		t.Fatal(a, e)
	}
}
func TestAwayRunsVerifiedDAGInOrder(t *testing.T) {
	f, p, l := awayFixture(t)
	authorizeAway(t, f, p, l)
	var ran []string
	h := awayFixtureHost{start: func(ctx context.Context, p func() error, a func(dispatchplan.Target) error, s AwayStep) (AwayReceipt, error) {
		if e := p(); e != nil {
			return AwayReceipt{}, e
		}
		if e := p(); !errors.Is(e, ErrState) {
			return AwayReceipt{}, errors.New("second send permitted")
		}
		if e := a(s.Target); e != nil {
			return AwayReceipt{}, e
		}
		ran = append(ran, s.Step)
		f.src.phase = "completed"
		f.src.verified = true
		z := int64(0)
		return AwayReceipt{Target: s.Target, VerifierDigest: s.VerifyHash, CostMicros: &z, Terminal: true}, nil
	}}
	a, e := f.s.AwayRun(f.ctx, p.ID, h)
	if e != nil || a.Status != "completed" || len(ran) != 2 || ran[0] != "inspect" || ran[1] != "verify" || a.Steps[1].ActualModel != "model-2" || !a.Steps[1].Verified {
		t.Fatal(a, ran, e)
	}
}

func TestAwayUnknownSettlementKeepsOriginalReservation(t *testing.T) {
	f, p, l := awayFixture(t)
	limit := int64(100)
	l.BudgetMicros = &limit
	f.policy.BudgetMicros = 100
	var e error
	p, e = f.s.Create(f.ctx, f.blue, f.policy)
	if e != nil {
		t.Fatal(e)
	}
	authorizeAway(t, f, p, l)
	n := 0
	h := awayFixtureHost{cap: 80, start: func(ctx context.Context, p func() error, a func(dispatchplan.Target) error, s AwayStep) (AwayReceipt, error) {
		if e := p(); e != nil {
			return AwayReceipt{}, e
		}
		n++
		return AwayReceipt{Target: s.Target, VerifierDigest: s.VerifyHash, Terminal: true}, nil
	}}
	v, e := f.s.AwayRun(f.ctx, p.ID, h)
	if e != nil || n != 1 || v.Status != "settlement_unconfirmed" || v.UnsettledMicros != 80 ||
		v.Steps[0].CostMicros != nil || v.Steps[1].Status != "not_started" {
		t.Fatal(v, e)
	}
	renewed, e := f.s.Replan(f.ctx, p.ID, p.Revision)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.AwayAuthorize(f.ctx, renewed.ID, renewed.Revision, renewed.Fingerprint, l); !errors.Is(e, ErrState) {
		t.Fatal(e)
	}
	if _, e = f.s.AwayRun(f.ctx, p.ID, h); e != nil || n != 1 {
		t.Fatal(n, e)
	}
}

func TestAwayTimeoutBeforeFirstSend(t *testing.T) {
	f, p, l := awayFixture(t)
	authorizeAway(t, f, p, l)
	now := f.s.now()
	f.s.now = func() time.Time { return now.Add(time.Duration(l.Minutes) * time.Minute) }
	v, e := f.s.AwayRun(f.ctx, p.ID, awayFixtureHost{})
	if e != nil || v.Status != "stopped" || v.Reason != "timeout" || v.StartedSteps != 0 {
		t.Fatal(v, e)
	}
}

func TestAwayRejectedBeforePermitClearsUnusedHold(t *testing.T) {
	f, p, l := awayFixture(t)
	authorizeAway(t, f, p, l)
	host := awayFixtureHost{start: func(context.Context, func() error, func(dispatchplan.Target) error, AwayStep) (AwayReceipt, error) {
		return AwayReceipt{}, ErrBlocked
	}}
	v, e := f.s.AwayRun(f.ctx, p.ID, host)
	if e != nil || v.Status != "stopped" || v.Reason != "start_rejected" || v.Steps[0].ActualModel != "" || v.UnsettledMicros != 0 {
		t.Fatal(v, e)
	}
}

// Even a matching terminal/cost/pass receipt cannot replace the durable
// start ACK required for a later DAG step. Cost is still settled accurately.
func TestAwayStopsWithoutDurableStartAcknowledgement(t *testing.T) {
	f, p, l := awayFixture(t)
	authorizeAway(t, f, p, l)
	var starts int
	h := awayFixtureHost{start: func(ctx context.Context, permit func() error, ack func(dispatchplan.Target) error, s AwayStep) (AwayReceipt, error) {
		if e := permit(); e != nil {
			return AwayReceipt{}, e
		}
		starts++
		f.src.phase, f.src.verified = "completed", true
		zero := int64(0)
		return AwayReceipt{Target: s.Target, VerifierDigest: s.VerifyHash, CostMicros: &zero, Terminal: true}, nil
	}}
	v, e := f.s.AwayRun(f.ctx, p.ID, h)
	if e != nil || starts != 1 || v.Status != "stopped" || v.Reason != "start_unconfirmed" || v.Steps[0].CostMicros == nil || v.Steps[1].Status != "not_started" {
		t.Fatal(v, e)
	}
}

func TestAwayUnknownVerifierIsNotFailure(t *testing.T) {
	f, p, l := awayFixture(t)
	authorizeAway(t, f, p, l)
	h := awayFixtureHost{start: func(ctx context.Context, permit func() error, ack func(dispatchplan.Target) error, s AwayStep) (AwayReceipt, error) {
		if e := permit(); e != nil {
			return AwayReceipt{}, e
		}
		if e := ack(s.Target); e != nil {
			return AwayReceipt{}, e
		}
		f.src.phase = "verifying"
		zero := int64(0)
		return AwayReceipt{Target: s.Target, VerifierDigest: s.VerifyHash, CostMicros: &zero, Terminal: true}, nil
	}}
	v, e := f.s.AwayRun(f.ctx, p.ID, h)
	if e != nil || v.Status != "stopped" || v.Reason != "verification_unconfirmed" || v.Steps[0].VerificationKnown || v.Steps[1].Status != "not_started" {
		t.Fatal(v, e)
	}
}
