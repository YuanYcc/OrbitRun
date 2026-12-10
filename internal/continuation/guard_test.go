// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

func TestRelayMandatesEveryKnownWindowAndZeroIsNotMissing(t *testing.T) {
	s, b, _ := fixtureService(t)
	p := Example(time.Now())
	b.binding = func(_ Target, v *binding) {
		v.Candidate.Windows = v.Candidate.Windows[:1]
		v.Candidate.Samples = v.Candidate.Samples[:1]
	}
	v := approveAll(t, s, draft(t, s, p))
	v, e := s.Run(testCtx, v.ID)
	if !errors.Is(e, ErrBlocked) || v.RunID != "" || b.source.Load() != 0 {
		t.Fatal(v.Phase, e)
	}
	var r Rule
	if json.Unmarshal([]byte(`{"kind":"quota-crossing","window":"short"}`), &r) == nil {
		t.Fatal("missing threshold guessed as exhaustion")
	}
	if json.Unmarshal([]byte(`{"kind":"quota-crossing","window":"short","belowBps":0}`), &r) != nil {
		t.Fatal("explicit zero is allowed")
	}
	p.Rules = Rules{Match: "any", Conditions: []Rule{r}}
	if e = p.validate(); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	f := Facts{State: "running", Source: p.Source, ObservedAt: now, Quota: []Crossing{{Window: "short", PreviousBPS: 200, CurrentBPS: 0, PreviousAt: now.Add(-time.Second), CurrentAt: now, PreviousReset: now.Add(time.Hour), CurrentReset: now.Add(time.Hour)}}}
	if !judge(p, f, now).Matched {
		t.Fatal("exhaustion crossing lost")
	}
	var c Crossing
	if json.Unmarshal([]byte(`{"window":"short","previousBps":200}`), &c) == nil {
		t.Fatal("missing reading guessed as zero")
	}
}
func TestRelayReceiptCannotRenderOtherTasksValidCheckpoint(t *testing.T) {
	s, _, _ := fixtureService(t)
	p := Example(time.Now())
	v := approveAll(t, s, draft(t, s, p))
	v, e := s.Run(testCtx, v.ID)
	if e != nil {
		t.Fatal(e)
	}
	p.Goal = "Different owner-approved goal."
	other, _, e := makeEnvelope(p, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE relay_plans SET checkpoint=? WHERE id=?", other, v.ID); e != nil {
		t.Fatal(e)
	}
	for _, format := range []string{"json", "markdown", "text"} {
		if _, e = s.Render(testCtx, v.ID, format); !errors.Is(e, ErrUncertain) {
			t.Fatal(format, e)
		}
	}
	v, e = s.Cancel(testCtx, v.ID)
	if e != nil || v.CancelRequested || v.Phase != "completed" {
		t.Fatal("terminal cancellation corrupted audit", v.Phase, e)
	}
	var n int
	if e = s.db.QueryRow("SELECT COUNT(*) FROM relay_decisions WHERE task=?", v.ID).Scan(&n); e != nil || n != 3 {
		t.Fatal("missing separate audited decisions", n, e)
	}
}
func TestRelayUnclaimedFenceMakesOfflineCancellationDefinitive(t *testing.T) {
	s, b, _ := fixtureService(t)
	p := Example(time.Now())
	v := approveAll(t, s, draft(t, s, p))
	st, e := s.states.Apply(testCtx, v.ID, 0, dispatchstate.Plan, dispatchstate.Evidence{})
	if e != nil {
		t.Fatal(e)
	}
	st, e = s.states.Apply(testCtx, v.ID, st.Revision, dispatchstate.Assign, dispatchstate.Evidence{})
	if e != nil {
		t.Fatal(e)
	}
	bound, _, e := s.binding(testCtx, p, "source")
	if e != nil {
		t.Fatal(e)
	}
	src, _ := sourceInput(p)
	run, _ := nonce()
	k := key{Task: v.ID, Run: run, Role: "source", Target: p.Source, Workspace: p.Workspace, Binding: bound.ID, InputDigest: sum(src)}
	launch := reservation{s, bound, k}
	_, e = launch.Apply(testCtx, v.ID, st.Revision, dispatchstate.Reserve, dispatchstate.Evidence{RunID: run})
	if e != nil {
		t.Fatal(e)
	}
	// Simulate a restart between durable budget reservation and the send claim.
	s.broker = nil
	got, e := s.Cancel(testCtx, v.ID)
	if e != nil || got.Phase != "cancelled" || b.source.Load() != 0 || got.SourceReceipt == nil || got.SourceReceipt.Accepted {
		t.Fatal(got.Phase, e)
	}
	var f int
	if e = s.db.QueryRow("SELECT claimed FROM relay_send_fences WHERE run=?", run).Scan(&f); e != nil || f != -1 {
		t.Fatal("local non-dispatch not proven", e)
	}
}

func TestRelayLateEventAndExpiredWaitingSource(t *testing.T) {
	now := time.Now().UTC()
	r := receipt{Key: key{Role: "source"}, Seq: 1, Facts: Facts{State: "running", ObservedAt: now, Milestones: []string{"backend-ready"}}, Completed: []string{fixtureStep}}
	if fixtureAt(r, now.Add(time.Second)).Seq != 1 || fixtureAt(r, now.Add(2*time.Second)).Seq != 2 || fixtureAt(r, now.Add(time.Minute)).Facts.ObservedAt != now.Add(2*time.Second) || len(r.Facts.Milestones) != 1 {
		t.Fatal("unstable delayed fixture evidence")
	}
	r.StopID = "verified-stop"
	r.Facts.State = "stopped"
	if fixtureAt(r, now.Add(time.Minute)).Seq != 1 {
		t.Fatal("stopped source emitted later work")
	}
	s, b, _ := fixtureService(t)
	p := Example(now)
	p.Rules = Rules{Match: "all", Conditions: []Rule{{Kind: "milestone", Name: "not-available"}}}
	v := approveAll(t, s, draft(t, s, p))
	v, e := s.Run(testCtx, v.ID)
	if e != nil || v.Phase != "running" {
		t.Fatal(v.Phase, e)
	}
	s.now = func() time.Time { return p.ExpiresAt.Add(time.Second) }
	v, e = s.Run(testCtx, v.ID)
	if e != nil || v.Phase != "cancelled" || !v.SourceReceipt.Stopped || b.dest.Load() != 0 || v.APIAllowed {
		t.Fatal("expired source not revoked and stopped", v, e)
	}
}
