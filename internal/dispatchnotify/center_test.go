// SPDX-License-Identifier: AGPL-3.0-only
package dispatchnotify

import (
	"context"
	"database/sql"
	_ "modernc.org/sqlite"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openTest(t *testing.T, path string, clock func() time.Time) *Center {
	t.Helper()
	db, e := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	c, e := Open(context.Background(), db)
	if e != nil {
		t.Fatal(e)
	}
	c.now = clock
	return c
}
func TestSameOccurrenceDoesNotReopenAcknowledgementAfterRestart(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "notices.sqlite")
	now := time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	c := openTest(t, p, clock)
	id := strings.Repeat("a", 32)
	e := Event{Task: id, Source: QuotaGate, Kind: QuotaLow, Seq: 0}
	if err := c.Observe(ctx, e); err != nil {
		t.Fatal(err)
	}
	if err := c.Observe(ctx, e); err != nil {
		t.Fatal(err)
	}
	v, err := c.List(ctx, 50, false)
	if err != nil || len(v.Items) != 1 || v.Items[0].Occurrences != 1 || v.Unread != 1 {
		t.Fatal(v, err)
	}
	item := v.Items[0]
	if err = c.Ack(ctx, item.ID, item.Version); err != nil {
		t.Fatal(err)
	}
	c.db.Close()
	c = openTest(t, p, clock)
	if err = c.Observe(ctx, e); err != nil {
		t.Fatal(err)
	}
	v, err = c.List(ctx, 50, false)
	if err != nil || v.Unread != 0 || !v.Items[0].Acknowledged {
		t.Fatal(v, err)
	}
}
func TestQuietHoursDSTAndRollingRateLimitPersist(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "n.sqlite")
	now := time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC)
	c := openTest(t, path, func() time.Time { return now })
	p, e := c.Preferences(ctx)
	if e != nil {
		t.Fatal(e)
	}
	p.TimeZone = "America/New_York"
	p.Quiet = true
	p.StartMinute = 22 * 60
	p.EndMinute = 2 * 60
	p.MaxPerHour = 1
	p.Minimum = Info
	if _, e = c.SetPreferences(ctx, p); e != nil {
		t.Fatal(e)
	}
	for i, k := range []Kind{Approval, TaskFailed, Verified} {
		if e = c.Observe(ctx, Event{Task: strings.Repeat(string("abc"[i]), 32), Source: NativeTask, Kind: k, Seq: 1}); e != nil {
			t.Fatal(e)
		}
	}
	claim := func(reason string, n int) Highlights {
		t.Helper()
		v, e := c.ClaimHighlights(ctx, 5)
		if e != nil || v.Reason != reason || len(v.Items) != n {
			t.Fatalf("%v got %+v %v", now, v, e)
		}
		return v
	}
	claim("quiet-hours", 0)
	now = now.Add(time.Hour)
	claim("quiet-hours", 0) // both instances of repeated 01:30 are quiet
	v, e := c.List(ctx, 20, true)
	if e != nil || v.Unread != 3 {
		t.Fatal(v, e)
	}
	now = time.Date(2026, 11, 1, 7, 0, 0, 0, time.UTC)
	h := claim("in-app", 1)
	if h.Items[0].Kind != TaskFailed {
		t.Fatal(h)
	}
	c.db.Close()
	c = openTest(t, path, func() time.Time { return now })
	now = now.Add(59 * time.Minute)
	claim("hourly-limit", 0)
	now = now.Add(time.Minute)
	h = claim("in-app", 1)
	if h.Items[0].Kind != Approval {
		t.Fatal(h)
	}
	now = now.Add(-2 * time.Hour)
	claim("clock-backward", 0)
	// 01:59 -> 03:00 during spring forward. Local 02:xx does not exist.
	p.TimeZone = "America/New_York"
	p.StartMinute = 60
	p.EndMinute = 180
	if !p.quiet(time.Date(2026, 3, 8, 6, 59, 0, 0, time.UTC)) || p.quiet(time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC)) {
		t.Fatal("spring transition")
	}
}
func TestCollapseAndInAppClaimOnceAcrossIndependentHandles(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "n.sqlite")
	clk := func() time.Time { return time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC) }
	a, b := openTest(t, p, clk), openTest(t, p, clk)
	id := strings.Repeat("d", 32)
	ch := make(chan error, 12)
	for i := range 12 {
		go func() {
			c := a
			if i%2 == 1 {
				c = b
			}
			ch <- c.Observe(ctx, Event{id, HandoffSource, HandoffReview, 1})
		}()
	}
	for range 12 {
		if e := <-ch; e != nil {
			t.Fatal(e)
		}
	}
	results := make(chan Highlights, 8)
	for i := range 8 {
		go func() {
			c := a
			if i%2 == 1 {
				c = b
			}
			v, e := c.ClaimHighlights(ctx, 1)
			ch <- e
			results <- v
		}()
	}
	sum := 0
	for range 8 {
		if e := <-ch; e != nil {
			t.Fatal(e)
		}
		sum += len((<-results).Items)
	}
	if sum != 1 {
		t.Fatal("duplicate highlight", sum)
	}
	before, e := a.List(ctx, 5, false)
	if e != nil || before.Items[0].Occurrences != 1 {
		t.Fatal(before, e)
	}
	if e = a.Observe(ctx, Event{id, HandoffSource, HandoffReview, 2}); e != nil {
		t.Fatal(e)
	}
	after, e := b.List(ctx, 5, false)
	if e != nil || after.Items[0].Occurrences != 2 || after.Items[0].Version <= before.Items[0].Version {
		t.Fatal(after, e)
	}
	if e = a.Ack(ctx, before.Items[0].ID, before.Items[0].Version); e != ErrChanged {
		t.Fatal("stale ack consumed new occurrence", e)
	}
	h, e := b.ClaimHighlights(ctx, 5)
	if e != nil || len(h.Items) != 0 {
		t.Fatal("unacknowledged ongoing issue repeated", h, e)
	}
	if e = a.Ack(ctx, after.Items[0].ID, after.Items[0].Version); e != nil {
		t.Fatal(e)
	}
	if e = a.Observe(ctx, Event{id, HandoffSource, HandoffReview, 3}); e != nil {
		t.Fatal(e)
	}
	h, e = b.ClaimHighlights(ctx, 5)
	if e != nil || len(h.Items) != 1 || h.Items[0].Occurrences != 1 {
		t.Fatal(h, e)
	}
}
func TestPreferencesPrivacyRollbackAndHighlightsOffPreservesHistory(t *testing.T) {
	ctx := context.Background()
	c := openTest(t, filepath.Join(t.TempDir(), "n.sqlite"), time.Now)
	id := strings.Repeat("e", 32)
	for _, v := range []Event{{"me@example.invalid", QuotaGate, QuotaLow, 1}, {id, "third-party-url", TaskFailed, 1}, {id, QuotaGate, Kind("raw prompt text"), 1}, {id, ReviewSource, QuotaLow, 1}, {id, HandoffSource, ReceiptUnknown, -1}} {
		if e := c.Observe(ctx, v); e != ErrInput {
			t.Fatal("accepted untrusted event", e)
		}
	}
	tx, e := c.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = c.ObserveIn(ctx, tx, Event{id, ReviewSource, ReviewEscalated, 7}); e != nil {
		t.Fatal(e)
	}
	if e = tx.Rollback(); e != nil {
		t.Fatal(e)
	}
	v, e := c.List(ctx, 5, false)
	if e != nil || len(v.Items) != 0 {
		t.Fatal(v, e)
	}
	p, e := c.Preferences(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for _, tz := range []string{"Local", "../timezone", "/etc/passwd", "Invalid/Zone"} {
		bad := p
		bad.TimeZone = tz
		if _, e = c.SetPreferences(ctx, bad); e != ErrInput {
			t.Fatal("accepted timezone", tz, e)
		}
	}
	bad := p
	bad.Quiet = true
	bad.StartMinute = bad.EndMinute
	if _, e = c.SetPreferences(ctx, bad); e != ErrInput {
		t.Fatal(e)
	}
	p.Highlights = false
	if _, e = c.SetPreferences(ctx, p); e != nil {
		t.Fatal(e)
	}
	if _, e = c.SetPreferences(ctx, p); e != ErrChanged {
		t.Fatal("stale prefs", e)
	}
	if e = c.Observe(ctx, Event{id, ReviewSource, ReviewEscalated, 8}); e != nil {
		t.Fatal(e)
	}
	h, e := c.ClaimHighlights(ctx, 1)
	if e != nil || h.Reason != "disabled" {
		t.Fatal(h, e)
	}
	v, e = c.List(ctx, 5, true)
	if e != nil || v.Unread != 1 || v.Items[0].Severity != Critical || v.Items[0].Action != "inspect-review" {
		t.Fatal(v, e)
	}
}
func TestIndependentDomainsResolveOnlyOwnIncidentAndRejectUnknownProductTask(t *testing.T) {
	ctx := context.Background()
	c := openTest(t, filepath.Join(t.TempDir(), "n.sqlite"), time.Now)
	id := strings.Repeat("4", 32)
	if _, e := c.db.Exec("CREATE TABLE dispatch_meta(id TEXT PRIMARY KEY)"); e != nil {
		t.Fatal(e)
	}
	if e := c.Observe(ctx, Event{id, ReviewSource, ReceiptUnknown, 1}); e != ErrInput {
		t.Fatal("unknown source task accepted", e)
	}
	if _, e := c.db.Exec("INSERT INTO dispatch_meta VALUES(?)", id); e != nil {
		t.Fatal(e)
	}
	for _, src := range []Source{ReviewSource, HandoffSource} {
		if e := c.Observe(ctx, Event{id, src, ReceiptUnknown, 1}); e != nil {
			t.Fatal(e)
		}
	}
	if e := c.Resolve(ctx, Event{id, ReviewSource, ReceiptUnknown, 2}); e != nil {
		t.Fatal(e)
	}
	if e := c.Observe(ctx, Event{id, ReviewSource, ReceiptUnknown, 1}); e != nil {
		t.Fatal(e)
	}
	v, e := c.List(ctx, 10, true)
	if e != nil || v.Unread != 1 || v.Items[0].Source != HandoffSource {
		t.Fatal(v, e)
	}
}
