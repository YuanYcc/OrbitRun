// SPDX-License-Identifier: AGPL-3.0-only
package personalai

import (
	"context"
	"math"
	"sync/atomic"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
)

func (s *Store) AwayRun(ctx context.Context, id string, executor AwayExecutor) (AwayState, error) {
	if executor == nil {
		return AwayState{}, ErrBlocked
	}
	for {
		v, e := s.AwayStatus(ctx, id)
		if e != nil || v.Status != "queued" {
			return v, e
		}
		idx := -1
		for i, st := range v.Steps {
			if st.Status == "queued" {
				idx = i
				break
			}
		}
		if idx < 0 {
			return v, ErrState
		}
		if v.StartedSteps >= v.Limits.MaxSteps {
			return s.awayHalt(ctx, v, "step_limit")
		}
		st := v.Steps[idx]
		if e := s.awayCheckDraft(ctx, st); e != nil {
			return s.awayHalt(ctx, v, "draft_changed_or_unavailable")
		}
		remaining := *v.Limits.BudgetMicros - v.SpentMicros
		if remaining < 0 {
			return s.awayHalt(ctx, v, "budget_limit")
		}
		run, cancel := context.WithDeadline(ctx, v.Deadline)
		lease, e := executor.Reserve(run, st, remaining, v.Deadline)
		if e != nil || lease == nil {
			cancel()
			if lease != nil {
				lease.Release()
			}
			return s.awayHalt(ctx, v, "hard_budget_unavailable")
		}
		cap := lease.CapMicros()
		if cap < 0 || cap > remaining {
			cancel()
			lease.Release()
			return s.awayHalt(ctx, v, "budget_limit")
		}
		if context.Cause(run) != nil || !s.now().Before(v.Deadline) {
			cancel()
			lease.Release()
			return s.awayHalt(ctx, v, "timeout")
		}
		v.Status = "running"
		v.Steps[idx].Status = "starting"
		v.Steps[idx].ReservedMicros = &cap
		v.UnsettledMicros = cap
		v.StartedSteps++
		ok, e := s.awaySave(ctx, v, true)
		if e != nil || !ok {
			cancel()
			lease.Release()
			if e != nil {
				return v, e
			}
			return s.AwayStatus(ctx, id)
		}
		expected := v.seq + 1
		var attempted, permitted, ackAttempted, acked atomic.Bool
		permit := func() error {
			if !attempted.CompareAndSwap(false, true) {
				return ErrState
			}
			if context.Cause(run) != nil || !s.now().Before(v.Deadline) {
				return ErrBlocked
			}
			if e := s.awayCheckDraft(run, st); e != nil {
				return e
			}
			current, e := s.awayLoad(run, id)
			if e != nil || current.seq != expected || current.Status != "running" {
				return ErrBlocked
			}
			// Durable atomic conditional write is the send edge: revision, enabled
			// state and possible revoke are rechecked on the same locked row.
			ok, e := s.awaySave(run, current, true)
			if e != nil || !ok {
				return ErrBlocked
			}
			permitted.Store(true)
			return nil
		}
		started := func(actual dispatchplan.Target) error {
			if !permitted.Load() || actual != st.Target || !ackAttempted.CompareAndSwap(false, true) {
				return ErrBlocked
			}
			current, e := s.awayLoad(run, id)
			if e != nil || current.seq != expected+1 || current.Status != "running" || current.Steps[idx].Status != "starting" {
				return ErrBlocked
			}
			current.Steps[idx].Status = "running"
			current.Steps[idx].ActualModel = actual.Model
			ok, e := s.awaySave(run, current, true)
			if e != nil || !ok {
				return ErrBlocked
			}
			acked.Store(true) // only after the durable, revision-bound write
			return nil
		}

		completed := make(chan awayCompleted, 1)
		go func() {
			receipt, err := lease.Start(run, permit, started)
			if !permitted.Load() {
				lease.Release()
			}
			completed <- awayCompleted{receipt: receipt, err: err, permitted: permitted.Load(), acked: acked.Load(), returned: true}
		}()
		ticker := time.NewTicker(25 * time.Millisecond)
		var reply awayCompleted
		var reason string
		waiting := true
		for waiting {
			select {
			case reply = <-completed:
				waiting = false
			case <-ticker.C:
				observed, e := s.AwayStatus(run, id)
				if e != nil {
					reason = "state_unavailable"
					waiting = false
				} else if observed.Status != "running" {
					reason = observed.Reason
					waiting = false
				}
			case <-run.Done():
				reason = "timeout"
				if ctx.Err() != nil {
					reason = "runner_cancelled"
				}
				waiting = false
			}
		}
		ticker.Stop()
		cancel()
		if reason != "" {
			// Ask the native host to stop via context. Do not release an uncertain
			// hold or send again when cancellation acknowledgement is missing.
			timer := time.NewTimer(750 * time.Millisecond)
			select {
			case reply = <-completed:
			case <-timer.C:
			}
			timer.Stop()
		}
		finalCtx, finish := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		result, e := s.awayFinish(finalCtx, id, idx, cap, reply, reason)
		finish()
		if e != nil || result.Status != "queued" {
			return result, e
		}
	}
}

type awayCompleted struct {
	receipt   AwayReceipt
	err       error
	permitted bool
	acked     bool
	returned  bool
}

func (s *Store) awayCheckDraft(ctx context.Context, st AwayStep) error {
	d, e := s.src.Snapshot(ctx, st.Draft)
	if e != nil {
		return e
	}
	if d.ID != st.Draft || d.Revision != st.DraftRevision || d.InputHash != st.InputHash ||
		d.VerifyHash != st.VerifyHash || d.Workspace != st.Workspace || d.Candidate.Target != st.Target ||
		!d.Pending || d.Queued || !d.Binding || len(d.Blocks) > 0 {
		return ErrBlocked
	}
	return nil
}
func (s *Store) awayHalt(ctx context.Context, v AwayState, reason string) (AwayState, error) {
	awayStop(&v, reason)
	ok, e := s.awaySave(ctx, v, false)
	if e != nil {
		return v, e
	}
	if !ok {
		return s.AwayStatus(ctx, v.PlanID)
	}
	return v, nil
}
func (s *Store) awayFinish(ctx context.Context, id string, i int, cap int64, c awayCompleted, reason string) (AwayState, error) {
	for range 5 {
		v, e := s.AwayStatus(ctx, id)
		if e != nil {
			return v, e
		}
		if v.Status != "running" && v.Status != "stopping" {
			return v, ErrState
		}
		st := &v.Steps[i]
		if st.Status != "starting" && st.Status != "running" && st.Status != "stopping" {
			return v, ErrState
		}
		r := c.receipt
		unsent := c.returned && !c.permitted
		terminal := c.permitted && r.Terminal && r.Target == st.Target && r.VerifierDigest == st.VerifyHash
		known := terminal && r.CostMicros != nil && *r.CostMicros >= 0
		if terminal {
			st.ActualModel = r.Target.Model
			phase, result, e := s.src.Outcome(ctx, st.Draft)
			if e == nil && result != nil && ((phase == "completed" && *result) || (phase == "failed" && !*result)) {
				st.VerificationKnown = true
				st.Verified = *result
			}
		}
		if unsent {
			v.UnsettledMicros = 0
		}
		if known {
			st.CostMicros = r.CostMicros
			if *r.CostMicros > math.MaxInt64-v.SpentMicros {
				v.SpentMicros = math.MaxInt64
			} else {
				v.SpentMicros += *r.CostMicros
			}
			v.UnsettledMicros = 0
		}
		if v.Reason != "" {
			reason = v.Reason
		}
		if reason == "" && (!known || !c.acked || c.err != nil || !st.Verified || *r.CostMicros > cap) {
			switch {
			case known && *r.CostMicros > cap:
				reason = "budget_breach"
			case terminal && !known:
				reason = "charge_unsettled"
			case unsent:
				reason = "start_rejected"
			case !known:
				reason = "outcome_unconfirmed"
			case !c.acked:
				reason = "start_unconfirmed"
			case !st.VerificationKnown:
				reason = "verification_unconfirmed"
			case !st.Verified:
				reason = "verification_failed"
			default:
				reason = "executor_error"
			}
		}
		st.Status = "verified"
		if reason != "" {
			st.Status = "stopped"
			if !terminal && !unsent {
				st.Status = "stop_unconfirmed"
			} else if !known && !unsent {
				st.Status = "settlement_unconfirmed"
			}
			awayStop(&v, reason)
			if !known && !unsent {
				v.Status = st.Status
			}
		} else if i+1 == len(v.Steps) {
			v.Status = "completed"
		} else {
			v.Status = "queued"
		}
		ok, e := s.awaySave(ctx, v, reason == "")
		if e != nil {
			return v, e
		}
		if ok {
			return v, nil
		}
	}
	return AwayState{}, ErrState
}
