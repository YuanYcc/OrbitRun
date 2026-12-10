// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"context"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"time"
)

// RelayBWriteFence is a short-lived read-only attestation of a retained exclusive
// OS write fence, including all descendants and non-process writers owned by this
// execution. A parent PID, native interruption, HTTP ACK or exit code is not one.
// Identity is stable while the continuously held fence remains the same. Pair
// binds both reviewed endpoints, the local task, epoch and caps. No shipping
// resolver implements this experimental interface. No browser type implements it.
type RelayBWriteFence struct {
	Scope, Identity string
	Expires         time.Time
}
type RelayBWriteFenceObserver interface {
	// Local observation only: never acquire/release the fence, start a process,
	// query the network, change permissions or contact either provider.
	ObserveRetainedRelayBWriteFence(context.Context, CodingScope, string, string) (RelayBWriteFence, error)
}

func RelayBWriteFenceScope(sc CodingScope, receipt, pair string) string {
	return dispatchadapter.TextDigest("orbitrun:b-write-fence:v1\x00" + sc.Digest() + "\x00" + receipt + "\x00" + pair)
}

var ErrRelayBStop = errors.New("original_native_interrupt_not_verified")
var ErrRelayBWriter = errors.New("retained_source_writer_fence_unavailable")
var ErrRelayBPeer = errors.New("original_source_peer_not_cleanly_reaped")

type RelayBStopObservation struct {
	Terminal          bool
	SourceFingerprint string
}

func (s *Service) InspectRelayBStoppedTree(ctx context.Context, id, run string, want Choice, pair string, capture func(string) error) (RelayBStopObservation, error) {
	var out RelayBStopObservation
	if len(id) != 32 || len(run) != 32 || !digestOK(pair) || !want.valid() || capture == nil {
		return out, ErrInput
	}
	// This check only takes a snapshot under a pre-existing, independently
	// enforced retained fence. It never releases a lease or authorizes a target.
	var sampledUntil time.Time
	check := func() (string, string, error) {
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		t, e := s.Read(ctx, id)
		if e != nil || t.RunID != run || t.Choice != want || t.Coding == nil {
			return "", "", ErrRelayBStop
		}
		r, e := s.codingRow(ctx, id, run)
		if e != nil || !r.StopRequested || r.Stage != "terminal" || r.Terminal != "interrupted" || (r.TerminalSource != "turn/completed" && r.TerminalSource != "thread/read") || !nativeID(r.Thread) || !nativeID(r.Turn) || !nativeID(r.Session) || r.FencedMS == nil || *r.FencedMS < r.ReservedMS || r.ObservedMS < *r.FencedMS {
			return "", "", ErrRelayBStop
		}
		h, p, e := s.codingTarget(ctx, t, r.Effort, true)
		if e != nil {
			return "", "", ErrRelayBStop
		}
		sc := CodingScope{id, run, want, p.Binding.Workspace, r.Effort, t.Digest}
		receipt := dispatchadapter.TextDigest("orbitrun:codex-native-terminal-v1\x00" + sc.Digest() + "\x00" + r.Thread + "\x00" + r.Turn + "\x00interrupted")
		if r.scope != sc.Digest() || r.Receipt != receipt || s.queue.CheckHeldCodingRun(ctx, id, run, p.QueueWorktree, sc.Directory) != nil {
			return "", "", ErrRelayBStop
		}
		if _, e = checkCoding(ctx, h, sc, true, r.binding); e != nil {
			return "", "", ErrRelayBStop
		}
		out.Terminal = true
		// Persisted specifically by runNewCoding, after wait(2) on the original
		// writing peer, never by a later thread/read reconciliation process.
		// A native interrupted notification can reach SQLite before that wait.
		// Require both, then STILL require the host fence for descendants,
		// background tools and outstanding write capabilities.
		if r.LocalWait != "wait-after-stdio-close" || r.LocalExitCode == nil || *r.LocalExitCode != 0 {
			return "", "", ErrRelayBPeer
		}
		f, ok := h.(RelayBWriteFenceObserver)
		if !ok {
			return "", "", ErrRelayBWriter
		}
		w, e := f.ObserveRetainedRelayBWriteFence(ctx, sc, receipt, pair)
		scope := RelayBWriteFenceScope(sc, receipt, pair)
		now := time.Now()
		if e != nil || w.Scope != scope || !digestOK(w.Identity) || !w.Expires.After(now) || (!sampledUntil.IsZero() && !sampledUntil.After(now)) {
			// Identical scope and identity can be re-attested. Never use the
			// renewed sample to cover a gap after the first sample expired.
			return "", "", ErrRelayBWriter
		}
		if sampledUntil.IsZero() {
			sampledUntil = w.Expires
		}
		return sc.Directory, dispatchadapter.TextDigest(scope + "\x00" + r.binding + "\x00" + w.Identity), nil
	}
	dir, stamp, e := check()
	if e != nil {
		return out, e
	}
	if e = capture(dir); e != nil {
		return out, e
	}
	dir2, s2, e := check()
	if e != nil {
		return out, e
	}
	if dir != dir2 || stamp != s2 || ctx.Err() != nil || !sampledUntil.After(time.Now()) {
		return out, ErrRelayBWriter
	}
	out.SourceFingerprint = stamp
	return out, nil
}
