// SPDX-License-Identifier: AGPL-3.0-only
package dispatchnotify

import (
	"context"
	"database/sql"
	dp "github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	ds "github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

type Sync struct {
	Processed int  `json:"processed"`
	More      bool `json:"more"`
}

// SyncDispatch replays the authentic local task audit table in bounded chunks.
// No provider resolver, credentials, CLI, notification channel or network.
// Cursor and projection commit together. Label times as "observed", never as
// a historical event timestamp (old dispatch rows don't contain timestamps).
func (c *Center) SyncDispatch(ctx context.Context, limit int) (Sync, error) {
	var out Sync
	if limit < 1 || limit > 512 {
		return out, ErrInput
	}
	e := c.write(ctx, func(tx *sql.Tx) error {
		var has int
		if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('dispatch_events','dispatch_meta')").Scan(&has); e != nil {
			return e
		}
		if has != 2 {
			return nil
		}
		var pos int64
		if e := tx.QueryRowContext(ctx, "SELECT pos FROM dn_config WHERE id=1").Scan(&pos); e != nil {
			return e
		}
		rows, e := tx.QueryContext(ctx, `SELECT e.rowid,e.task_id,e.revision,e.event,EXISTS(SELECT 1 FROM dispatch_meta m WHERE m.id=e.task_id)
 FROM dispatch_events e WHERE e.rowid>? ORDER BY e.rowid LIMIT ?`, pos, limit+1)
		if e != nil {
			return e
		}
		type entry struct {
			row, revision int64
			task          string
			event         ds.Event
			product       bool
		}
		list := []entry{}
		for rows.Next() {
			var x entry
			if e = rows.Scan(&x.row, &x.task, &x.revision, &x.event, &x.product); e != nil {
				rows.Close()
				return e
			}
			list = append(list, x)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(list) > limit {
			list = list[:limit]
			out.More = true
		}
		at := c.now().UTC().UnixMilli()
		for _, x := range list {
			pos = x.row
			out.Processed++
			if !x.product || !idPattern.MatchString(x.task) || x.revision < 0 || x.revision > 1<<53 {
				continue
			}
			if e = c.project(ctx, tx, x.task, x.revision, x.event, at); e != nil {
				return e
			}
		}
		if out.Processed > 0 {
			_, e = tx.ExecContext(ctx, "UPDATE dn_config SET pos=? WHERE id=1", pos)
		}
		return e
	})
	if e != nil {
		return Sync{}, e
	}
	return out, nil
}
func closeKinds(ctx context.Context, tx *sql.Tx, task string, ks ...Kind) error {
	for _, k := range ks {
		if _, e := tx.ExecContext(ctx, "UPDATE dn_entries SET resolved=1,pending=0,version=version+1 WHERE task=? AND kind=? AND resolved=0 AND source IN (?,?)", task, k, NativeTask, QuotaGate); e != nil {
			return e
		}
	}
	return nil
}
func (c *Center) project(ctx context.Context, tx *sql.Tx, task string, seq int64, ev ds.Event, at int64) error {
	var kind Kind
	var close []Kind
	terminal := false
	switch ev {
	case ds.RequireApproval:
		kind = Approval
	case ds.Assign:
		close = []Kind{Approval}
	case ds.Reserve, ds.ReserveResume:
		close = []Kind{Approval, QuotaLow, QuotaUnknown, BudgetBlocked, HandoffReview, VerifyNeeded}
	case ds.CheckpointLowQuota:
		kind = QuotaLow
	case ds.PrepareHandoff:
		kind = HandoffReview
	case ds.ObserveUncertainRun:
		kind = ReceiptUnknown
	case ds.ConfirmStopped, ds.CheckpointAfterExit:
		close = []Kind{ReceiptUnknown, VerifyNeeded}
	case ds.ConfirmExit:
		close = []Kind{ReceiptUnknown}
		kind = VerifyNeeded
	case ds.PassVerification:
		terminal = true
		kind = Verified
	case ds.ConfirmNativeFailure:
		terminal = true
		kind = TaskFailed
	case ds.FailVerification:
		terminal = true
		kind = VerifyFailed
	case ds.CancelBeforeLaunch:
		terminal = true
	case ds.Plan, ds.ConfirmStarted, ds.CheckpointPaused:
	default:
		return nil
	}
	r, e := tx.ExecContext(ctx, `INSERT INTO dn_task_state(task,rev,terminal) VALUES(?,?,?) ON CONFLICT(task) DO UPDATE SET rev=excluded.rev,terminal=excluded.terminal WHERE dn_task_state.rev<excluded.rev AND dn_task_state.terminal=0`, task, seq, terminal)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil || n == 0 {
		return e
	}
	if terminal {
		_, e = tx.ExecContext(ctx, "UPDATE dn_entries SET resolved=1,pending=0,version=version+1 WHERE task=? AND resolved=0 AND source IN (?,?)", task, NativeTask, QuotaGate)
		if e != nil {
			return e
		}
	}
	if e = closeKinds(ctx, tx, task, close...); e != nil {
		return e
	}
	if kind != "" {
		return c.observe(ctx, tx, Event{task, NativeTask, kind, seq}, at)
	}
	return nil
}

// QuotaEvent accepts trusted deterministic plan reason codes only; never keeps
// the reason text/window IDs and never turns a read-only readiness poll into an event.
func QuotaEvent(task string, seq int64, reasons []dp.Reason) (Event, bool) {
	var k Kind
	for _, r := range reasons {
		switch r.Code {
		case "charge_exceeds_budget":
			k = BudgetBlocked
		case "window_exhausted", "below_window_floor", "task_exceeds_window", "task_would_use_reserve":
			if k != BudgetBlocked {
				k = QuotaLow
			}
		case "charge_unknown", "task_cost_unknown", "sample_stale", "sample_unknown", "applicable_limits_unknown", "provider_sample_age_unknown", "model_specific_quota_unproven":
			if k == "" {
				k = QuotaUnknown
			}
		}
	}
	e := Event{task, QuotaGate, k, seq}
	return e, valid(e)
}
func hasBacklog(ctx context.Context, tx *sql.Tx) (bool, error) {
	var tables int
	if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('dispatch_events','dispatch_meta')").Scan(&tables); e != nil {
		return false, e
	}
	if tables != 2 {
		return false, nil
	}
	var more bool
	e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dispatch_events WHERE rowid>(SELECT pos FROM dn_config WHERE id=1))").Scan(&more)
	return more, e
}
