// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"context"
	"encoding/json"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type b3TestRead func(context.Context, B3ReceiptQuery) (B3Snapshot, error)

func (f b3TestRead) ReadOriginalB3Ingress(c context.Context, q B3ReceiptQuery) (B3Snapshot, error) {
	return f(c, q)
}

// Populate only a temporary SQLite DB with explicitly synthetic signed-off facts.
// Nothing here is a native receiver, account approval or physical lease transfer.
func TestB3OriginalReceiverOnly(t *testing.T) {
	ctx := context.Background()
	db := serviceDB(t, filepath.Join(t.TempDir(), "private.db"))
	svc, e := New(ctx, db, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = dispatchapp.New(ctx, db, nil); e != nil {
		t.Fatal(e)
	}
	sql := func(s string, a ...any) {
		t.Helper()
		if _, e = db.ExecContext(ctx, s, a...); e != nil {
			t.Fatal(s, e)
		}
	}
	j := func(a any) []byte { v, _ := json.Marshal(a); return v }
	now := time.Now()
	p := Example(now)
	p.Mode = "provider"
	p.SourceTaskID = strings.Repeat("1", 32)
	p.Source = Target{"codex", "local-a", "src-1"}
	p.Destination = Target{string(dispatchadapter.Claude), "local-b", "dest-2"}
	v := draft(t, svc, p)
	calls := 0
	variant := ""
	reader := b3TestRead(func(ctx context.Context, q B3ReceiptQuery) (B3Snapshot, error) {
		calls++
		got := B3Snapshot{Operation: q.Operation, HostBinding: q.HostBinding, CompleteIngressSHA: hash("complete local fixture ingress"), Sealed: true, Accepted: []B3Acceptance{{q.Message, q.InputSHA, q.SessionSHA, hash("original-target-turn"), q.Target}}}
		switch variant {
		case "absent":
			got.Accepted = nil
		case "second":
			got.Accepted = append(got.Accepted, got.Accepted[0])
		case "target":
			got.Accepted[0].Target.Account = "other"
		case "payload":
			got.Accepted[0].InputSHA = hash("wrong input")
		case "session":
			got.Accepted[0].NativeSessionSHA = hash("unrelated native session")
		case "turn":
			got.Accepted[0].NativeTurnSHA = hash("a different turn in the same native session")
		case "incomplete":
			got.Sealed = false
		case "foreign":
			got.Operation = hash("foreign operation")
		case "revoked-during-read":
			sql("UPDATE relay_b3_receive_grants SET revoked=1 WHERE relay=?", v.ID)
		}
		return got, nil
	})
	mustBlock := func(reason string, read bool) {
		t.Helper()
		old := calls
		out, e := svc.CheckB3Receipt(ctx, v.ID, reader)
		if e == nil || out.Reason != reason || out.ExactlyOne || out.MaySend || out.TaskPassed || out.Evidence != "" || (calls != old) != read {
			t.Fatal(reason, out, e, calls-old)
		}
	}
	mustBlock("independent_endpoint_reviews_missing", false)
	if _, e = svc.Approve(ctx, v.ID, "source", v.SourceApproval); e != nil {
		t.Fatal(e)
	}
	if _, e = svc.Approve(ctx, v.ID, "destination", v.DestinationApproval); e != nil {
		t.Fatal(e)
	}
	mustBlock("b2_product_source_pin_missing", false)
	m, e := readMeta(ctx, db, v.ID)
	if e != nil {
		t.Fatal(e)
	}
	a := b3Intent{Kind: "orbitrun:b3-intent:v1", Relay: v.ID, Pair: bPair(v.ID, m), SourceRun: strings.Repeat("2", 32), SourceProof: hash("source terminal and fence"), GitProof: hash("index and bytes"), DestTask: strings.Repeat("3", 32), DestRun: strings.Repeat("4", 32), Message: dispatchadapter.TextDigest("original-client-uuid"), Workspace: p.Workspace, HostBinding: hash("target enrollment"), InputSHA: dispatchadapter.TextDigest("synthetic reviewed summary"), LeaseTransfer: hash("exclusive handover record"), BudgetProof: hash("bound hard cap"), NativeDirSHA: dispatchadapter.TextDigest("/synthetic/test-checkout"), PhysicalSHA: hash([]string{"orbitrun:b3-physical-enrollment:v1", "root-key", "admin-key", "scope-key"}), Target: p.Destination, PinnedMS: now.Add(-time.Minute).UnixMilli(), TransferMS: now.Add(-15 * time.Second).UnixMilli(), FencedMS: now.Add(-5 * time.Second).UnixMilli()}
	a.Pin = hash([]string{"orbitrun:b-source-only/v1", a.Pair, a.SourceRun, a.SourceProof, a.GitProof})
	sql("INSERT INTO relay_b_source_pins VALUES(?,?)", v.ID, a.Pin)
	mustBlock("no_registered_target_send_fence", false)
	sql("INSERT INTO relay_b3_intents VALUES(?,?,?,?,?)", v.ID, a.DestTask, a.DestRun, a.Message, j(a))
	mustBlock("independent_target_admission_missing_or_changed", false)
	sql("INSERT INTO relay_b3_receive_grants VALUES(?,?,?,?,?,0)", v.ID, a.scope(), hash("separate receiver consent"), a.PinnedMS+1000, now.Add(time.Hour).UnixMilli())
	mustBlock("product_target_task_or_native_receipt_unverified", false)
	ch := dispatchapp.Choice{Platform: dispatchadapter.Claude, Account: a.Target.Account, Model: a.Target.Model, Workspace: a.Workspace}
	sql("INSERT INTO dispatch_meta VALUES(?,?,?,?)", a.DestTask, now.Unix(), j(ch), a.InputSHA)
	sql("INSERT INTO dispatch_tasks VALUES(?,?,1)", a.DestTask, j(map[string]string{"RunID": a.DestRun}))
	nt := dispatchadapter.Target{Platform: ch.Platform, Account: ch.Account, Model: ch.Model, Workspace: "/synthetic/test-checkout"}
	nr := dispatchadapter.Receipt{RunID: a.DestRun, Platform: ch.Platform, SessionID: "native-session-123", Status: dispatchadapter.NativeTurnFinished, NativeSessionObserved: true, ObservedModel: ch.Model, EvidenceID: hash("original native receipt")}
	sql("INSERT INTO dispatch_native_receipts VALUES(?,?,?,?,?)", a.DestRun, a.DestTask, j(nt), j(nr), hash("native start"))
	for i, task := range []string{p.SourceTaskID, a.DestTask} {
		sql("INSERT INTO dispatchq_entries VALUES(?,?,0,?,?)", i+1, task, "root-key", "admin-key")
		sql("INSERT INTO dispatchq_scopes VALUES(?,?)", task, "scope-key")
	}
	sql("UPDATE dispatchq_scopes SET scopekey='other' WHERE task=?", a.DestTask)
	mustBlock("target_original_physical_workspace_unverified", false)
	sql("UPDATE dispatchq_scopes SET scopekey='scope-key' WHERE task=?", a.DestTask)
	nr.SessionID = ""
	sql("UPDATE dispatch_native_receipts SET receipt=?", j(nr))
	mustBlock("product_target_task_or_native_receipt_unverified", false)
	nr.SessionID = "native-session-123"
	sql("UPDATE dispatch_native_receipts SET receipt=?", j(nr))
	mustBlock("original_native_turn_ack_missing_or_mismatched", false)
	sql("INSERT INTO relay_b3_native_acks VALUES(?,?,?,?,?,?,?)", a.DestRun, a.scope(), dispatchadapter.TextDigest(nr.SessionID), hash("original-target-turn"), a.Message, a.InputSHA, hash("synthetic original ack record"))
	old := a
	a.SourceProof = hash("unrelated source")
	sql("UPDATE relay_b3_intents SET body=?", j(a))
	mustBlock("source_handoff_or_original_target_fence_mismatch", false)
	a = old
	sql("UPDATE relay_b3_intents SET body=?", j(a))
	for _, tc := range []struct{ mode, why string }{{"absent", "missing_or_multiple_native_acceptances_never_replay"}, {"second", "missing_or_multiple_native_acceptances_never_replay"}, {"target", "native_target_or_message_mismatch_never_replay"}, {"payload", "native_target_or_message_mismatch_never_replay"}, {"session", "native_target_or_message_mismatch_never_replay"}, {"turn", "native_target_or_message_mismatch_never_replay"}, {"incomplete", "original_ingress_unknown_never_replay"}, {"foreign", "original_ingress_unknown_never_replay"}} {
		variant = tc.mode
		mustBlock(tc.why, true)
	}
	variant = ""
	out, e := svc.CheckB3Receipt(ctx, v.ID, reader)
	if e != nil || !out.ExactlyOne || out.MaySend || out.TaskPassed || !b3SHA(out.Evidence) {
		t.Fatal(out, e)
	}
	stable := out.Evidence
	out, e = svc.CheckB3Receipt(ctx, v.ID, reader)
	if e != nil || out.Evidence != stable {
		t.Fatal("repeat does not stay read-only", out, e)
	}
	variant = "revoked-during-read"
	mustBlock("independent_target_admission_missing_or_changed", true)
	variant = ""
	mustBlock("independent_target_admission_missing_or_changed", false)
	for _, table := range []string{"relay_runs", "relay_send_fences", "dispatchq_leases"} {
		var n int
		if e = db.QueryRow("select count(*) from " + table).Scan(&n); e != nil || n != 0 {
			t.Fatal("side effect", table, n, e)
		}
	}
}
