// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

func (s *Service) reply(ctx context.Context, id, why string, err error) (View, error) {
	v, e := s.Read(ctx, id)
	if e != nil {
		return v, errors.Join(err, e)
	}
	if why != "" {
		v.Reason = why
	}
	return v, err
}
func roleScope(p Spec, role string) (Target, int64) {
	if role == "source" {
		return p.Source, *p.SourceLimitMicros
	}
	return p.Destination, *p.DestinationLimitMicros
}
func (s *Service) binding(ctx context.Context, p Spec, role string) (binding, string, error) {
	if s.broker == nil {
		return binding{}, "no_supported_provider_contract", ErrBlocked
	}
	target, cap := roleScope(p, role)
	b, e := s.broker.bind(ctx, target, p.Workspace, cap)
	if e != nil {
		return binding{}, "no_supported_provider_contract", ErrBlocked
	}
	if ok, why := checkBinding(b, p, target, cap, s.now()); !ok {
		return binding{}, why, ErrBlocked
	}
	return b, "", nil
}
func (s *Service) launch(ctx context.Context, id string, m meta, st dispatchstate.Snapshot, role string, b binding) error {
	target, cap := roleScope(m.spec, role)
	var input []byte
	var e error
	if role == "source" {
		input, e = sourceInput(m.spec)
	} else {
		if len(m.envelope) == 0 || m.checksum == "" || st.CheckpointID != m.checksum {
			return ErrApproval
		}
		v, err := ExtractEnvelope(m.envelope)
		if err != nil || v.SHA256 != m.checksum {
			return ErrApproval
		}
		input = m.envelope
		var prior []byte
		var ack string
		if e = s.db.QueryRowContext(ctx, "SELECT observation,stop_id FROM relay_runs WHERE task=? AND role='source'", id).Scan(&prior, &ack); e != nil {
			return e
		}
		var proof receipt
		if json.Unmarshal(prior, &proof) != nil || proof.Key.Role != "source" || proof.Key.Task != id || proof.Key.Target != m.spec.Source || proof.Key.Workspace != m.spec.Workspace || !validateReceipt(proof, proof.Key) || ack == "" || proof.StopID != ack {
			return ErrUncertain
		}
	}
	if e != nil {
		return e
	}
	rid, e := nonce()
	if e != nil {
		return e
	}
	k := key{Task: id, Run: rid, Role: role, Target: target, Workspace: m.spec.Workspace, Binding: b.ID, InputDigest: sum(input), Cap: cap}
	flow := dispatchflow.Flow{State: reservation{s, b, k}, Driver: starter{s, b, k, input}}
	permit := dispatchflow.Permit{TaskID: id, WorkspaceID: k.Workspace, Target: target.t(), ExpiresAt: m.spec.ExpiresAt, Auto: true, AllowStart: true, AllowHandoff: role == "destination"}
	_, e = flow.Start(ctx, s.now(), planRequest(target, cap), []dispatchplan.Candidate{b.Candidate}, permit, id, k.Workspace, rid, st.Revision, true, st.CheckpointID)
	if errors.Is(e, dispatchflow.ErrUncertain) {
		return ErrUncertain
	}
	return e
}
func (s *Service) uncertain(ctx context.Context, id string, st dispatchstate.Snapshot) (View, error) {
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if st.Phase != dispatchstate.NeedsEvidence {
		_, _ = s.states.Apply(save, id, st.Revision, dispatchstate.ObserveUncertainRun, dispatchstate.Evidence{RunID: st.RunID})
	}
	return s.reply(save, id, "receipt_unconfirmed_read_only_reconcile_never_replay", ErrUncertain)
}
func release(ctx context.Context, tx *sql.Tx, k key, now time.Time) error {
	r, e := tx.ExecContext(ctx, "UPDATE dispatch_capacity SET finished_at=? WHERE platform=? AND account=? AND run=? AND finished_at IS NULL", now.UnixNano(), k.Target.Platform, k.Target.Account, k.Run)
	if e != nil {
		return e
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return ErrConflict
	}
	return nil
}

// Persist the unique stop request before calling the adapter. A lost reply, or
// a crash even BEFORE the call, cannot trigger a second stop or a second start.
func (s *Service) requestStop(ctx context.Context, r runner, match Preview) (runner, error) {
	if r.stopID != "" {
		if r.proof.StopID != r.stopID {
			return r, ErrUncertain
		}
		return r, nil
	}
	token, e := nonce()
	if e != nil {
		return r, e
	}
	var facts []byte
	if match.Matched {
		facts, _ = json.Marshal(struct {
			Observed Facts
			Decision Preview
		}{r.proof.Facts, match})
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return r, e
	}
	defer tx.Rollback()
	m, e := readMeta(ctx, tx, r.k.Task)
	if e != nil {
		return r, e
	}
	if !m.revoked && (!match.Matched || r.k.Role != "source" || authorized(r.k.Task, m, s.now(), true) != nil) {
		return r, ErrApproval
	}
	res, e := tx.ExecContext(ctx, "UPDATE relay_runs SET stop_id=?,trigger_fact=? WHERE task=? AND run=? AND stop_id=''", token, facts, r.k.Task, r.k.Run)
	if e != nil {
		return r, e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return r, ErrConflict
	}
	if e = tx.Commit(); e != nil {
		return r, e
	}
	ack, e := s.broker.stop(ctx, r.k, token)
	if e != nil || ack.StopID != token {
		return r, ErrUncertain
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if e = s.remember(save, r.k, ack); e != nil {
		return r, e
	}
	return readRun(save, s.db, r.k.Task, r.k.Run)
}
func (s *Service) closeStopped(ctx context.Context, id string, st dispatchstate.Snapshot, r runner) error {
	if r.stopID == "" || r.proof.StopID != r.stopID {
		return ErrUncertain
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	m, e := readMeta(ctx, tx, id)
	if e != nil {
		return e
	}
	cp := hash([]string{"orbitrun.relay.cancellation.v1", id, r.k.Run, r.stopID})
	if !m.revoked {
		if r.k.Role != "source" || len(r.trigger) == 0 {
			return ErrApproval
		}
		// The source's free text, raw transcript and session IDs cannot appear in B.
		// Native stop receipts can express only a selection of pre-approved step IDs.
		data, digest, e := makeEnvelope(m.spec, r.proof.Completed)
		if e != nil {
			return ErrUncertain
		}
		if _, e = tx.ExecContext(ctx, "UPDATE relay_plans SET checkpoint=?,checksum=? WHERE id=?", data, digest, id); e != nil {
			return e
		}
		cp = digest
	}
	ev := dispatchstate.Evidence{RunID: r.k.Run, CheckpointID: cp, Receipt: hash(r.proof)}
	next, e := s.states.ApplyIn(ctx, tx, id, st.Revision, dispatchstate.ConfirmStopped, ev)
	if e != nil {
		return e
	}
	if m.revoked {
		if _, e = s.states.ApplyIn(ctx, tx, id, next.Revision, dispatchstate.CancelBeforeLaunch, dispatchstate.Evidence{}); e != nil {
			return e
		}
	}
	if e = release(ctx, tx, r.k, s.now()); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Service) closeDestination(ctx context.Context, id string, st dispatchstate.Snapshot, r runner) error {
	if r.k.Role != "destination" || r.proof.Facts.State != "returned" && r.proof.Facts.State != "failed" {
		return ErrUncertain
	}
	if r.proof.Facts.State == "returned" && !hex64.MatchString(r.proof.ResultDigest) {
		return ErrUncertain
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	m, e := readMeta(ctx, tx, id)
	if e != nil {
		return e
	}
	if m.revoked {
		return ErrConflict
	}
	ev := dispatchstate.Evidence{RunID: r.k.Run, Receipt: hash(r.proof)}
	if r.proof.Facts.State == "failed" {
		if _, e = s.states.ApplyIn(ctx, tx, id, st.Revision, dispatchstate.ConfirmNativeFailure, ev); e != nil {
			return e
		}
	} else {
		var n dispatchstate.Snapshot
		n, e = s.states.ApplyIn(ctx, tx, id, st.Revision, dispatchstate.ConfirmExit, ev)
		if e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "UPDATE relay_plans SET result=? WHERE id=?", r.proof.ResultDigest, id); e != nil {
			return e
		}
		if exp := m.spec.ExpectedResultSHA256; exp != "" {
			v := dispatchstate.FailVerification
			if exp == r.proof.ResultDigest {
				v = dispatchstate.PassVerification
			}
			ev.Receipt = hash([]string{ev.Receipt, exp, r.proof.ResultDigest})
			if _, e = s.states.ApplyIn(ctx, tx, id, n.Revision, v, ev); e != nil {
				return e
			}
		}
	}
	if e = release(ctx, tx, r.k, s.now()); e != nil {
		return e
	}
	return tx.Commit()
}
func terminal(p dispatchstate.Phase) bool {
	return p == dispatchstate.Completed || p == dispatchstate.Failed || p == dispatchstate.Cancelled
}

// Run advances a single immutable plan. Polling a reservation is read-only.
// An unrecognized provider or an unavailable hard cap never invokes Start.
func (s *Service) Run(ctx context.Context, id string) (View, error) {
	for i := 0; i < 12; i++ {
		m, e := readMeta(ctx, s.db, id)
		if e != nil {
			return View{}, e
		}
		st, e := s.states.Read(ctx, id)
		if e != nil {
			return View{}, e
		}
		if terminal(st.Phase) || st.Phase == dispatchstate.Verifying {
			return s.Read(ctx, id)
		}
		if !m.revoked && !m.spec.ExpiresAt.After(s.now()) && (st.Phase == dispatchstate.Starting || st.Phase == dispatchstate.Running || st.Phase == dispatchstate.Resuming || st.Phase == dispatchstate.NeedsEvidence) {
			// Expiry never authorizes more work. Stop only our scoped known reservation;
			// an unconfirmed stop remains held, not guessed as successful cancellation.
			v, err := s.Cancel(ctx, id)
			if err == nil {
				v.Reason = "permission_expired_no_further_dispatch"
			}
			return v, err
		}
		switch st.Phase {
		case dispatchstate.Pending, dispatchstate.Planning, dispatchstate.Assigned, dispatchstate.Paused:
			if m.revoked {
				_, e = s.states.Apply(ctx, id, st.Revision, dispatchstate.CancelBeforeLaunch, dispatchstate.Evidence{})
				if e != nil {
					return s.reply(ctx, id, "state_changed", e)
				}
				continue
			}
			if e = authorized(id, m, s.now(), true); e != nil {
				return s.reply(ctx, id, "", e)
			}
			role := "source"
			if st.Phase == dispatchstate.Paused {
				role = "destination"
			}
			b, reason, e := s.binding(ctx, m.spec, role)
			if e != nil {
				return s.reply(ctx, id, reason, e)
			}
			if role == "source" {
				if _, reason, e = s.binding(ctx, m.spec, "destination"); e != nil {
					return s.reply(ctx, id, reason, e)
				}
			}
			if st.Phase == dispatchstate.Pending {
				if _, e = s.states.Apply(ctx, id, st.Revision, dispatchstate.Plan, dispatchstate.Evidence{}); e != nil {
					return s.reply(ctx, id, "state_changed", e)
				}
				continue
			}
			if st.Phase == dispatchstate.Planning {
				if _, e = s.states.Apply(ctx, id, st.Revision, dispatchstate.Assign, dispatchstate.Evidence{}); e != nil {
					return s.reply(ctx, id, "state_changed", e)
				}
				continue
			}
			if e = s.launch(ctx, id, m, st, role, b); e != nil {
				return s.reply(ctx, id, "reservation_or_receipt_not_confirmed", e)
			}
			continue
		case dispatchstate.Starting, dispatchstate.Resuming, dispatchstate.Running, dispatchstate.NeedsEvidence:
			r, e := readRun(ctx, s.db, id, st.RunID)
			if e != nil {
				return s.reply(ctx, id, "durable_reservation_missing", e)
			}
			// Recovery doesn't blindly trust a launch claim. Match the exact run,
			// session, authoritative serial, observed model and input digest again.
			if m.revoked && r.proof.Seq == 0 && st.LaunchReceipt == "" {
				closed, e := s.cancelUnsent(ctx, id, st, r)
				if e != nil {
					return s.reply(ctx, id, "revoked_check_receipt", e)
				}
				if closed {
					continue
				}
			}
			if s.broker == nil || m.spec.Mode != "fixture" {
				return s.uncertain(ctx, id, st)
			}
			// A newly committed durable, acknowledged stop/result is sufficient after
			// restart; no live re-poll is required before committing its local transition.
			if r.proof.Seq == 0 || r.stopID != "" && r.proof.StopID != r.stopID || r.proof.StopID == "" && r.proof.Facts.State != "returned" && r.proof.Facts.State != "failed" {
				proof, e := s.broker.observe(ctx, r.k)
				if e != nil {
					return s.uncertain(ctx, id, st)
				}
				if e = s.remember(ctx, r.k, proof); e != nil {
					return s.uncertain(ctx, id, st)
				}
				r, e = readRun(ctx, s.db, id, st.RunID)
				if e != nil {
					return s.reply(ctx, id, "observation_unavailable", e)
				}
			}
			if st.Phase == dispatchstate.Starting || st.Phase == dispatchstate.Resuming {
				st, e = s.states.Apply(ctx, id, st.Revision, dispatchstate.ConfirmStarted, dispatchstate.Evidence{RunID: r.k.Run, Receipt: hash(r.proof)})
				if e != nil {
					return s.reply(ctx, id, "state_changed", e)
				}
			}
			if r.k.Role == "destination" && !m.revoked && r.stopID == "" {
				if r.proof.Facts.State == "returned" || r.proof.Facts.State == "failed" {
					if e = s.closeDestination(ctx, id, st, r); e != nil {
						return s.reply(ctx, id, "terminal_evidence_not_verified", e)
					}
					continue
				}
				if st.Phase == dispatchstate.NeedsEvidence {
					return s.reply(ctx, id, "accepted_after_uncertainty_wait_for_terminal_evidence", ErrUncertain)
				}
				return s.reply(ctx, id, "destination_accepted_wait_for_result", nil)
			}
			p := judge(m.spec, r.proof.Facts, s.now())
			if !m.revoked && r.stopID == "" && !p.Matched {
				if p.Why == "unknown_blocks_execution" {
					return s.reply(ctx, id, p.Why, ErrBlocked)
				}
				if st.Phase == dispatchstate.NeedsEvidence {
					return s.reply(ctx, id, "accepted_after_uncertainty_wait_for_matching_evidence", ErrUncertain)
				}
				return s.reply(ctx, id, "source_accepted_no_matching_trigger", nil)
			}
			if r.stopID == "" {
				r, e = s.requestStop(ctx, r, p)
				if e != nil {
					if errors.Is(e, ErrUncertain) {
						return s.uncertain(ctx, id, st)
					}
					return s.reply(ctx, id, "stop_not_confirmed", e)
				}
			}
			if r.proof.StopID == "" || r.proof.StopID != r.stopID {
				return s.uncertain(ctx, id, st)
			}
			if e = s.closeStopped(ctx, id, st, r); e != nil {
				return s.reply(ctx, id, "checkpoint_or_stop_unconfirmed", e)
			}
			continue
		default:
			return s.reply(ctx, id, "state_cannot_advance", ErrBlocked)
		}
	}
	return s.reply(ctx, id, "bounded_step_limit", ErrConflict)
}

// Cancellation revokes every grant first. A remote stop is not claimed unless
// a receipt acknowledges the exact nonce for the reserved run. Even a late
// receipt cannot restore execution permission or authorize a destination.
func (s *Service) Cancel(ctx context.Context, id string) (View, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return View{}, e
	}
	defer tx.Rollback()
	m, e := readMeta(ctx, tx, id)
	if e != nil {
		return View{}, e
	}
	st, e := s.states.ReadIn(ctx, tx, id)
	if e != nil {
		return View{}, e
	}
	if terminal(st.Phase) {
		tx.Rollback()
		return s.Read(ctx, id)
	}
	if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO relay_decisions VALUES(?,?,?,?,?)", id, m.epoch, "revoke", hash(m.spec), s.now().UnixNano()); e != nil {
		return View{}, e
	}
	if st.Phase == dispatchstate.Verifying {
		// Already received an independently observed terminal reply, but no verified
		// task success was claimed. Closing this verification does not cancel a provider.
		r, er := readRun(ctx, tx, id, st.RunID)
		if er != nil || r.k.Role != "destination" || r.proof.Facts.State != "returned" {
			return View{}, ErrUncertain
		}
		n, er := s.states.ApplyIn(ctx, tx, id, st.Revision, dispatchstate.CheckpointAfterExit, dispatchstate.Evidence{RunID: st.RunID, CheckpointID: m.checksum, Receipt: hash(r.proof)})
		if er != nil {
			return View{}, er
		}
		if _, er = s.states.ApplyIn(ctx, tx, id, n.Revision, dispatchstate.CancelBeforeLaunch, dispatchstate.Evidence{}); er != nil {
			return View{}, er
		}
	}
	if _, e = tx.ExecContext(ctx, "UPDATE relay_plans SET revoked=1,source_grant='',destination_grant='',api_grant='' WHERE id=?", id); e != nil {
		return View{}, e
	}
	if e = tx.Commit(); e != nil {
		return View{}, e
	}
	return s.Run(ctx, id)
}

// A definitive local cancellation is possible only if this version's persisted
// fence exists and was never claimed. A missing historical fence is UNKNOWN,
// not evidence that no provider received the launch.
func (s *Service) cancelUnsent(ctx context.Context, id string, st dispatchstate.Snapshot, r runner) (bool, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	m, e := readMeta(ctx, tx, id)
	if e != nil {
		return false, e
	}
	if !m.revoked {
		return false, ErrApproval
	}
	res, e := tx.ExecContext(ctx, "UPDATE relay_send_fences SET claimed=-1 WHERE run=? AND claimed=0", r.k.Run)
	if e != nil {
		return false, e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, nil
	}
	if _, e = s.states.ApplyIn(ctx, tx, id, st.Revision, dispatchstate.CancelUnsubmitted, dispatchstate.Evidence{RunID: r.k.Run, Receipt: hash([]string{"locally-never-submitted", id, r.k.Run})}); e != nil {
		return false, e
	}
	if e = release(ctx, tx, r.k, s.now()); e != nil {
		return false, e
	}
	if e = tx.Commit(); e != nil {
		return false, e
	}
	return true, nil
}
