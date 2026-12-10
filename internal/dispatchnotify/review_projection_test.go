// SPDX-License-Identifier: AGPL-3.0-only
package dispatchnotify

import (
	"context"
	"encoding/json"
	cr "github.com/onllm-dev/onwatch/v2/internal/crossreview"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReviewProjectionCaseIsolationCursorPrivacyAndRecovery(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "n.sqlite")
	c := openTest(t, path, time.Now)
	_, e := cr.New(ctx, c.db, nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	task := strings.Repeat("c", 32)
	if _, e = c.db.Exec("CREATE TABLE dispatch_meta(id TEXT PRIMARY KEY); INSERT INTO dispatch_meta VALUES(?)", task); e != nil {
		t.Fatal(e)
	}
	ids := []string{strings.Repeat("1", 32), strings.Repeat("2", 32), strings.Repeat("3", 32), strings.Repeat("4", 32)}
	marker := "private-reviewer-account-prompt-file-and-human-finding"
	write := func(n int, rev int64, states ...string) {
		t.Helper()
		s := cr.Source{Task: task, Run: "run-" + ids[n], Workspace: marker, Author: cr.Target{Model: marker}}
		v := cr.Case{ID: ids[n], Source: s, Revision: rev, Files: []string{marker}, MaxRounds: 2, Rounds: []cr.Round{{Number: 1}}}
		for _, st := range states {
			x := cr.Slot{Reviewer: cr.Target{Account: marker}}
			switch st {
			case "waiting":
				x.State = st
			case "claimed", "uncertain", "not-sent":
				x.State = st
				x.Run = strings.Repeat("7", 32)
			default:
				x.State = "reported"
				x.Run = strings.Repeat("7", 32)
				x.SessionKey = strings.Repeat("8", 64)
				x.Proof = strings.Repeat("9", 64)
				x.Result = &cr.Report{Verdict: st}
				if st == cr.Changes {
					x.Result.Findings = []cr.Finding{{Severity: "major", Message: marker}}
				}
				if st == cr.Unable {
					x.Result.Reason = marker
				}
			}
			v.Rounds[0].Slots = append(v.Rounds[0].Slots, x)
		}
		b, _ := json.Marshal(v)
		if _, e = c.db.Exec("INSERT INTO crossreview_cases VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET version=excluded.version,data=excluded.data", ids[n], task, s.Run, rev, b); e != nil {
			t.Fatal(e)
		}
	}
	write(0, 2, "waiting")
	if _, e = c.db.Exec("UPDATE crossreview_cases SET data='broken private string' WHERE id=?", ids[0]); e != nil {
		t.Fatal(e)
	}
	write(1, 2, "uncertain")
	write(2, 2, "uncertain")
	write(3, 2, "claimed")
	next := func(expectedMore bool, skip int) {
		t.Helper()
		u, e := c.SyncReviews(ctx, 1)
		if e != nil || u.Processed != 1 || u.More != expectedMore || u.Skipped != skip {
			t.Fatal(u, e)
		}
	}
	next(true, 1)
	p, e := c.ClaimHighlights(ctx, 10)
	if e != nil || p.Reason != "sync-pending" {
		t.Fatal(p, e)
	}
	next(true, 0)
	next(true, 0)
	next(false, 0)
	page := func(unread bool) []Item {
		p, e := c.List(ctx, 20, unread)
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := json.Marshal(p)
		if strings.Contains(string(raw), marker) {
			t.Fatal("private prose/identity leaked")
		}
		return p.Items
	}
	active := page(true)
	if len(active) != 2 || active[0].ID == active[1].ID || active[0].ReviewCase == active[1].ReviewCase {
		t.Fatal(active)
	}
	by := func(rs []Item, id string, k Kind) *Item {
		for _, i := range rs {
			if i.ReviewCase == id && i.Kind == k {
				return &i
			}
		}
		return nil
	}
	a := by(active, ids[1], ReceiptUnknown)
	if a == nil {
		t.Fatal(active)
	}
	if e = c.Ack(ctx, a.ID, a.Version); e != nil {
		t.Fatal(e)
	}
	// A newer case snapshot with an unchanged alert keeps its acknowledgement;
	// the other case on this very same original task remains active.
	write(1, 3, "uncertain", "claimed")
	write(3, 3, "waiting")
	if _, e = c.SyncReviews(ctx, 8); e != nil {
		t.Fatal(e)
	}
	c = openTest(t, path, time.Now)
	if u, e := c.SyncReviews(ctx, 8); e != nil || u.Processed != 0 {
		t.Fatal(u, e)
	}
	if a := page(true); len(a) != 1 || a[0].ReviewCase != ids[2] {
		t.Fatal(a)
	}
	write(1, 4, cr.Approve)
	write(2, 3, cr.Unable)
	write(3, 4, cr.Changes)
	write(0, 3, "waiting")
	if v, e := c.SyncReviews(ctx, 8); e != nil || v.Skipped != 0 || v.Processed != 4 {
		t.Fatal(v, e)
	}
	active = page(true)
	if len(active) != 2 || by(active, ids[1], ReviewDecision) == nil || by(active, ids[2], ReviewEscalated) == nil {
		t.Fatal(active)
	}
	if a = by(page(false), ids[2], ReceiptUnknown); a == nil || !a.Resolved {
		t.Fatal(a)
	}
	// A malformed row cannot manufacture a release pass, preserve a stale
	// actionable item, or stop a distinct valid case from advancing.
	if _, e = c.db.Exec("UPDATE crossreview_cases SET version=4,data='{}' WHERE id=?", ids[2]); e != nil {
		t.Fatal(e)
	}
	write(3, 5, cr.Approve, cr.Changes)
	if v, e := c.SyncReviews(ctx, 8); e != nil || v.Skipped != 1 || v.Processed != 2 {
		t.Fatal(v, e)
	}
	active = page(true)
	if len(active) != 2 || by(active, ids[2], ReviewEscalated) != nil || by(active, ids[3], ReviewEscalated) == nil {
		t.Fatal(active)
	}
	if p, e := c.ClaimHighlights(ctx, 10); e != nil || len(p.Items) != 2 {
		t.Fatal(p, e)
	}
	if p, e := c.ClaimHighlights(ctx, 10); e != nil || len(p.Items) != 0 {
		t.Fatal(p, e)
	}
	// Withdrawn then valid again: old acknowledgements must never apply to a
	// physically recreated item with the same semantic ID.
	old := by(page(false), ids[3], ReviewEscalated)
	if _, e = c.db.Exec("UPDATE crossreview_cases SET version=6,data='{}' WHERE id=?", ids[3]); e != nil {
		t.Fatal(e)
	}
	if v, e := c.SyncReviews(ctx, 8); e != nil || v.Skipped != 1 {
		t.Fatal(v, e)
	}
	write(3, 7, cr.Approve, cr.Changes)
	if _, e = c.SyncReviews(ctx, 8); e != nil {
		t.Fatal(e)
	}
	if old == nil || c.Ack(ctx, old.ID, old.Version) != ErrChanged {
		t.Fatal("stale acknowledgement swallowed the repaired case")
	}
	// Derived-store write failure cannot rewrite the original durable result;
	// projection and case watermark both roll back and a later read recovers.
	write(0, 4, cr.Approve)
	if _, e = c.db.Exec("CREATE TRIGGER test_stop_notice BEFORE INSERT ON dn_entries BEGIN SELECT RAISE(FAIL,'local-only'); END"); e != nil {
		t.Fatal(e)
	}
	if _, e := c.SyncReviews(ctx, 8); e == nil {
		t.Fatal("projection failure expected")
	}
	if _, e = c.db.Exec("DROP TRIGGER test_stop_notice"); e != nil {
		t.Fatal(e)
	}
	if v, e := c.SyncReviews(ctx, 8); e != nil || v.Processed != 1 || by(page(true), ids[0], ReviewDecision) == nil {
		t.Fatal(v, e)
	}
}
