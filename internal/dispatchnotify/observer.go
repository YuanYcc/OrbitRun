// SPDX-License-Identifier: AGPL-3.0-only
package dispatchnotify

import (
	"context"
	"database/sql"
)

func knownTask(ctx context.Context, tx *sql.Tx, id string) error {
	// Standalone stores can be used by an explicit local domain host. Inside an
	// OrbitRun sidecar, the opaque reference MUST belong to an actual saved task.
	var present bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='dispatch_meta')").Scan(&present); e != nil {
		return e
	}
	if !present {
		return nil
	}
	var ok bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dispatch_meta WHERE id=?)", id).Scan(&ok); e != nil {
		return e
	}
	if !ok {
		return ErrInput
	}
	return nil
}
func newOccurrence(ctx context.Context, tx *sql.Tx, e Event) (bool, error) {
	r, err := tx.ExecContext(ctx, `INSERT INTO dn_seq(task,source,kind,seq) VALUES(?,?,?,?) ON CONFLICT(task,source,kind) DO UPDATE SET seq=excluded.seq WHERE dn_seq.seq<excluded.seq`, e.Task, e.Source, e.Kind, e.Seq)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n != 0, err
}

// ResolveIn retires only a handoff/review-domain occurrence, never the other
// source's similarly named receipt problem. A late repeat cannot reopen it.
// Native-task/explicit-quota events are reconciled from the P0 audit ledger.
func (c *Center) ResolveIn(ctx context.Context, tx *sql.Tx, e Event) error {
	if tx == nil || !valid(e) || (e.Source != HandoffSource && e.Source != ReviewSource) {
		return ErrInput
	}
	if err := knownTask(ctx, tx, e.Task); err != nil {
		return err
	}
	fresh, err := newOccurrence(ctx, tx, e)
	if err != nil || !fresh {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE dn_entries SET pending=0,resolved=1,version=version+1 WHERE id=? AND resolved=0", itemID(e.Task, e.Source, e.Kind))
	return err
}
func (c *Center) Resolve(ctx context.Context, e Event) error {
	return c.write(ctx, func(tx *sql.Tx) error { return c.ResolveIn(ctx, tx, e) })
}
