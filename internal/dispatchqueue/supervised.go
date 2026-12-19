// SPDX-License-Identifier: AGPL-3.0-only
package dispatchqueue

import (
	"context"
	"database/sql"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

// Active pre-P1/single tasks never claimed physical workspace IDs, so their
// directory cannot safely be proven disjoint. A still-live or review-held
// single run excludes a queued run; queued leases likewise exclude new single
// runs. This only concerns mixed modes, not normal single vs single P0 behavior.
// RunID and Phase are from in-process P0 states, never supplied by a client.
// Explicitly isolated, no-worktree relay fixtures do not take the global legacy
// workspace fence. Unknown/legacy and future provider relays still fail closed.
// Every lane still uses the same exact account-level reservation.
const legacyActive = `SELECT EXISTS(SELECT 1 FROM dispatch_tasks p LEFT JOIN dispatchq_entries q ON q.task=p.id WHERE q.task IS NULL
 AND NOT EXISTS(SELECT 1 FROM dispatch_task_domains d WHERE d.task_id=p.id AND d.domain='relay-fixture')
 AND COALESCE(json_extract(CAST(p.snapshot AS TEXT),'$.RunID'),'')<>''
 AND COALESCE(json_extract(CAST(p.snapshot AS TEXT),'$.Phase'),'') NOT IN ('completed','failed','cancelled'))`
const queuedActive = "SELECT EXISTS(SELECT 1 FROM dispatchq_leases)"

// MixedBlocked reports an advisory observation only. Reserves recheck under the SQL write lock.
func (s *Store) MixedBlocked(ctx context.Context, enrolled bool) (bool, error) {
	query := queuedActive
	if enrolled {
		query = legacyActive
	}
	var held bool
	e := s.db.QueryRowContext(ctx, query).Scan(&held)
	return held, e
}

// SupervisedReserveIn is the application seam for BOTH old and new tasks.
// Run in the same caller-owned transaction as the validated P0 account-capacity
// reserve. Any rejection must abort the entire transaction (no child process).
func (s *Store) SupervisedReserveIn(ctx context.Context, tx *sql.Tx, id string, rev int64, event dispatchstate.Event, ev dispatchstate.Evidence, w Worktree, authorizedDir string) (dispatchstate.Snapshot, error) {
	var z dispatchstate.Snapshot
	if tx == nil || !identifier.MatchString(ev.RunID) || (event != dispatchstate.Reserve && event != dispatchstate.ReserveResume) {
		return z, ErrInput
	}
	if e := writeLock(ctx, tx); e != nil {
		return z, e
	}
	var enrolled, held bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dispatchq_entries WHERE task=?)", id).Scan(&enrolled); e != nil {
		return z, e
	}
	query := queuedActive
	if enrolled {
		query = legacyActive
	}
	if e := tx.QueryRowContext(ctx, query).Scan(&held); e != nil {
		return z, e
	}
	if held {
		return z, ErrMixed
	}
	if !enrolled {
		return s.states.ApplyIn(ctx, tx, id, rev, event, ev)
	}
	if !w.BoundTo(authorizedDir) {
		return z, ErrWorkspace
	}
	return s.ReserveIn(ctx, tx, id, rev, event, ev, w)
}

// AdvanceTerminal commits the P0 terminal transition and release of any P1
// workspace lease atomically. Before-launch cancellation has nothing to release.
func (s *Store) AdvanceTerminal(ctx context.Context, id string, rev int64, event dispatchstate.Event, evidence dispatchstate.Evidence) (dispatchstate.Snapshot, error) {
	var z dispatchstate.Snapshot
	switch event {
	case dispatchstate.PassVerification, dispatchstate.FailVerification, dispatchstate.ConfirmNativeFailure, dispatchstate.CancelBeforeLaunch:
	default:
		return z, ErrInput
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return z, e
	}
	defer tx.Rollback()
	if e = writeLock(ctx, tx); e != nil {
		return z, e
	}
	result, e := s.states.ApplyIn(ctx, tx, id, rev, event, evidence)
	if e != nil {
		return z, e
	}
	var held bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dispatchq_leases WHERE task=?)", id).Scan(&held); e != nil {
		return z, e
	}
	if held {
		if e = s.releaseIn(ctx, tx, id, result.RunID); e != nil {
			return z, e
		}
	}
	if e = tx.Commit(); e != nil {
		return z, e
	}
	return result, nil
}

// CheckCommittedRun is the trusted driver's final local check before opening a
// native process. No pathname check can replace OS-enforced process isolation.
func (s *Store) CheckCommittedRun(ctx context.Context, id, run string, w Worktree, dir string) error {
	return s.checkPhysicalRun(ctx, id, run, w, dir, false)
}

// CheckHeldCodingRun verifies a live/uncertain run against its ORIGINAL enrolled
// worktree lease, not a newly inspected checkout that happens to reuse its pathname.
// Read-only recovery can use this check. It does not reserve, release or authorize a launch.
func (s *Store) CheckHeldCodingRun(ctx context.Context, id, run string, w Worktree, dir string) error {
	return s.checkPhysicalRun(ctx, id, run, w, dir, true)
}
func (s *Store) checkPhysicalRun(ctx context.Context, id, run string, w Worktree, dir string, recoverCoding bool) error {
	var phase dispatchstate.Phase
	var current, hold, root, admin, scope string
	var enrolled bool
	err := s.db.QueryRowContext(ctx, `SELECT json_extract(CAST(p.snapshot AS TEXT),'$.Phase'),COALESCE(json_extract(CAST(p.snapshot AS TEXT),'$.RunID'),''),e.task IS NOT NULL,COALESCE(l.run,''),COALESCE(e.rootkey,''),COALESCE(e.gitkey,''),COALESCE(sc.scopekey,'')
 FROM dispatch_tasks p LEFT JOIN dispatchq_entries e ON e.task=p.id LEFT JOIN dispatchq_leases l ON l.task=p.id LEFT JOIN dispatchq_scopes sc ON sc.task=p.id WHERE p.id=?`, id).Scan(&phase, &current, &enrolled, &hold, &root, &admin, &scope)
	if err != nil {
		return err
	}
	phaseOK := phase == dispatchstate.Starting || phase == dispatchstate.Resuming
	if recoverCoding {
		phaseOK = enrolled && (phase == dispatchstate.Starting || phase == dispatchstate.Running || phase == dispatchstate.NeedsEvidence)
	}
	if current != run || run == "" || !phaseOK {
		return ErrHeld
	}
	if !enrolled {
		return nil
	}
	if hold != run {
		return ErrHeld
	}
	if !w.BoundTo(dir) || w.ancestors[0] != root || w.gitKey != admin || w.scopeKey != scope {
		return ErrWorkspace
	}
	return nil
}

// CancelUnsubmittedIn is only for a caller that has WON a durable atomic fence
// preventing its first turn submission. A disconnect, PID, timeout, or empty
// provider response must NOT call this. The caller commits the actual fence,
// account accounting boundary, state event and exact physical lease together.
func (s *Store) CancelUnsubmittedIn(ctx context.Context, tx *sql.Tx, id string, rev int64, ev dispatchstate.Evidence) error {
	if tx == nil || !identifier.MatchString(ev.RunID) || ev.Receipt == "" {
		return ErrInput
	}
	if _, e := s.states.ApplyIn(ctx, tx, id, rev, dispatchstate.CancelUnsubmitted, ev); e != nil {
		return e
	}
	r, e := tx.ExecContext(ctx, "DELETE FROM dispatchq_leases WHERE task=? AND run=?", id, ev.RunID)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil || n != 1 {
		return ErrHeld
	}
	return nil
}
