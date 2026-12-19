// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dshingress"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The temporary private DB models a FUTURE authorized owner. No genuine provider,
// source-stop, physical writer fence or DSH/account/budget binding is claimed.
func TestB3DSHOriginalAdapter(t *testing.T) {
	ctx := context.Background()
	db := serviceDB(t, filepath.Join(t.TempDir(), "provider-contract.db"))
	s, e := New(ctx, db, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = dispatchapp.New(ctx, db, nil); e != nil {
		t.Fatal(e)
	}
	write := func(stmt string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, stmt, args...); err != nil {
			t.Fatal(stmt, err)
		}
	}
	j := func(x any) []byte { b, _ := json.Marshal(x); return b }
	now := time.Now()
	p := Example(now)
	p.Mode = "provider"
	p.SourceTaskID = strings.Repeat("c", 32)
	p.Source = Target{"codex", "synthetic-A", "src-1"}
	p.Destination = Target{"deepseek-harness", "synthetic-B", "fixture-4b"}
	v := draft(t, s, p)
	if _, e = s.Approve(ctx, v.ID, "source", v.SourceApproval); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Approve(ctx, v.ID, "destination", v.DestinationApproval); e != nil {
		t.Fatal(e)
	}
	// Having model/route labels never authorizes actual API/agent use.
	if _, e = s.AllowAutoAPI(ctx, v.ID, v.APIPermission); e == nil {
		t.Fatal("real auto unlocked")
	}
	cfg, err := readMeta(ctx, db, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	text := dispatchadapter.TextDigest
	session := "synthetic-owned-session"
	client := "298c6844f1044d65881e0cbf3f0643d5"
	provider := "private-local"
	i := b3Intent{Kind: "orbitrun:b3-intent:v1", Relay: v.ID, Pair: bPair(v.ID, cfg), SourceRun: strings.Repeat("a", 32), SourceProof: hash("fixture-stop"), GitProof: hash("fixture-tree"), DestTask: strings.Repeat("d", 32), DestRun: strings.Repeat("e", 32), Message: text(client), Workspace: p.Workspace, HostBinding: hash("synthetic-binary-account-provider-budget-isolation"), InputSHA: text("Synthetic: preserve middle edit."), LeaseTransfer: hash("fixture-lease"), BudgetProof: hash("fixture-quota"), NativeDirSHA: text("/synthetic/test-checkout"), PhysicalSHA: hash([]string{"orbitrun:b3-physical-enrollment:v1", "root", "git", "work"}), Target: p.Destination, PinnedMS: now.Add(-time.Minute).UnixMilli(), TransferMS: now.Add(-15 * time.Second).UnixMilli(), FencedMS: now.Add(-5 * time.Second).UnixMilli()}
	i.Pin = hash([]string{"orbitrun:b-source-only/v1", i.Pair, i.SourceRun, i.SourceProof, i.GitProof})
	a := B3DSHAdmission{i.Relay, i.DestTask, i.DestRun, i.Workspace, i.HostBinding, i.Pin, i.LeaseTransfer, i.InputSHA, i.Message, provider, i.Target}
	frames, err := os.ReadFile("../dshingress/testdata/strict-one.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	native := func(ad string) dshingress.Evidence {
		t.Helper()
		ev, err := dshingress.Read(ctx, dshingress.Scope{Session: session, ClientID: client, Provider: provider, Model: i.Target.Model, InputSHA: i.InputSHA, AdmissionSHA: ad}, func(ctx context.Context, consume func(dshingress.Frame) error) error {
			for _, line := range bytes.Split(bytes.TrimSpace(frames), []byte{'\n'}) {
				var row struct {
					Outbound bool
					Frame    json.RawMessage
				}
				if err := json.Unmarshal(line, &row); err != nil {
					return err
				}
				if err := consume(dshingress.Frame{Outbound: row.Outbound, Bytes: row.Frame}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}
	ev := native(a.Commitment())
	facts, _ := ev.Facts()
	if e = s.SealB3DSHOriginal(ctx, i.Relay, ev); e == nil {
		t.Fatal("forged missing original gates")
	}
	var n int
	if err = db.QueryRow(`select count(*) from sqlite_master where name='relay_b3_dsh_original'`).Scan(&n); err != nil || n != 0 {
		t.Fatal("missing-ledger check mutated database", n, err)
	}
	write("INSERT INTO relay_b_source_pins VALUES(?,?)", v.ID, i.Pin)
	write("INSERT INTO relay_b3_intents VALUES(?,?,?,?,?)", v.ID, i.DestTask, i.DestRun, i.Message, j(i))
	write("INSERT INTO relay_b3_receive_grants VALUES(?,?,?,?,?,0)", v.ID, i.scope(), hash("target-fixture-grant"), i.PinnedMS+1000, now.Add(time.Hour).UnixMilli())
	ch := dispatchapp.Choice{Platform: dispatchadapter.Platform(i.Target.Platform), Account: i.Target.Account, Model: i.Target.Model, Workspace: i.Workspace}
	write("INSERT INTO dispatch_meta VALUES(?,?,?,?)", i.DestTask, now.Unix(), j(ch), i.InputSHA)
	write("INSERT INTO dispatch_tasks VALUES(?,?,1)", i.DestTask, j(map[string]string{"RunID": i.DestRun}))
	nt := dispatchadapter.Target{Platform: ch.Platform, Account: ch.Account, Model: ch.Model, Workspace: "/synthetic/test-checkout"}
	nr := dispatchadapter.Receipt{RunID: i.DestRun, Platform: ch.Platform, SessionID: session, Status: dispatchadapter.NativeTurnFinished, NativeSessionObserved: true, ObservedModel: ch.Model, EvidenceID: hash("fixture-result")}
	write("INSERT INTO dispatch_native_receipts VALUES(?,?,?,?,?)", i.DestRun, i.DestTask, j(nt), j(nr), hash("fixture-start"))
	for _, id := range []string{p.SourceTaskID, i.DestTask} {
		write("INSERT INTO dispatchq_entries (task,priority,rootkey,gitkey) VALUES(?,0,?,?)", id, "root", "git")
		write("INSERT INTO dispatchq_scopes VALUES(?,?)", id, "work")
	}
	write("INSERT INTO relay_b3_native_acks VALUES(?,?,?,?,?,?,?)", i.DestRun, i.scope(), facts.SessionSHA, facts.TurnSHA, i.Message, i.InputSHA, hash("unrelated-ack"))
	if e = s.SealB3DSHOriginal(ctx, i.Relay, ev); e == nil {
		t.Fatal("substituted ack passed")
	}
	write("UPDATE relay_b3_native_acks SET ack_evidence=?", facts.ACKDigest())
	if e = s.SealB3DSHOriginal(ctx, i.Relay, dshingress.Evidence{}); e == nil {
		t.Fatal("zero evidence")
	}
	if e = s.SealB3DSHOriginal(ctx, i.Relay, native(hash("different owner"))); e == nil {
		t.Fatal("foreign origin accepted")
	}
	for k := 0; k < 2; k++ {
		if e = s.SealB3DSHOriginal(ctx, i.Relay, ev); e != nil {
			t.Fatal(e)
		}
	}
	r := s.B3DSHLocalReader()
	// Match the shipping desktop path: an authenticated receipt read needs no
	// injected provider. An installed resolver must not replace the DSH ledger.
	out, e := s.CheckB3Receipt(ctx, i.Relay, nil)
	if _, err := s.CheckB3Receipt(ctx, i.Relay, b3TestRead(func(context.Context, B3ReceiptQuery) (B3Snapshot, error) {
		t.Fatal("DSH receipt read contacted resolver")
		return B3Snapshot{}, ErrBlocked
	})); err != nil {
		t.Fatal(err)
	}
	if e != nil || !out.ExactlyOne || out.MaySend || out.TaskPassed {
		t.Fatal(out, e)
	}
	q, _, err := s.b3Local(ctx, i.Relay)
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*B3ReceiptQuery){func(q *B3ReceiptQuery) { q.Target.Account = "other" }, func(q *B3ReceiptQuery) { q.HostBinding = hash("other") }, func(q *B3ReceiptQuery) { q.TargetRun = strings.Repeat("f", 32) }, func(q *B3ReceiptQuery) { q.Operation = hash("other") }, func(q *B3ReceiptQuery) { q.TurnSHA = hash("other") }} {
		bad := q
		edit(&bad)
		if _, e := r.ReadOriginalB3Ingress(ctx, bad); e == nil {
			t.Fatal("foreign receipt")
		}
	}
	write("UPDATE relay_b3_dsh_original SET ingress_sha=?", hash("modified"))
	if _, e = s.CheckB3Receipt(ctx, i.Relay, r); e == nil {
		t.Fatal("mutated summary accepted")
	}
	write("UPDATE relay_b3_dsh_original SET ingress_sha=?", facts.CompleteIngressSHA)
	write("UPDATE relay_b3_receive_grants SET revoked=1")
	if _, e = s.CheckB3Receipt(ctx, i.Relay, r); e == nil {
		t.Fatal("revoked consent accepted")
	}
	if e = s.SealB3DSHOriginal(ctx, i.Relay, ev); e == nil {
		t.Fatal("revoked write")
	}
	for _, table := range []string{"relay_runs", "relay_send_fences", "dispatchq_leases"} {
		var n int
		if e = db.QueryRow("select count(*) from " + table).Scan(&n); e != nil || n != 0 {
			t.Fatal("no provider/run side effects", table, n, e)
		}
	}
}
