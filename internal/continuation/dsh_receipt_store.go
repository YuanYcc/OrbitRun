// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"context"
	"database/sql"

	"github.com/onllm-dev/onwatch/v2/internal/dshingress"
)

// This envelope is the trusted owner's pre-send scope, *not* an authorization or
// an action available from a renderer. hostBinding must bind the actual DSH binary,
// native model/provider, account, isolation and enforced budget. A wallet balance,
// an OS PID, a provider/model label or working single-call manual route is not one.
type B3DSHAdmission struct {
	Relay, TargetTask, TargetRun, Workspace, HostBinding, Pin, LeaseTransfer, InputSHA, Message, Provider string
	Target                                                                                                Target
}

func (a B3DSHAdmission) Commitment() string {
	return hash([]any{"orbitrun:b3-dsh-presend-scope:v1", a})
}
func dshAdmission(q B3ReceiptQuery, provider string) B3DSHAdmission {
	return B3DSHAdmission{q.Relay, q.TargetTask, q.TargetRun, q.Workspace, q.HostBinding, q.Pin, q.LeaseTransfer, q.InputSHA, q.Message, provider, q.Target}
}

// No other layer is allowed to insert a summary, import an archive, fabricate an
// admission, or open a provider on lookup. This private row is written only after
// the frozen generic B3 guard, actual native evidence and original registered
// owner agree. No default production transport provides those preconditions yet.
const dshB3Schema = `CREATE TABLE IF NOT EXISTS relay_b3_dsh_original(
 target_run TEXT PRIMARY KEY, operation TEXT NOT NULL UNIQUE, admission_sha TEXT NOT NULL,
 provider TEXT NOT NULL, native_message_sha TEXT NOT NULL, ingress_sha TEXT NOT NULL,
 session_sha TEXT NOT NULL,turn_sha TEXT NOT NULL,message_sha TEXT NOT NULL,input_sha TEXT NOT NULL,
 proof_sha TEXT NOT NULL, UNIQUE(session_sha,turn_sha));`

func dshRecord(q B3ReceiptQuery, f dshingress.Facts) string {
	return hash([]any{"orbitrun:b3-dsh-original:v1", q, f})
}

// SealB3DSHOriginal is internal program wiring for a future approved native owner,
// never an HTTP action. It does NOT create B3 source pins, send fences, permissions,
// target tasks, ACKs, or physical leases. Losing the native ACK or this record never
// permits a second send. Store only minimized digests, no original SDK bytes or text.
func (s *Service) SealB3DSHOriginal(ctx context.Context, relay string, native dshingress.Evidence) error {
	f, ok := native.Facts()
	if !ok || !b3ID(relay) {
		return ErrUncertain
	}
	q, _, err := s.b3Local(ctx, relay)
	if err != nil {
		return err
	}
	if q.Target.Platform != "deepseek-harness" || q.Target.Model != f.Model || !slug.MatchString(f.Provider) || f.AdmissionSHA != dshAdmission(q, f.Provider).Commitment() || f.MessageSHA != q.Message || f.InputSHA != q.InputSHA || f.SessionSHA != q.SessionSHA || f.TurnSHA != q.TurnSHA || !b3SHA(f.NativeMessageSHA) || !b3SHA(f.CompleteIngressSHA) {
		return ErrUncertain
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Take a fresh authorization snapshot within the same transaction that inserts the row.
	m, err := readMeta(ctx, tx, relay)
	if err != nil {
		return err
	}
	if authorized(relay, m, s.now(), false) != nil || m.spec.Destination != q.Target {
		return ErrApproval
	}
	var currentACK string
	if err = tx.QueryRowContext(ctx, "SELECT ack_evidence FROM relay_b3_native_acks WHERE dest_run=?", q.TargetRun).Scan(&currentACK); err != nil || currentACK != f.ACKDigest() {
		return ErrUncertain
	}
	if _, err = tx.ExecContext(ctx, dshB3Schema); err != nil {
		return err
	}
	proof := dshRecord(q, f)
	if _, err = tx.ExecContext(ctx, `INSERT INTO relay_b3_dsh_original VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`, q.TargetRun, q.Operation, f.AdmissionSHA, f.Provider, f.NativeMessageSHA, f.CompleteIngressSHA, q.SessionSHA, q.TurnSHA, q.Message, q.InputSHA, proof); err != nil {
		return err
	}
	row, err := readDSHOriginal(ctx, tx, q)
	if err != nil || row.CompleteIngressSHA != f.CompleteIngressSHA {
		return ErrUncertain
	}
	return tx.Commit()
}

// Read-only adapter for the frozen B3LocalReceiptReader. No file path, no public
// attachment ingestion, no provider/account calls; missing schema/row never matches.
type B3DSHLocalReader struct{ db *sql.DB }

func (s *Service) B3DSHLocalReader() B3DSHLocalReader { return B3DSHLocalReader{s.db} }

var _ B3LocalReceiptReader = B3DSHLocalReader{}

func (r B3DSHLocalReader) ReadOriginalB3Ingress(ctx context.Context, q B3ReceiptQuery) (B3Snapshot, error) {
	if r.db == nil || q.Target.Platform != "deepseek-harness" || !b3ID(q.TargetRun) || !b3SHA(q.Operation) {
		return B3Snapshot{}, ErrBlocked
	}
	return readDSHOriginal(ctx, r.db, q)
}
func readDSHOriginal(ctx context.Context, db reader, q B3ReceiptQuery) (B3Snapshot, error) {
	var none B3Snapshot
	var f dshingress.Facts
	var proof, ack string
	err := db.QueryRowContext(ctx, `SELECT admission_sha,provider,native_message_sha,ingress_sha,d.session_sha,d.turn_sha,d.message_sha,d.input_sha,proof_sha,a.ack_evidence
 FROM relay_b3_dsh_original d JOIN relay_b3_native_acks a ON a.dest_run=d.target_run WHERE d.target_run=? AND d.operation=?`, q.TargetRun, q.Operation).Scan(&f.AdmissionSHA, &f.Provider, &f.NativeMessageSHA, &f.CompleteIngressSHA, &f.SessionSHA, &f.TurnSHA, &f.MessageSHA, &f.InputSHA, &proof, &ack)
	f.Model = q.Target.Model
	if err != nil || ack != f.ACKDigest() || !b3SHA(proof) || !b3SHA(f.NativeMessageSHA) || !b3SHA(f.CompleteIngressSHA) || !slug.MatchString(f.Provider) || q.Target.Platform != "deepseek-harness" || f.AdmissionSHA != dshAdmission(q, f.Provider).Commitment() || f.SessionSHA != q.SessionSHA || f.TurnSHA != q.TurnSHA || f.MessageSHA != q.Message || f.InputSHA != q.InputSHA || proof != dshRecord(q, f) {
		return none, ErrUncertain
	}
	return B3Snapshot{Operation: q.Operation, HostBinding: q.HostBinding, CompleteIngressSHA: f.CompleteIngressSHA, Sealed: true, Accepted: []B3Acceptance{{Message: f.MessageSHA, InputSHA: f.InputSHA, NativeSessionSHA: f.SessionSHA, NativeTurnSHA: f.TurnSHA, Target: q.Target}}}, nil
}
