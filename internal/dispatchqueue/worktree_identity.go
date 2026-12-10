// SPDX-License-Identifier: AGPL-3.0-only
package dispatchqueue

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// RootCheckpointID revalidates the physical directory and Git marker, not merely
// the selected path or commit. An independent clone with identical data differs.
func (w Worktree) RootCheckpointID() (string, error) {
	if w.scope != w.path {
		return "", ErrWorkspace
	}
	keys, e := fresh(w)
	if e != nil {
		return "", e
	}
	b, _ := json.Marshal([]any{"orbitrun.local-worktree.v1", keys, w.gitKey, w.scopeKey})
	id := sha256.Sum256(b)
	return hex.EncodeToString(id[:]), nil
}
