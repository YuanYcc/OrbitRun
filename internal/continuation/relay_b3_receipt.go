// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"strings"
)

// Receipt auditing only. NO method to start/send, grant execution rights, mint a stop,
// accept imported files, read credentials, or release a source/target lease. The dedicated
// journal and explicit target grant must be written by a FUTURE trusted owner. The
// legacy one-shot chat runner cannot create them. An empty table is a blocked feature.
const b3Schema = `
CREATE TABLE IF NOT EXISTS relay_b3_intents(
 relay TEXT PRIMARY KEY REFERENCES relay_plans(id), dest_task TEXT NOT NULL UNIQUE,
 dest_run TEXT NOT NULL UNIQUE, message TEXT NOT NULL UNIQUE, body BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS relay_b3_receive_grants(
 relay TEXT PRIMARY KEY REFERENCES relay_plans(id), scope TEXT NOT NULL, approval_proof TEXT NOT NULL,
 approved_ms INTEGER NOT NULL,expires_ms INTEGER NOT NULL,revoked INTEGER NOT NULL DEFAULT 0);
-- Separate executable opt-in, provisioned only by a trusted native owner.
CREATE TABLE IF NOT EXISTS relay_b3_auto_optins(
 relay TEXT PRIMARY KEY REFERENCES relay_plans(id), scope TEXT NOT NULL,
 approved_ms INTEGER NOT NULL, expires_ms INTEGER NOT NULL, revoked INTEGER NOT NULL DEFAULT 0);
-- This acknowledgement is learned *after* send. Never invent a target turn ID
-- in a pre-send intent. Only a qualified observer of the original registered
-- transport may record it. This version has no writer or manual import path.
CREATE TABLE IF NOT EXISTS relay_b3_native_acks(
 dest_run TEXT PRIMARY KEY, admission_scope TEXT NOT NULL, session_sha TEXT NOT NULL,
 turn_sha TEXT NOT NULL, message_sha TEXT NOT NULL, input_sha TEXT NOT NULL,
 ack_evidence TEXT NOT NULL, UNIQUE(session_sha,turn_sha));`

type b3Intent struct {
	Kind, Relay, Pair, SourceRun, SourceProof, GitProof, Pin                                                            string
	DestTask, DestRun, Message, Workspace, HostBinding, InputSHA, LeaseTransfer, BudgetProof, NativeDirSHA, PhysicalSHA string
	Target                                                                                                              Target
	// Historical handoff in the supervisor's *local* clock: source pin was sealed
	// while the original writer was frozen; a single target lease was enrolled and
	// this immutable send fence committed before any transport bytes. Not provider time.
	PinnedMS, TransferMS, FencedMS int64
}

func (v b3Intent) scope() string {
	return hash([]any{"orbitrun:b3-independent-destination-grant:v1", v.Relay, v.Pair, v.SourceRun, v.Pin, v.DestTask, v.DestRun, v.Message, v.Workspace, v.HostBinding, v.InputSHA, v.Target, v.BudgetProof, v.NativeDirSHA, v.PhysicalSHA})
}
func b3SHA(s string) bool { return hex64.MatchString(s) && strings.Trim(s, "0") != "" }
func b3ID(s string) bool  { return hexTask.MatchString(s) && strings.Trim(s, "0") != "" }

// A trusted read-only receiver may correlate an ORIGINAL native turn with durable
// ingress records. Never query an account, start a peer, poll a remote endpoint,
// create a session or search the latest task. Read the complete captured ingress
// for this sender operation, including duplicates; not just a row matching message.
// No production receiver currently meets this contract.
type B3ReceiptQuery struct {
	Relay, TargetTask, TargetRun, Workspace, HostBinding, Pin, LeaseTransfer, InputSHA, Message, Operation, SessionSHA, TurnSHA string
	Target                                                                                                                      Target
}
type B3Acceptance struct {
	Message, InputSHA, NativeSessionSHA, NativeTurnSHA string
	Target                                             Target
}
type B3Snapshot struct {
	Operation, HostBinding, CompleteIngressSHA string
	Sealed                                     bool
	Accepted                                   []B3Acceptance
}
type B3LocalReceiptReader interface {
	ReadOriginalB3Ingress(context.Context, B3ReceiptQuery) (B3Snapshot, error)
}
type B3ReceiptCheck struct {
	Evidence   string `json:"observation,omitempty"`
	Reason     string `json:"reason"`
	ExactlyOne bool   `json:"oneNativeAcceptance"`
	MaySend    bool   `json:"maySend"`
	TaskPassed bool   `json:"taskPassed"`
}

func (s *Service) b3Local(ctx context.Context, id string) (B3ReceiptQuery, string, error) {
	var blank B3ReceiptQuery
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return blank, "local_ledger_unavailable", e
	}
	defer tx.Rollback()
	m, e := readMeta(ctx, tx, id)
	if e != nil {
		return blank, "relay_missing", e
	}
	if m.spec.Mode != "provider" || !b3ID(m.spec.SourceTaskID) || m.spec.Source.Platform != "codex" {
		return blank, "original_product_source_required", ErrBlocked
	}
	if authorized(id, m, s.now(), false) != nil {
		return blank, "independent_endpoint_reviews_missing", ErrApproval
	}
	var pin string
	if e = tx.QueryRowContext(ctx, "SELECT digest FROM relay_b_source_pins WHERE task=?", id).Scan(&pin); e != nil || !b3SHA(pin) {
		return blank, "b2_product_source_pin_missing", ErrBlocked
	}
	var body []byte
	var dt, dr, msg string
	e = tx.QueryRowContext(ctx, "SELECT dest_task,dest_run,message,body FROM relay_b3_intents WHERE relay=?", id).Scan(&dt, &dr, &msg, &body)
	if errors.Is(e, sql.ErrNoRows) {
		return blank, "no_registered_target_send_fence", ErrBlocked
	}
	if e != nil {
		return blank, "local_ledger_unavailable", e
	}
	var v b3Intent
	now := s.now().UnixMilli()
	if !canonicalDecode(body, &v) || v.Kind != "orbitrun:b3-intent:v1" || v.Relay != id || v.Pair != bPair(id, m) || v.Target != m.spec.Destination || v.Workspace != m.spec.Workspace || v.Pin != pin || !b3ID(v.SourceRun) || !b3ID(dt) || !b3ID(dr) || !b3SHA(msg) || v.DestTask != dt || v.DestRun != dr || v.Message != msg || dt == m.spec.SourceTaskID || dr == v.SourceRun || !b3SHA(v.SourceProof) || !b3SHA(v.GitProof) || !b3SHA(v.HostBinding) || !b3SHA(v.LeaseTransfer) || !b3SHA(v.InputSHA) || !b3SHA(v.BudgetProof) || !b3SHA(v.NativeDirSHA) || !b3SHA(v.PhysicalSHA) || v.PinnedMS <= 0 || v.TransferMS < v.PinnedMS || v.FencedMS < v.TransferMS || v.FencedMS > now || hash([]string{"orbitrun:b-source-only/v1", v.Pair, v.SourceRun, v.SourceProof, v.GitProof}) != pin {
		return blank, "source_handoff_or_original_target_fence_mismatch", ErrUncertain
	}
	var scope, proof string
	var issued, expires int64
	var revoked int
	e = tx.QueryRowContext(ctx, "SELECT scope,approval_proof,approved_ms,expires_ms,revoked FROM relay_b3_receive_grants WHERE relay=?", id).Scan(&scope, &proof, &issued, &expires, &revoked)
	if e != nil || scope != v.scope() || !b3SHA(proof) || issued < v.PinnedMS || issued > v.TransferMS || expires <= now || revoked != 0 {
		return blank, "independent_target_admission_missing_or_changed", ErrApproval
	}

	// Join the ACTUAL local target task, native run receipt, AND physical queue
	// enrollment. A valid but unrelated existing conversation cannot satisfy this.
	var choice, rt, rc []byte
	var actualRun, actualInput, start string
	e = tx.QueryRowContext(ctx, `SELECT d.choice,d.digest,json_extract(CAST(t.snapshot AS TEXT),'$.RunID'),r.target,r.receipt,r.start_receipt
 FROM dispatch_meta d JOIN dispatch_tasks t ON t.id=d.id JOIN dispatch_native_receipts r ON r.task=d.id AND r.run=? WHERE d.id=?`, dr, dt).Scan(&choice, &actualInput, &actualRun, &rt, &rc, &start)
	var current dispatchapp.Choice
	var nt dispatchadapter.Target
	var nr dispatchadapter.Receipt
	if e != nil || len(choice) > 4096 || len(rt) > 8192 || len(rc) > 8192 || json.Unmarshal(choice, &current) != nil || json.Unmarshal(rt, &nt) != nil || json.Unmarshal(rc, &nr) != nil || actualRun != dr || actualInput != v.InputSHA || string(current.Platform) != v.Target.Platform || current.Account != v.Target.Account || current.Model != v.Target.Model || current.Workspace != v.Workspace || nt.Platform != current.Platform || nt.Account != current.Account || nt.Model != current.Model || dispatchadapter.TextDigest(nt.Workspace) != v.NativeDirSHA || nr.Platform != nt.Platform || nr.RunID != dr || !b3SHA(start) || !nr.NativeSessionObserved || !slug.MatchString(nr.SessionID) || !b3SHA(nr.EvidenceID) || nr.ObservedModel != current.Model || nr.Status != dispatchadapter.NativeTurnFinished {
		return blank, "product_target_task_or_native_receipt_unverified", ErrUncertain
	}
	var rootKey, adminKey, scopeKey string
	e = tx.QueryRowContext(ctx, `SELECT a.rootkey,a.gitkey,x.scopekey FROM dispatchq_entries a JOIN dispatchq_entries b ON a.rootkey=b.rootkey AND a.gitkey=b.gitkey JOIN dispatchq_scopes x ON x.task=a.task JOIN dispatchq_scopes y ON y.task=b.task AND x.scopekey=y.scopekey WHERE a.task=? AND b.task=? AND a.rootkey<>'' AND a.gitkey<>'' AND x.scopekey<>''`, m.spec.SourceTaskID, dt).Scan(&rootKey, &adminKey, &scopeKey)
	if e != nil || hash([]string{"orbitrun:b3-physical-enrollment:v1", rootKey, adminKey, scopeKey}) != v.PhysicalSHA {
		return blank, "target_original_physical_workspace_unverified", ErrUncertain
	}
	session := dispatchadapter.TextDigest(nr.SessionID)
	// Legacy Claude stream receipts attest a session, not which turn produced
	// this acceptance. Before consulting the complete native ingress, require a
	// second, durably captured ACK of the original registered submission.
	var ackScope, ackSession, turn, ackMessage, ackInput, ack string
	e = tx.QueryRowContext(ctx, "SELECT admission_scope,session_sha,turn_sha,message_sha,input_sha,ack_evidence FROM relay_b3_native_acks WHERE dest_run=?", dr).Scan(&ackScope, &ackSession, &turn, &ackMessage, &ackInput, &ack)
	if e != nil || ackScope != scope || ackSession != session || ackMessage != msg || ackInput != v.InputSHA || !b3SHA(turn) || !b3SHA(ack) {
		return blank, "original_native_turn_ack_missing_or_mismatched", ErrUncertain
	}
	op := hash([]any{"orbitrun:b3-receive-after-single-fence:v1", v, scope, proof, issued, expires, nr.EvidenceID, start, session, turn, ack})
	return B3ReceiptQuery{id, dt, dr, v.Workspace, v.HostBinding, pin, v.LeaseTransfer, v.InputSHA, msg, op, session, turn, v.Target}, "", nil
}

// The caller cannot supply identities, receipt JSON, paths or evidence digests.
// A known failure or unknown read never opens a sending/retry path.
func (s *Service) CheckB3Receipt(ctx context.Context, id string, reader B3LocalReceiptReader) (B3ReceiptCheck, error) {
	out := B3ReceiptCheck{Reason: "original_relay_required"}
	if !b3ID(id) {
		return out, ErrInput
	}
	q, why, e := s.b3Local(ctx, id)
	if e != nil {
		out.Reason = why
		return out, e
	}
	// Route by the authorized target read from this ledger, never by request
	// fields or an injected resolver. DSH looks up only its already sealed row.
	if q.Target.Platform == "deepseek-harness" {
		reader = s.B3DSHLocalReader()
	}
	if reader == nil {
		out.Reason = "no_bound_readonly_original_receiver"
		return out, ErrBlocked
	}
	observed, e := reader.ReadOriginalB3Ingress(ctx, q)
	if e != nil || !observed.Sealed || observed.Operation != q.Operation || observed.HostBinding != q.HostBinding || !b3SHA(observed.CompleteIngressSHA) {
		out.Reason = "original_ingress_unknown_never_replay"
		return out, ErrUncertain
	}
	if len(observed.Accepted) != 1 {
		out.Reason = "missing_or_multiple_native_acceptances_never_replay"
		return out, ErrUncertain
	}
	a := observed.Accepted[0]
	if a.Message != q.Message || a.InputSHA != q.InputSHA || a.Target != q.Target || a.NativeSessionSHA != q.SessionSHA || a.NativeTurnSHA != q.TurnSHA {
		out.Reason = "native_target_or_message_mismatch_never_replay"
		return out, ErrUncertain
	}
	again, why, e := s.b3Local(ctx, id)
	if e != nil {
		out.Reason = why
		return out, e
	}
	if again != q {
		out.Reason = "authorization_or_fence_changed_during_read"
		return out, ErrUncertain
	}
	out.ExactlyOne = true
	out.Evidence = hash([]any{"orbitrun:b3-receive-only:v1", q.Operation, observed.CompleteIngressSHA, a})
	out.Reason = "one_acceptance_observed_output_and_task_unverified"
	return out, nil
}
