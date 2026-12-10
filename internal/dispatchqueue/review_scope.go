// SPDX-License-Identifier: AGPL-3.0-only
package dispatchqueue

import "context"

// RegisteredScope re-checks an already bound worktree without granting it or
// mutating any lease. Used to build a packet AFTER the author's run ended.
func (s *Store) RegisteredScope(ctx context.Context, task string, w Worktree, dir string) error {
	if !w.BoundTo(dir) {
		return ErrWorkspace
	}
	var root, admin, scope string
	e := s.db.QueryRowContext(ctx, "SELECT e.rootkey,e.gitkey,sc.scopekey FROM dispatchq_entries e JOIN dispatchq_scopes sc ON sc.task=e.task WHERE e.task=?", task).Scan(&root, &admin, &scope)
	if e != nil {
		return e
	}
	if w.ancestors[0] != root || w.gitKey != admin || w.scopeKey != scope {
		return ErrWorkspace
	}
	return nil
}
