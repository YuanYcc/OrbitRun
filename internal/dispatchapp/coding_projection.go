// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import "github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"

// The original write-side formula. Scope already commits the exact task, run,
// account/model, working directory, effort and approved input digest.
func codingTerminalReceipt(scope, thread, turn, outcome string) string {
	return dispatchadapter.TextDigest("orbitrun:codex-native-terminal-v1\x00" + scope + "\x00" + thread + "\x00" + turn + "\x00" + outcome)
}

func codingTurnAckReceipt(scope, thread, turn string) string {
	return dispatchadapter.TextDigest("codex-turn-ack:" + scope + ":" + thread + ":" + turn)
}

// Never run the resolver, reconnect the provider, mutate the ledger or turn a
// shape-valid opaque digest into evidence by itself. The caller selected this
// row with BOTH the task ID and its current run ID. Preserve nativeCoding on
// uncertainty: falling back to the standard run controls would be incorrect.
func (r codingRow) project(launchReceipt string) *CodingSnapshot {
	v := r.CodingSnapshot
	unknown := func() *CodingSnapshot {
		v.Stage = "unknown"
		v.Terminal = ""
		v.TerminalSource = ""
		v.Receipt = ""
		v.TerminalIdentityVerified = false
		// A corrupted binding cannot safely attribute these identifiers to this view.
		v.Thread = ""
		v.Turn = ""
		v.Session = ""
		return &v
	}
	if v.Stage != "terminal" {
		if v.Terminal != "" || v.Receipt != "" || v.TerminalSource != "" {
			return unknown()
		}
		if v.Stage == "tracking" && (!nativeID(v.Thread) || !nativeID(v.Turn)) {
			return unknown()
		}
		if v.Stage == "no-turn-submitted" && (v.Turn != "" || v.FencedMS != nil || !v.StopRequested) {
			return unknown()
		}
		return &v
	}
	if !digestOK(r.scope) || !nativeID(v.Thread) || !nativeID(v.Turn) ||
		(v.Terminal != "completed" && v.Terminal != "interrupted" && v.Terminal != "failed") ||
		(v.TerminalSource != "turn/completed" && v.TerminalSource != "thread/read") ||
		v.Receipt != codingTerminalReceipt(r.scope, v.Thread, v.Turn, v.Terminal) {
		return unknown()
	}
	// A lost turn/start reply can legitimately be recovered from the exact
	// original thread without a launch acknowledgement. Otherwise compare to
	// the task/run ledger, independent of the mutable coding-row projection.
	if launchReceipt == "" {
		if v.TerminalSource != "thread/read" {
			return unknown()
		}
	} else if launchReceipt != v.Receipt && launchReceipt != codingTurnAckReceipt(r.scope, v.Thread, v.Turn) {
		return unknown()
	}
	v.TerminalIdentityVerified = true
	return &v
}
