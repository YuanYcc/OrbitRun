// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dshingress"
)

// Real pipe, real SQLite CAS; simulated local authorization/worktree holder.
// No DSH runtime, account, outbound network or artificially acknowledged receipt.
func TestOwnedDSHPipeWritesOneOriginalPrompt(t *testing.T) {
	ctx := context.Background()
	db := serviceDB(t, filepath.Join(t.TempDir(), "one.sqlite"))
	s, e := New(ctx, db, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = dispatchapp.New(ctx, db, nil); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	p := Example(now)
	p.Mode = "provider"
	p.Rules = Rules{Match: "all", Conditions: []Rule{{Kind: "source-stopped"}}}
	p.SourceTaskID = strings.Repeat("1", 32)
	p.Source = Target{"codex", "lab-src", "src-1"}
	p.Destination = Target{"deepseek-harness", "lab-dst", "exact-4b"}
	drafted := draft(t, s, p)
	if _, e = s.Approve(ctx, drafted.ID, "source", drafted.SourceApproval); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Approve(ctx, drafted.ID, "destination", drafted.DestinationApproval); e != nil {
		t.Fatal(e)
	}
	m, e := readMeta(ctx, db, drafted.ID)
	if e != nil {
		t.Fatal(e)
	}
	digest := dispatchadapter.TextDigest
	body := "Keep the middle edit.\nCorrect only elapsed.mjs."
	client := strings.Repeat("5", 32)
	v := b3Intent{Kind: "orbitrun:b3-intent:v1", Relay: drafted.ID, Pair: bPair(drafted.ID, m), SourceRun: strings.Repeat("2", 32), SourceProof: hash("synthetic-stop"), GitProof: hash("synthetic-mid"), DestTask: strings.Repeat("3", 32), DestRun: strings.Repeat("4", 32), Target: p.Destination, Message: digest(client), Workspace: p.Workspace, HostBinding: hash("synthetic enrolled target"), InputSHA: digest(body), LeaseTransfer: hash("synthetic lease"), BudgetProof: hash("synthetic hard budget"), NativeDirSHA: hash(t.TempDir()), PhysicalSHA: hash([]string{"orbitrun:b3-physical-enrollment:v1", "rootkey", "gitkey", "scopekey"}), PinnedMS: now.Add(-time.Minute).UnixMilli(), TransferMS: now.Add(-time.Second).UnixMilli()}
	evidence := b3AutoEvidence{
		Advice: b3Advice{Pair: v.Pair, SourceRun: v.SourceRun, Destination: v.Target, ObservedAt: now},
		Source: Facts{Source: p.Source, ObservedAt: now, State: "stopped"},
		Target: dispatchplan.Candidate{
			Target: v.Target.t(), Healthy: true, CanStart: true,
			Capabilities: []string{"isolated-checkpoint-v1"}, ApplicableLimitsKnown: true, ChargeKnown: true,
			Windows: []dispatchplan.WindowRule{{ID: "short", FloorBPS: 2000, ReserveBPS: 1000, EstimatedBPS: 3000, EstimateKnown: true}},
			Samples: []dispatchplan.WindowSample{{ID: "short", Target: v.Target.t(), RemainingBPS: 7000, ObservedAt: now, ResetsAt: now.Add(time.Hour)}},
		},
	}
	v.BudgetProof = b3BudgetProof(v, evidence.Target)
	v.Pin = hash([]string{"orbitrun:b-source-only/v1", v.Pair, v.SourceRun, v.SourceProof, v.GitProof})
	n := dshingress.Scope{Session: "synthetic-fresh-session", ClientID: client, Provider: "local-only", Model: v.Target.Model, InputSHA: v.InputSHA, AdmissionSHA: (B3DSHAdmission{v.Relay, v.DestTask, v.DestRun, v.Workspace, v.HostBinding, v.Pin, v.LeaseTransfer, v.InputSHA, v.Message, "local-only", v.Target}).Commitment()}
	put := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Exec(q, a...); err != nil {
			t.Fatal(err)
		}
	}
	j := func(v any) []byte { b, _ := json.Marshal(v); return b }
	put("INSERT INTO relay_b_source_pins VALUES(?,?)", v.Relay, v.Pin)
	put("INSERT INTO relay_b3_receive_grants VALUES(?,?,?,?,?,0)", v.Relay, v.scope(), hash("fixture receiver approval"), v.PinnedMS+1, now.Add(time.Hour).UnixMilli())
	put("INSERT INTO dispatch_meta VALUES(?,?,?,?)", v.DestTask, now.Unix(), j(dispatchapp.Choice{Platform: "deepseek-harness", Account: v.Target.Account, Model: v.Target.Model, Workspace: v.Workspace}), v.InputSHA)
	put("INSERT INTO dispatch_tasks VALUES(?,?,1)", v.DestTask, j(map[string]string{"RunID": v.DestRun, "Phase": "starting"}))
	for _, task := range []string{p.SourceTaskID, v.DestTask} {
		put("INSERT INTO dispatchq_entries(task,priority,rootkey,gitkey) VALUES(?,0,'rootkey','gitkey')", task)
		put("INSERT INTO dispatchq_scopes VALUES(?,'scopekey')", task)
	}
	r, w, e := ownedDSHTestPipe()
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	defer w.Close()
	if err := w.SetWriteDeadline(time.Time{}); err != nil {
		t.Fatalf("owned DSH test pipe must support bounded writes: %v", err)
	}
	holder := func(ev b3AutoEvidence) b3DSHHeldPipe {
		return func(_ context.Context, _ *sql.Tx, _ b3Intent, _ dshingress.Scope, emit func(*os.File, b3AutoEvidence) error) error {
			return emit(w, ev)
		}
	}
	held := holder(evidence)
	if e = s.writeNewDSHPrompt(ctx, v, n, body, nil); !errors.Is(e, ErrBlocked) {
		t.Fatal("missing native owner:", e)
	}
	mustNotHold := func(context.Context, *sql.Tx, b3Intent, dshingress.Scope, func(*os.File, b3AutoEvidence) error) error {
		t.Fatal("holder invoked without an executable opt-in")
		return ErrBlocked
	}
	if e = s.writeNewDSHPrompt(ctx, v, n, body, mustNotHold); !errors.Is(e, ErrApproval) {
		t.Fatal("receive grant was treated as automatic opt-in:", e)
	}
	put("INSERT INTO relay_b3_auto_optins VALUES(?,?,?,?,0)", v.Relay, b3AutoOptIn(v), v.PinnedMS, now.Add(time.Hour).UnixMilli())
	if e = s.writeNewDSHPrompt(ctx, v, n, body, held); !errors.Is(e, ErrBlocked) {
		t.Fatal("not the target-held workspace:", e)
	}
	put("INSERT INTO dispatchq_leases VALUES(?,?,1)", v.DestTask, v.DestRun)
	for _, tc := range []struct {
		name   string
		change func(*b3AutoEvidence)
		err    error
	}{
		{"wrong source run", func(x *b3AutoEvidence) { x.Advice.SourceRun = strings.Repeat("9", 32) }, ErrApproval},
		{"wrong destination", func(x *b3AutoEvidence) { x.Advice.Destination.Model = "other" }, ErrApproval},
		{"stale advice", func(x *b3AutoEvidence) { x.Advice.ObservedAt = now.Add(-3 * time.Minute) }, ErrApproval},
		{"source still running", func(x *b3AutoEvidence) { x.Source.State = "running" }, ErrBlocked},
		{"stale source", func(x *b3AutoEvidence) { x.Source.ObservedAt = now.Add(-3 * time.Minute) }, ErrBlocked},
		{"unhealthy target", func(x *b3AutoEvidence) { x.Target.CanStart = false }, ErrBlocked},
		{"unbound quota", func(x *b3AutoEvidence) { x.Target.Samples = nil }, ErrBlocked},
	} {
		ev := evidence
		tc.change(&ev)
		if got := s.writeNewDSHPrompt(ctx, v, n, body, holder(ev)); !errors.Is(got, tc.err) {
			t.Fatalf("%s: %v", tc.name, got)
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*dispatchplan.Candidate)
	}{
		{"stale quota", func(c *dispatchplan.Candidate) { c.Samples[0].ObservedAt = now.Add(-3 * time.Minute) }},
		{"quota below preserve floor", func(c *dispatchplan.Candidate) { c.Samples[0].RemainingBPS = 3500 }},
		{"unknown task estimate", func(c *dispatchplan.Candidate) { c.Windows[0].EstimateKnown = false }},
		{"paid estimate", func(c *dispatchplan.Candidate) { c.EstimatedChargeMicros = 100 }},
	} {
		ev := evidence
		ev.Target.Samples = append([]dispatchplan.WindowSample(nil), ev.Target.Samples...)
		ev.Target.Windows = append([]dispatchplan.WindowRule(nil), ev.Target.Windows...)
		tc.change(&ev.Target)
		bound := v
		bound.BudgetProof = b3BudgetProof(bound, ev.Target)
		if err := checkB3AutoEvidence(bound, m, ev, now); !errors.Is(err, ErrBlocked) {
			t.Fatalf("even correctly bound %s must not run: %v", tc.name, err)
		}
	}
	put("UPDATE relay_b3_auto_optins SET revoked=1 WHERE relay=?", v.Relay)
	if e = s.writeNewDSHPrompt(ctx, v, n, body, held); !errors.Is(e, ErrApproval) {
		t.Fatal("revoked opt-in allowed a write:", e)
	}
	put("UPDATE relay_b3_auto_optins SET revoked=0 WHERE relay=?", v.Relay)
	if e = s.writeNewDSHPrompt(ctx, v, n, body, held); e != nil {
		t.Fatal(e)
	}
	// Simulate loss of every provider reply followed by a restarted service. The durable
	// existing intent alone makes the old operation ineligible to write even one more byte.
	again, e := New(ctx, db, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = again.writeNewDSHPrompt(ctx, v, n, body, held); !errors.Is(e, ErrBlocked) {
		t.Fatal("restart allowed replay", e)
	}
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
	rd := bufio.NewReader(r)
	line, e := rd.ReadBytes('\n')
	if e != nil {
		t.Fatal(e)
	}
	var rpc struct {
		JSONRPC, ID, Method string
		Params              struct {
			SessionID     string
			ContentBlocks []struct{ Type, Text string }
		}
	}
	if e = json.Unmarshal(line, &rpc); e != nil || rpc.JSONRPC != "2.0" || rpc.ID != client || rpc.Method != "session/prompt" || rpc.Params.SessionID != n.Session || len(rpc.Params.ContentBlocks) != 1 || rpc.Params.ContentBlocks[0].Type != "text" || rpc.Params.ContentBlocks[0].Text != body {
		t.Fatal("unexpected SDK ingress frame", e)
	}
	if _, e = rd.ReadByte(); e != io.EOF {
		t.Fatal("extra transport bytes", e)
	}
	var rows int
	if e = db.QueryRow("SELECT count(*) FROM relay_b3_native_acks").Scan(&rows); e != nil || rows != 0 {
		t.Fatal("write fabricated receipt")
	}
}
