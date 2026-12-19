// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"context"
	"database/sql"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
)

// Local inspection only. No output of this method is a permission, remote
// receipt, send fence, destination admission, or proof that tests passed.
type BSourceCheck struct {
	NativeInterrupt    bool   `json:"nativeInterruptObserved"`
	WorkspacePinned    bool   `json:"workspacePinned"`
	MayDispatch        bool   `json:"mayDispatch"`
	DestinationReceipt bool   `json:"destinationReceipt"`
	Fingerprint        string `json:"sourceCheckpoint,omitempty"`
	Reason             string `json:"reason"`
}

func bPair(id string, m meta) string {
	return hash([]any{"orbitrun:b-preflight-pair:v1", id, m.epoch, m.spec, m.src, m.dst})
}

// PinBSource checks the original native task in this SAME database, not a file,
// screenshot, simulated broker, provider URL, caller-supplied repo path or receipt.
// Only the first byte/physical/workspace fingerprint is retained for this relay.
// No raw paths, patches, native IDs, provider output, or operator notes go to B.
func (s *Service) PinBSource(ctx context.Context, id, run, git string, res dispatchapp.Resolver) (BSourceCheck, error) {
	out := BSourceCheck{Reason: "source_not_verified_no_dispatch"}
	if !hexTask.MatchString(id) || !hexTask.MatchString(run) {
		return out, ErrInput
	}
	m, e := readMeta(ctx, s.db, id)
	if e != nil {
		return out, e
	}
	if m.spec.Mode != "provider" || !hexTask.MatchString(m.spec.SourceTaskID) || m.spec.Source.Platform != string(dispatchadapter.Codex) {
		out.Reason = "provider_source_task_required"
		return out, ErrBlocked
	}
	if authorized(id, m, s.now(), false) != nil {
		out.Reason = "review_both_exact_endpoints"
		return out, ErrApproval
	}
	pair := bPair(id, m)
	native, e := dispatchapp.New(ctx, s.db, res)
	if e != nil {
		return out, e
	}
	c := dispatchapp.Choice{Platform: dispatchadapter.Codex, Account: m.spec.Source.Account, Model: m.spec.Source.Model, Workspace: m.spec.Workspace}
	var gitProof string
	stop, e := native.InspectRelayBStoppedTree(ctx, m.spec.SourceTaskID, run, c, pair, func(dir string) error {
		g, er := captureGit(ctx, git, dir)
		if er != nil {
			return er
		}
		gitProof = hash(g)
		return nil
	})
	out.NativeInterrupt = stop.Terminal
	if e != nil {
		if errors.Is(e, dispatchapp.ErrRelayBPeer) {
			out.Reason = "native_interrupt_seen_original_peer_not_cleanly_reaped"
		} else if errors.Is(e, dispatchapp.ErrRelayBWriter) {
			out.Reason = "native_interrupt_seen_writer_fence_missing"
		} else if errors.Is(e, ErrWorkScope) {
			out.Reason = "bounded_git_checkpoint_unavailable"
		}
		return out, ErrBlocked
	}
	digest := hash([]string{"orbitrun:b-source-only/v1", pair, run, stop.SourceFingerprint, gitProof})
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	latest, e := readMeta(ctx, tx, id)
	if e != nil {
		return out, e
	}
	if authorized(id, latest, s.now(), false) != nil || bPair(id, latest) != pair {
		out.Reason = "scope_changed_review_again"
		return out, ErrApproval
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO relay_b_source_pins(task,digest) VALUES(?,?) ON CONFLICT(task) DO NOTHING", id, digest); e != nil {
		return out, e
	}
	var old string
	if e = tx.QueryRowContext(ctx, "SELECT digest FROM relay_b_source_pins WHERE task=?", id).Scan(&old); e != nil && !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	if old != digest {
		out.Reason = "source_or_workspace_changed_no_dispatch"
		return out, ErrWorkChanged
	}
	if e = tx.Commit(); e != nil {
		return out, e
	}
	out.WorkspacePinned = true
	out.Fingerprint = digest
	out.Reason = "source_only_no_destination_contract"
	return out, nil
}
