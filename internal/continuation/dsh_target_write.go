// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dshingress"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

// Private trusted-host capability. No shipping owner exists yet. The owner must
// validate the separate executable auto permission (NOT the legacy unbound
// review grant), hard budget, registered binary/account/provider/model/session
// and atomic transfer from a stopped, OS-write-fenced source, within this
// transaction. It holds the still-exclusive actual workspace and the dedicated
// SDK pipe through emit. This is not an RPC or a function for user-supplied data.
// On pre-existing fences, lost ACK or an uncertain commit, never call a new peer.
type b3DSHHeldPipe func(context.Context, *sql.Tx, b3Intent, dshingress.Scope, func(*os.File, b3AutoEvidence) error) error

// Single final protocol edge for the native owner: no process launch, URL, key,
// manual transcript, auto-grant issuance, worktree transfer, retry or receipt.
func (s *Service) writeNewDSHPrompt(ctx context.Context, v b3Intent, n dshingress.Scope, reviewed string, hold b3DSHHeldPipe) error {
	if hold == nil || ctx == nil || ctx.Err() != nil {
		return ErrBlocked
	}
	if v.Kind != "orbitrun:b3-intent:v1" || v.Target.Platform != "deepseek-harness" || !b3ID(v.Relay) || !b3ID(v.DestTask) || !b3ID(v.DestRun) || !b3ID(v.SourceRun) || !b3ID(n.ClientID) || !slug.MatchString(n.Session) || !slug.MatchString(n.Provider) || n.Model != v.Target.Model || v.DestRun == v.SourceRun || v.FencedMS != 0 || !b3SHA(v.Pin) || !b3SHA(v.HostBinding) || !b3SHA(v.LeaseTransfer) || !b3SHA(v.BudgetProof) || !b3SHA(v.PhysicalSHA) || !b3SHA(v.NativeDirSHA) || !b3SHA(v.SourceProof) || !b3SHA(v.GitProof) {
		return ErrInput
	}
	if !utf8.ValidString(reviewed) || len(reviewed) > 32768 || strings.TrimSpace(reviewed) == "" || handoff.ContainsSecret(reviewed) || v.InputSHA != n.InputSHA || dispatchadapter.TextDigest(reviewed) != v.InputSHA || dispatchadapter.TextDigest(n.ClientID) != v.Message {
		return ErrApproval
	}
	a := B3DSHAdmission{v.Relay, v.DestTask, v.DestRun, v.Workspace, v.HostBinding, v.Pin, v.LeaseTransfer, v.InputSHA, v.Message, n.Provider, v.Target}
	if n.AdmissionSHA != a.Commitment() {
		return ErrApproval
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	m, err := readMeta(ctx, tx, v.Relay)
	if err != nil {
		return err
	}
	now := s.now()
	if m.spec.Mode != "provider" || m.spec.Source.Platform != "codex" || !b3ID(m.spec.SourceTaskID) || m.spec.SourceTaskID == v.DestTask || m.spec.Destination != v.Target || m.spec.Workspace != v.Workspace || bPair(v.Relay, m) != v.Pair || authorized(v.Relay, m, now, false) != nil || v.PinnedMS <= 0 || v.TransferMS < v.PinnedMS || v.TransferMS > now.UnixMilli() || hash([]string{"orbitrun:b-source-only/v1", v.Pair, v.SourceRun, v.SourceProof, v.GitProof}) != v.Pin {
		return ErrApproval
	}
	// Require the independent executable opt-in before invoking even the
	// holder. A holder may be preparing custody, not merely checking data.
	var autoExpires int64
	err = tx.QueryRowContext(ctx, `SELECT expires_ms FROM relay_b3_auto_optins
 WHERE relay=? AND scope=? AND approved_ms>0 AND approved_ms<=? AND expires_ms>? AND revoked=0`,
		v.Relay, b3AutoOptIn(v), v.TransferMS, now.UnixMilli()).Scan(&autoExpires)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrApproval
	}
	if err != nil {
		return err
	}
	var called, attempted, wrote atomic.Bool
	err = hold(ctx, tx, v, n, func(pipe *os.File, evidence b3AutoEvidence) error {
		if !called.CompareAndSwap(false, true) || ctx.Err() != nil || pipe == nil {
			return ErrBlocked
		}
		if err := checkB3AutoEvidence(v, m, evidence, s.now()); err != nil {
			return err
		}
		info, e := pipe.Stat()
		if e != nil || info.Mode()&os.ModeNamedPipe == 0 {
			return ErrBlocked
		}
		deadline := time.Now().Add(time.Second)
		if t, ok := ctx.Deadline(); ok && t.Before(deadline) {
			deadline = t
		}
		if pipe.SetWriteDeadline(deadline) != nil {
			return ErrBlocked
		}
		defer pipe.SetWriteDeadline(time.Time{})
		// A live OS capability remains mandatory; these independent local rows
		// prevent applying it to an unrelated target, run or physical checkout.
		var choice []byte
		var current dispatchapp.Choice
		var root, admin, scope string
		e = tx.QueryRowContext(ctx, `SELECT d.choice,src.rootkey,src.gitkey,sw.scopekey FROM dispatch_meta d
   JOIN dispatch_tasks t ON t.id=d.id JOIN dispatchq_entries dst ON dst.task=d.id
   JOIN dispatchq_entries src ON src.task=? AND src.rootkey=dst.rootkey AND src.gitkey=dst.gitkey
   JOIN dispatchq_scopes sw ON sw.task=src.task JOIN dispatchq_scopes dw ON dw.task=dst.task AND dw.scopekey=sw.scopekey
   JOIN dispatchq_leases dl ON dl.task=dst.task AND dl.run=?
   WHERE d.id=? AND d.digest=? AND json_extract(CAST(t.snapshot AS TEXT),'$.RunID')=dl.run
    AND json_extract(CAST(t.snapshot AS TEXT),'$.Phase')='starting'
    AND NOT EXISTS (SELECT 1 FROM dispatchq_leases WHERE task=src.task)`,
			m.spec.SourceTaskID, v.DestRun, v.DestTask, v.InputSHA).Scan(&choice, &root, &admin, &scope)
		if e != nil || len(choice) > 4096 || json.Unmarshal(choice, &current) != nil || string(current.Platform) != v.Target.Platform || current.Account != v.Target.Account || current.Model != v.Target.Model || current.Workspace != v.Workspace || root == "" || admin == "" || scope == "" || hash([]string{"orbitrun:b3-physical-enrollment:v1", root, admin, scope}) != v.PhysicalSHA {
			return ErrBlocked
		}
		// Only private original source pin + independent target grant may participate.
		// A new insert is the irreversible atomic send fence; historical B3 intents
		// (even ones recorded before the first HTTP/pipe ACK) must NEVER be used.
		v.FencedMS = s.now().UnixMilli()
		if !m.spec.ExpiresAt.After(s.now()) || v.FencedMS < v.TransferMS {
			return ErrApproval
		}
		body, e := json.Marshal(v)
		if e != nil {
			return ErrInput
		}
		var grantExpires int64
		e = tx.QueryRowContext(ctx, `INSERT INTO relay_b3_intents(relay,dest_task,dest_run,message,body)
   SELECT ?,?,?,?,? FROM relay_b_source_pins p JOIN relay_b3_receive_grants g ON g.relay=p.task
   WHERE p.task=? AND p.digest=? AND g.scope=? AND length(g.approval_proof)=64
    AND g.approval_proof NOT GLOB '*[^0-9a-f]*' AND g.approval_proof<>hex(zeroblob(32))
    AND g.approved_ms>=? AND g.approved_ms<=? AND g.expires_ms>? AND g.revoked=0
    AND NOT EXISTS (SELECT 1 FROM relay_send_fences WHERE run=?)
    AND NOT EXISTS (SELECT 1 FROM relay_b3_native_acks WHERE dest_run=?)
    AND NOT EXISTS (SELECT 1 FROM dispatch_native_receipts WHERE run=?)
   ON CONFLICT DO NOTHING RETURNING (SELECT expires_ms FROM relay_b3_receive_grants WHERE relay=?)`, v.Relay, v.DestTask, v.DestRun, v.Message, body, v.Relay, v.Pin, v.scope(), v.PinnedMS, v.TransferMS, v.FencedMS, v.DestRun, v.DestRun, v.DestRun, v.Relay).Scan(&grantExpires)
		if errors.Is(e, sql.ErrNoRows) {
			return ErrBlocked
		}
		if e != nil {
			return e
		}
		validUntil := m.spec.ExpiresAt
		if grantEnd := time.UnixMilli(grantExpires); grantEnd.Before(validUntil) {
			validUntil = grantEnd
		}
		if autoEnd := time.UnixMilli(autoExpires); autoEnd.Before(validUntil) {
			validUntil = autoEnd
		}
		if evidenceEnd := b3EvidenceExpires(evidence, m.spec.Rules); evidenceEnd.Before(validUntil) {
			validUntil = evidenceEnd
		}
		if err := checkB3AutoEvidence(v, m, evidence, s.now()); err != nil {
			return err
		}
		if !validUntil.After(s.now()) {
			return ErrApproval
		}
		if validUntil.Before(deadline) && pipe.SetWriteDeadline(validUntil) != nil {
			return ErrBlocked
		}
		line, e := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": n.ClientID, "method": "session/prompt", "params": map[string]any{"sessionId": n.Session, "contentBlocks": []map[string]string{{"type": "text", "text": reviewed}}}})
		if e != nil {
			return ErrInput
		}
		// Never return a local-commit or pipe error as "not sent". No replay.
		attempted.Store(true)
		if tx.Commit() != nil || ctx.Err() != nil || !validUntil.After(s.now()) || checkB3AutoEvidence(v, m, evidence, s.now()) != nil {
			return ErrUncertain
		}
		line = append(line, '\n')
		num, e := pipe.Write(line)
		if e != nil || num != len(line) {
			return ErrUncertain
		}
		wrote.Store(true)
		return nil
	})
	if err != nil {
		if attempted.Load() {
			return ErrUncertain
		}
		return err
	}
	if !attempted.Load() {
		return ErrBlocked
	}
	// Even a successful complete write has no native receipt. Check the original
	// DSH ingress later; do not advance a task or indicate acceptance here.
	if !wrote.Load() {
		return ErrUncertain
	}
	return nil
}
