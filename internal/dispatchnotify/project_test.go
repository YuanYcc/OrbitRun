// SPDX-License-Identifier: AGPL-3.0-only
package dispatchnotify

import (
	"context"
	dp "github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	ds "github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReplayAdvancesAtomicallyAndRetiresObsoleteDecisions(t *testing.T) {
	ctx := context.Background()
	c := openTest(t, filepath.Join(t.TempDir(), "n.sqlite"), time.Now)
	state, e := ds.NewStore(ctx, c.db)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.db.Exec("CREATE TABLE dispatch_meta(id TEXT PRIMARY KEY)"); e != nil {
		t.Fatal(e)
	}
	id := strings.Repeat("a", 32)
	if _, e = c.db.Exec("INSERT INTO dispatch_meta VALUES(?)", id); e != nil {
		t.Fatal(e)
	}
	if e = state.Create(ctx, id); e != nil {
		t.Fatal(e)
	}
	var rev int64
	step := func(ev ds.Event, v ds.Evidence) {
		t.Helper()
		s, e := state.Apply(ctx, id, rev, ev, v)
		if e != nil {
			t.Fatal(e)
		}
		rev = s.Revision
	}
	step(ds.Plan, ds.Evidence{})
	step(ds.RequireApproval, ds.Evidence{})
	step(ds.Assign, ds.Evidence{})
	step(ds.Reserve, ds.Evidence{RunID: "r"})
	ev := ds.Evidence{RunID: "r", Receipt: "local-opaque-fixture"}
	step(ds.ConfirmStarted, ev)
	step(ds.ObserveUncertainRun, ev)
	step(ds.ConfirmExit, ev)
	step(ds.FailVerification, ev)
	// A half-projected historical approval must not interrupt after a newer
	// terminal result already exists. Read-only inbox can show observed history.
	s, e := c.SyncDispatch(ctx, 2)
	if e != nil || !s.More || s.Processed != 2 {
		t.Fatal(s, e)
	}
	h, e := c.ClaimHighlights(ctx, 10)
	if e != nil || h.Reason != "sync-pending" {
		t.Fatal(h, e)
	}
	for s.More {
		s, e = c.SyncDispatch(ctx, 2)
		if e != nil {
			t.Fatal(e)
		}
	}
	s, e = c.SyncDispatch(ctx, 2)
	if e != nil || s.Processed != 0 {
		t.Fatal(s, e)
	}
	h, e = c.ClaimHighlights(ctx, 4)
	if e != nil || len(h.Items) != 1 || h.Items[0].Kind != VerifyFailed {
		t.Fatal(h, e)
	}
	if e = c.Observe(ctx, Event{id, QuotaGate, QuotaLow, rev - 2}); e != nil {
		t.Fatal(e)
	}
	page, e := c.List(ctx, 15, false)
	if e != nil || page.Unread != 1 || len(page.Items) != 4 {
		t.Fatal(page, e)
	}
	for _, i := range page.Items {
		if i.Kind != VerifyFailed && !i.Resolved {
			t.Fatal(i)
		}
	}
}
func TestPlanReasonsAreTypedAndDiscardWindowDetails(t *testing.T) {
	id := strings.Repeat("f", 32)
	for _, x := range []struct {
		code string
		kind Kind
	}{{"window_exhausted", QuotaLow}, {"sample_stale", QuotaUnknown}, {"charge_exceeds_budget", BudgetBlocked}, {"untrusted-message", ""}} {
		ev, ok := QuotaEvent(id, 1, []dp.Reason{{Code: x.code, Window: "not-persisted-account-name"}})
		if (x.kind != "") != ok || ev.Kind != x.kind {
			t.Fatal(x, ev, ok)
		}
	}
}
