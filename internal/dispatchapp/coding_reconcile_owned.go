// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"context"
	"errors"
)

var ErrOriginalRunMismatch = errors.New("original_native_run_mismatch_do_not_retry")

func originalCodingID(v string) bool {
	if len(v) != 32 {
		return false
	}
	for _, c := range []byte(v) {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// ReconcileOwnedCodexRun is the external, consent-bound entry point. The
// observer supplies BOTH previously saved IDs, not a provider token or
// caller-provided native evidence. A stale selection never opens a peer.
func (s *Service) ReconcileOwnedCodexRun(ctx context.Context, id, run string) (Task, error) {
	if !originalCodingID(id) || !originalCodingID(run) {
		return Task{}, ErrInput
	}
	t, e := s.Read(ctx, id)
	if e != nil {
		return Task{}, e
	}
	if t.ID != id || t.RunID != run {
		return Task{}, ErrOriginalRunMismatch
	}
	result, e := s.reconcileLoadedCodexCoding(ctx, t)
	// A new local selection while the lookup was in flight is not a receipt for
	// this request. Do not return any details from another run.
	if result.ID != "" && (result.ID != id || result.RunID != run) {
		return Task{}, ErrOriginalRunMismatch
	}
	return result, e
}
