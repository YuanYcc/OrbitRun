// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

const codingSchema = `CREATE TABLE IF NOT EXISTS dispatch_coding_v1 (
 task TEXT PRIMARY KEY, run TEXT NOT NULL UNIQUE, scope TEXT NOT NULL, effort TEXT NOT NULL,
 message TEXT NOT NULL UNIQUE, thread TEXT NOT NULL DEFAULT '', turn TEXT NOT NULL DEFAULT '',
 stage TEXT NOT NULL, stop INTEGER NOT NULL DEFAULT 0, terminal TEXT NOT NULL DEFAULT '',
 receipt TEXT NOT NULL DEFAULT '', items INTEGER NOT NULL DEFAULT 0, session TEXT NOT NULL DEFAULT '',
 observed_ms INTEGER NOT NULL DEFAULT 0, binding TEXT NOT NULL, terminal_source TEXT NOT NULL DEFAULT '', reserved_ms INTEGER NOT NULL, fenced_ms INTEGER,
 local_exit_code INTEGER, local_wait TEXT NOT NULL DEFAULT '');`

var ErrCodingLocked = errors.New("verified_native_coding_authority_unavailable")

// No paths, prompts, transcript pieces, native error payloads, environment, or credentials.
type CodingSnapshot struct {
	ReservedMS     int64  `json:"reservedAtUnixMs"`
	FencedMS       *int64 `json:"firstTurnFenceUnixMs,omitempty"`
	LocalExitCode  *int   `json:"localPeerExitCode,omitempty"`
	LocalWait      string `json:"localPeerWait,omitempty"`
	TerminalSource string `json:"terminalSource,omitempty"`
	Session        string `json:"nativeSession,omitempty"`
	ObservedMS     int64  `json:"observedAtUnixMs,omitempty"`
	Effort         string `json:"requestedEffort"`
	Stage          string `json:"stage"`
	Thread         string `json:"nativeThread,omitempty"`
	Turn           string `json:"nativeTurn,omitempty"`
	StopRequested  bool   `json:"stopRequested,omitempty"`
	Terminal       string `json:"nativeTerminal,omitempty"`
	Receipt        string `json:"evidence,omitempty"`
	Items          int    `json:"observedItems"`

	// Set only by the read-side projection after comparing the stored bound receipt.
	TerminalIdentityVerified bool `json:"terminalIdentityVerified,omitempty"`
}
type codingRow struct {
	CodingSnapshot
	scope, message, binding string
}

func (s *Service) codingRow(ctx context.Context, task, run string) (v codingRow, e error) {
	e = s.db.QueryRowContext(ctx, `SELECT scope,effort,message,thread,turn,stage,stop,terminal,receipt,items,session,observed_ms,binding,terminal_source,reserved_ms,fenced_ms,local_exit_code,local_wait FROM dispatch_coding_v1 WHERE task=? AND run=?`, task, run).Scan(&v.scope, &v.Effort, &v.message, &v.Thread, &v.Turn, &v.Stage, &v.StopRequested, &v.Terminal, &v.Receipt, &v.Items, &v.Session, &v.ObservedMS, &v.binding, &v.TerminalSource, &v.ReservedMS, &v.FencedMS, &v.LocalExitCode, &v.LocalWait)
	return
}

type CodingScope struct {
	Task, Run                      string
	Choice                         Choice
	Directory, Effort, InputDigest string
}

func (v CodingScope) Digest() string {
	b, _ := json.Marshal(v)
	return dispatchadapter.TextDigest("orbitrun:codex-workspace-write-v1\x00" + string(b))
}

// Authority receipts must originate from a trusted host, not web fields, a quota estimate,
// the existence of auth.json, an environment boolean or a logged-in CLI. A dollar/token
// estimate does not hard-bound provider billing or disallow credit fallback.
type CodingAuthority struct {
	Scope, AccountAndModel, WorktreeIsolation, NoExtraCharge, HardQuotaReserve, ExecutableSHA256 string
	Expires                                                                                      time.Time
}

func digestOK(s string) bool {
	if len(s) != 64 || strings.Trim(s, "0") == "" {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func (v CodingAuthority) valid(scope CodingScope, now time.Time) bool {
	return v.Scope == scope.Digest() && v.Expires.After(now.Add(95*time.Second)) && digestOK(v.ExecutableSHA256) && digestOK(v.AccountAndModel) && digestOK(v.WorktreeIsolation) && digestOK(v.NoExtraCharge) && digestOK(v.HardQuotaReserve)
}

// This interface is intentionally NOT implemented by the shipping metadata-only resolver.
// The host must pin its specific account's official executable + dedicated isolated config,
// MFA/login and scoped child environment, attest a non-bypassable spending/reserve fence,
// and ensure a single isolated consumer of the fresh native thread. No browser code may
// install an implementation. Command must be unstarted, stdio, without shell or ambient env.
type CodexCodingHost interface {
	CheckCodingAuthority(context.Context, CodingScope, bool) (CodingAuthority, error)
	CodingCommand(context.Context, CodingScope) (*exec.Cmd, error)
}

// Stable host identity and isolation fingerprint cannot be refreshed into a different
// account/profile/binary. A host must NOT use a fresh timestamp as these identity digests.
func (a CodingAuthority) identity() string {
	return dispatchadapter.TextDigest("codex-run-identity-v1:" + a.AccountAndModel + ":" + a.WorktreeIsolation + ":" + a.ExecutableSHA256)
}
func checkCoding(ctx context.Context, h CodexCodingHost, scope CodingScope, readOnly bool, wantIdentity string) (CodingAuthority, error) {
	a, e := h.CheckCodingAuthority(ctx, scope, readOnly)
	if wantIdentity != "" && wantIdentity != a.identity() {
		return CodingAuthority{}, ErrCodingLocked
	}
	if readOnly && e == nil && a.Scope == scope.Digest() && a.Expires.After(time.Now()) && digestOK(a.ExecutableSHA256) && digestOK(a.AccountAndModel) && digestOK(a.WorktreeIsolation) {
		return a, nil
	}
	if e != nil || !a.valid(scope, time.Now()) {
		return CodingAuthority{}, ErrCodingLocked
	}
	return a, nil
}
func validEffort(v string) bool {
	switch v {
	case "minimal", "low", "medium", "high", "xhigh", "max", "ultra":
		return true
	}
	return false
}

const codingCapability = "codex-coding-app-server-v1"

func (s *Service) codingTarget(ctx context.Context, t Task, effort string, readOnly bool) (CodexCodingHost, Profile, error) {
	h, ok := s.res.(CodexCodingHost)
	if runtime.GOOS != "linux" || !ok || t.Choice.Platform != dispatchadapter.Codex || !validEffort(effort) {
		return nil, Profile{}, ErrCodingLocked
	}
	p, e := s.res.Resolve(ctx, t.Choice)
	if e != nil || p.Choice != t.Choice || (!readOnly && (len(p.Blocks) != 0 || !p.IncludedBillingOnly)) || p.Binding.Platform != dispatchadapter.Codex || p.Binding.Account != t.Choice.Account || p.Candidate.Target != t.Choice.target() || !p.WorkspaceIsolated || !slices.Contains(p.Binding.ExactModels, t.Choice.Model) || !p.QueueWorktree.BoundTo(p.Binding.Workspace) || t.Queue == nil || !t.Queue.WorkspaceBound {
		return nil, Profile{}, ErrCodingLocked
	}
	return h, p, nil
}

// ConfirmCodexCoding is separate from Confirm: old read-only authorizations can never
// turn into workspace writes. A nil/metadata-only host fails BEFORE a reservation/process.
func (s *Service) ConfirmCodexCoding(ctx context.Context, id string, rev int64, c Choice, effort, prompt string, allowCoding bool) (Task, error) {
	t, e := s.Read(ctx, id)
	if e != nil {
		return t, e
	}
	if !allowCoding || c != t.Choice || !textValid(prompt) || dispatchadapter.TextDigest(prompt) != t.Digest || t.HasVerifier {
		return t, ErrReview
	}
	if t.Revision != rev || t.Phase != dispatchstate.Pending || t.RunID != "" {
		return t, dispatchstate.ErrTransition
	}
	h, p, e := s.codingTarget(ctx, t, effort, false)
	if e != nil {
		return t, e
	}
	now := time.Now()
	rq := request(c)
	rq.Capabilities = []string{codingCapability, "effort:" + effort}
	if len(p.Candidate.Windows) == 0 || !dispatchplan.Evaluate(rq, []dispatchplan.Candidate{p.Candidate}, now).Assessments[0].Eligible {
		return t, ErrCodingLocked
	}
	rid, e := token()
	if e != nil {
		return t, e
	}
	message, e := token()
	if e != nil {
		return t, e
	}
	scope := CodingScope{id, rid, c, p.Binding.Workspace, effort, t.Digest}
	proof, e := checkCoding(ctx, h, scope, false, "")
	if e != nil {
		return t, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return t, e
	}
	defer tx.Rollback()
	st, e := s.states.ApplyIn(ctx, tx, id, rev, dispatchstate.Plan, dispatchstate.Evidence{})
	if e != nil {
		return t, e
	}
	st, e = s.states.ApplyIn(ctx, tx, id, st.Revision, dispatchstate.Assign, dispatchstate.Evidence{})
	if e != nil {
		return t, e
	}
	if e = reserveSharedAccount(ctx, tx, p.Candidate, rid); e != nil {
		return t, e
	}
	_, e = s.queue.SupervisedReserveIn(ctx, tx, id, st.Revision, dispatchstate.Reserve, dispatchstate.Evidence{RunID: rid}, p.QueueWorktree, scope.Directory)
	if e != nil {
		return t, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO dispatch_coding_v1(task,run,scope,effort,message,stage,binding,reserved_ms) VALUES(?,?,?,?,?,'reserved',?,?)", id, rid, scope.Digest(), effort, message, proof.identity(), time.Now().UnixMilli()); e != nil {
		return t, e
	}
	if e = tx.Commit(); e != nil {
		return t, e
	}
	life, cancel := context.WithTimeout(context.WithoutCancel(ctx), 95*time.Second)
	defer cancel()
	action, end := context.WithTimeout(ctx, 85*time.Second)
	defer end()
	// A future coding host must fence actual reads, writes, subprocesses and budget. The native
	// command's cwd, sandbox request and local timer alone do not enforce those properties.
	e = s.runNewCoding(action, life, h, p, scope, message, prompt, proof.identity())
	save, done := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer done()
	if e != nil {
		if errors.Is(e, errCodingScopeDrift) {
			_, _ = s.db.ExecContext(save, "UPDATE dispatch_coding_v1 SET stage='scope-conflict',observed_ms=? WHERE task=? AND run=? AND terminal=''", time.Now().UnixMilli(), id, rid)
		}
		s.markCodingUnknown(save, scope)
	}
	t, readErr := s.Read(save, id)
	if readErr != nil {
		return t, readErr
	}
	if t.Coding != nil && t.Coding.Stage == "no-turn-submitted" {
		return t, nil
	}
	if e != nil {
		return t, errors.Join(dispatchflow.ErrUncertain, e)
	}
	return t, nil
}
func (s *Service) markCodingUnknown(ctx context.Context, scope CodingScope) {
	st, e := s.states.Read(ctx, scope.Task)
	if e == nil && st.RunID == scope.Run && (st.Phase == dispatchstate.Starting || st.Phase == dispatchstate.Running) {
		_, _ = s.states.Apply(ctx, scope.Task, st.Revision, dispatchstate.ObserveUncertainRun, dispatchstate.Evidence{RunID: scope.Run})
	}
}
func (s *Service) codingStage(ctx context.Context, sc CodingScope, from, to, thread, turn string) error {
	r, e := s.db.ExecContext(ctx, `UPDATE dispatch_coding_v1 SET stage=?,thread=?,turn=?,observed_ms=? WHERE task=? AND run=? AND scope=? AND stage=? AND terminal=''`, to, thread, turn, time.Now().UnixMilli(), sc.Task, sc.Run, sc.Digest(), from)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil || n != 1 {
		return dispatchflow.ErrUncertain
	}
	return nil
}

// Request only records intent. It NEVER reports a stopped process. Only the live peer for
// the exact registered thread and turn sends an interrupt; a lost peer is not replaced.
func (s *Service) RequestCodexInterrupt(ctx context.Context, id, run string) (Task, error) {
	if len(id) != 32 || len(run) != 32 {
		return Task{}, ErrInput
	}
	t, e := s.Read(ctx, id)
	if e != nil {
		return t, e
	}
	if t.Coding == nil || t.RunID != run {
		return t, dispatchstate.ErrTransition
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return t, e
	}
	defer tx.Rollback()
	// Unlike a timeout, winning this CAS proves this authority can never transmit
	// turn/start. A possibly created empty native thread is not a model turn.
	r, e := tx.ExecContext(ctx, `UPDATE dispatch_coding_v1 SET stop=1,stage='no-turn-submitted',observed_ms=? WHERE task=? AND run=? AND terminal='' AND stage IN ('reserved','thread-requested','thread-known')`, time.Now().UnixMilli(), id, run)
	if e != nil {
		return t, e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return t, e
	}
	if n == 1 {
		st, e := s.states.ReadIn(ctx, tx, id)
		if e != nil {
			return t, e
		}
		ev := dispatchstate.Evidence{RunID: run, Receipt: dispatchadapter.TextDigest("local-no-turn-sent:" + id + ":" + run)}
		if e = s.queue.CancelUnsubmittedIn(ctx, tx, id, st.Revision, ev); e != nil {
			return t, e
		}
		if e = finishSharedAccount(ctx, tx, t.Choice.target(), run, time.Now()); e != nil {
			return t, e
		}
	} else {
		r, e = tx.ExecContext(ctx, `UPDATE dispatch_coding_v1 SET stop=1 WHERE task=? AND run=? AND terminal='' AND stage IN ('turn-requested','tracking')`, id, run)
		if e != nil {
			return t, e
		}
		n, e = r.RowsAffected()
		if e != nil || n != 1 {
			return t, dispatchstate.ErrTransition
		}
	}
	if e = tx.Commit(); e != nil {
		return t, e
	}
	return s.Read(ctx, id)
}

// Native "completed" is evidence that the model finished a turn, not a passing
// software task. Preserve the physical worktree lease for objective diff/test review.
// An interrupted/failed run might have partial writes: do not manufacture a checkpoint.
func (s *Service) codingTerminal(ctx context.Context, sc CodingScope, physical dispatchqueue.Worktree, thread, turn, status, source string) error {
	if (source != "turn/completed" && source != "thread/read") || s.queue.CheckHeldCodingRun(ctx, sc.Task, sc.Run, physical, sc.Directory) != nil {
		return dispatchflow.ErrUncertain
	}

	if !nativeID(thread) || !nativeID(turn) || (status != "completed" && status != "interrupted" && status != "failed") {
		return dispatchflow.ErrUncertain
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	receipt := codingTerminalReceipt(sc.Digest(), thread, turn, status)
	r, e := tx.ExecContext(ctx, `UPDATE dispatch_coding_v1 SET stage='terminal',turn=?,terminal=?,receipt=?,observed_ms=?,terminal_source=? WHERE task=? AND run=? AND scope=? AND thread=? AND (turn='' OR turn=?) AND stage IN ('turn-requested','tracking') AND terminal=''`, turn, status, receipt, time.Now().UnixMilli(), source, sc.Task, sc.Run, sc.Digest(), thread, turn)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil || n != 1 {
		var prior string
		if e == nil && tx.QueryRowContext(ctx, "SELECT receipt FROM dispatch_coding_v1 WHERE task=? AND run=? AND scope=? AND thread=? AND turn=? AND terminal=?", sc.Task, sc.Run, sc.Digest(), thread, turn, status).Scan(&prior) == nil && prior == receipt {
			return nil
		}
		return dispatchflow.ErrUncertain
	}
	st, e := s.states.ReadIn(ctx, tx, sc.Task)
	if e != nil || st.RunID != sc.Run {
		return dispatchflow.ErrUncertain
	}
	ev := dispatchstate.Evidence{RunID: sc.Run, Receipt: receipt}
	if st.Phase == dispatchstate.Starting {
		st, e = s.states.ApplyIn(ctx, tx, sc.Task, st.Revision, dispatchstate.ConfirmStarted, ev)
		if e != nil {
			return e
		}
	}
	if status == "completed" {
		_, e = s.states.ApplyIn(ctx, tx, sc.Task, st.Revision, dispatchstate.ConfirmExit, ev)
	} else if st.Phase == dispatchstate.Running {
		_, e = s.states.ApplyIn(ctx, tx, sc.Task, st.Revision, dispatchstate.ObserveUncertainRun, ev)
	} else if st.Phase != dispatchstate.NeedsEvidence {
		return dispatchflow.ErrUncertain
	}
	if e != nil {
		return e
	}
	if e = finishSharedAccount(ctx, tx, sc.Choice.target(), sc.Run, time.Now()); e != nil {
		return e
	}
	return tx.Commit()
}
