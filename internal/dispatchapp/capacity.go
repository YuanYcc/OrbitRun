// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"context"
	"database/sql"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	"time"
)

var errCapacityHeld = errors.New("account already in use or fresh post-turn measurements required")

type capacityState struct {
	s   *Service
	c   dispatchplan.Candidate
	w   dispatchqueue.Worktree
	dir string
}

// Reserving a single task is insufficient when two tasks consume a shared window.
// Don't let another model/task spend on the same account until every relevant
// measurement is newer than the last reliable terminal receipt. An uncertain
// launch deliberately keeps its hold; time passing is not proof that it stopped.
func (x *capacityState) Apply(ctx context.Context, id string, rev int64, ev dispatchstate.Event, e dispatchstate.Evidence) (dispatchstate.Snapshot, error) {
	if ev != dispatchstate.Reserve && ev != dispatchstate.ReserveResume {
		return x.s.states.Apply(ctx, id, rev, ev, e)
	}
	tx, err := x.s.db.BeginTx(ctx, nil)
	if err != nil {
		return dispatchstate.Snapshot{}, err
	}
	defer tx.Rollback()
	if err := reserveSharedAccount(ctx, tx, x.c, e.RunID); err != nil {
		return dispatchstate.Snapshot{}, err
	}
	out, err := x.s.queue.SupervisedReserveIn(ctx, tx, id, rev, ev, e, x.w, x.dir)
	if err != nil {
		return dispatchstate.Snapshot{}, err
	}
	if err = tx.Commit(); err != nil {
		return dispatchstate.Snapshot{}, err
	}
	return out, nil
}

// Review-only packets and normal supervised runs compete for the same account.
func reserveSharedAccount(ctx context.Context, tx *sql.Tx, c dispatchplan.Candidate, run string) error {
	oldest, ok := oldestSample(c)
	if !ok {
		return errCapacityHeld
	}
	r, err := tx.ExecContext(ctx, `INSERT INTO dispatch_capacity(platform,account,run,finished_at) VALUES(?,?,?,NULL)
 ON CONFLICT(platform,account) DO UPDATE SET run=excluded.run,finished_at=NULL
 WHERE dispatch_capacity.finished_at IS NOT NULL AND dispatch_capacity.finished_at<?`, c.Platform, c.Account, run, oldest)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errCapacityHeld
	}
	return nil
}
func finishSharedAccount(ctx context.Context, tx *sql.Tx, t dispatchplan.Target, run string, at time.Time) error {
	used, e := tx.ExecContext(ctx, "UPDATE dispatch_capacity SET finished_at=? WHERE platform=? AND account=? AND run=? AND finished_at IS NULL", at.UnixNano(), t.Platform, t.Account, run)
	if e != nil {
		return e
	}
	n, e := used.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrReview
	}
	return nil
}

func oldestSample(c dispatchplan.Candidate) (int64, bool) {
	var oldest int64
	for _, w := range c.Windows {
		var seen bool
		for _, v := range c.Samples {
			if v.ID != w.ID || v.Target != c.Target {
				continue
			}
			if seen {
				return 0, false
			}
			seen = true
			ns := v.ObservedAt.UnixNano()
			if oldest == 0 || ns < oldest {
				oldest = ns
			}
		}
		if !seen {
			return 0, false
		}
	}
	if oldest <= 0 {
		return 0, false
	}
	return oldest, true
}
func (s *Service) capacityReady(ctx context.Context, c dispatchplan.Candidate) bool {
	var finished sql.NullInt64
	err := s.db.QueryRowContext(ctx, "SELECT finished_at FROM dispatch_capacity WHERE platform=? AND account=?", c.Platform, c.Account).Scan(&finished)
	if errors.Is(err, sql.ErrNoRows) {
		return true
	}
	if err != nil || !finished.Valid {
		return false
	}
	ns, ok := oldestSample(c)
	return ok && ns > finished.Int64
}
