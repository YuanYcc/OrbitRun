// SPDX-License-Identifier: AGPL-3.0-only
package dispatchqueue

import (
	"context"
	"database/sql"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

func bindIn(ctx context.Context, tx *sql.Tx, id string, w Worktree) error {
	keys, e := fresh(w)
	if e != nil {
		return e
	}
	r, e := tx.ExecContext(ctx, "UPDATE dispatchq_entries SET rootkey=?,gitkey=? WHERE task=? AND rootkey='' AND gitkey=''", keys[0], w.gitKey, id)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrDuplicate
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO dispatchq_scopes(task,scopekey) VALUES(?,?)", id, w.scopeKey); e != nil {
		return e
	}
	for _, k := range keys {
		if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO dispatchq_ancestors(task,filekey) VALUES(?,?)", id, k); e != nil {
			return e
		}
	}
	return nil
}

// Bind pins a planning-only draft once. Binding may not replace the scope of
// a reviewed or claimed task or change an existing workspace binding.
func (s *Store) Bind(ctx context.Context, id string, revision int64, w Worktree) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = writeLock(ctx, tx); e != nil {
		return e
	}
	v, e := scan(tx.QueryRowContext(ctx, viewSQL+"WHERE e.task=?", id))
	if e != nil {
		return e
	}
	if v.Revision != revision {
		return dispatchstate.ErrRevision
	}
	if v.Phase != dispatchstate.Pending || v.HeldRun != "" {
		return dispatchstate.ErrTransition
	}
	if e = bindIn(ctx, tx, id, w); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) Dependencies(ctx context.Context, id string) ([]string, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT prerequisite FROM dispatchq_deps WHERE task=? ORDER BY prerequisite", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var d string
		if e = rows.Scan(&d); e != nil {
			return nil, e
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
