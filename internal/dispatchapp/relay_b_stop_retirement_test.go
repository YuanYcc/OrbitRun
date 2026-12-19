// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp_test

import (
	"context"
	"errors"
	c "github.com/onllm-dev/onwatch/v2/internal/continuation"
	a "github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"testing"
	"time"
)

type retirementHost struct {
	*codingFX
	expireFirst bool
	first       time.Time
	reads       int
}

func (h *retirementHost) ObserveRetainedRelayBWriteFence(ctx context.Context, sc app.CodingScope, receipt, pair string) (app.RelayBWriteFence, error) {
	h.reads++
	until := time.Now().Add(time.Minute)
	if h.expireFirst && h.reads == 1 {
		h.first = time.Now().Add(100 * time.Millisecond)
		until = h.first
	}
	return app.RelayBWriteFence{Scope: app.RelayBWriteFenceScope(sc, receipt, pair), Identity: a.TextDigest("explicit-test-only-writer-fence"), Expires: until}, nil
}
func TestRelayBSourceRetirementWindow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	f := newCodingFixture(t, "stop-verified")
	// Hold ONLY the original wait publication, not its terminal receipt. This
	// deterministically reproduces the observed ordering without racing sleeps.
	_, e := f.db.ExecContext(ctx, `CREATE TEMP TABLE pending_os_wait(t TEXT,r TEXT,code INTEGER,outcome TEXT); CREATE TEMP TRIGGER hold_wait BEFORE UPDATE OF local_wait ON dispatch_coding_v1 WHEN NEW.local_wait<>'' BEGIN INSERT INTO pending_os_wait VALUES(NEW.task,NEW.run,NEW.local_exit_code,NEW.local_wait);SELECT RAISE(IGNORE);END;`)
	if e != nil {
		t.Fatal(e)
	}
	result := make(chan error, 1)
	go func() { _, er := f.run(ctx); result <- er }()
	var task app.Task
	for ctx.Err() == nil {
		task, e = f.svc.Read(ctx, f.task.ID)
		if e == nil && task.Coding != nil && task.Coding.Stage == "tracking" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if task.Coding == nil || task.Coding.Stage != "tracking" {
		t.Fatal("source never reached tracking", e)
	}
	if _, e = f.svc.RequestCodexInterrupt(ctx, task.ID, task.RunID); e != nil {
		t.Fatal(e)
	}
	if e = <-result; e != nil {
		t.Fatal(e)
	}
	host := &retirementHost{codingFX: f.p}
	svc, e := app.New(ctx, f.db, host)
	if e != nil {
		t.Fatal(e)
	}
	captures := 0
	capture := func(dir string) error { captures++; return nil }
	check := func(fn func(string) error) (app.RelayBStopObservation, error) {
		return svc.InspectRelayBStoppedTree(ctx, task.ID, task.RunID, task.Choice, a.TextDigest("reviewed-pair"), fn)
	}
	got, e := check(capture)
	if !errors.Is(e, app.ErrRelayBPeer) || !got.Terminal || got.SourceFingerprint != "" || captures != 0 || host.reads != 0 {
		t.Fatal("unpublished OS wait was trusted", got, e, captures, host.reads)
	}
	// Verify the user-facing source-check action's service receives a distinct
	// denial: both reviews granted, native stop seen, still no checkpoint/send.
	relay, e := c.New(ctx, f.db, nil)
	if e != nil {
		t.Fatal(e)
	}
	spec := c.Example(time.Now())
	spec.Mode, spec.SourceTaskID, spec.Workspace = "provider", task.ID, task.Choice.Workspace
	spec.Source = c.Target{Platform: string(task.Choice.Platform), Account: task.Choice.Account, Model: task.Choice.Model}
	spec.Destination = c.Target{Platform: "B-service", Account: "test-only-b", Model: "model-b-1"}
	v, e := relay.Draft(ctx, spec)
	if e != nil {
		t.Fatal(e)
	}
	for _, entry := range []struct{ role, token string }{{"source", v.SourceApproval}, {"destination", v.DestinationApproval}} {
		if _, e := relay.Approve(ctx, v.ID, entry.role, entry.token); e != nil {
			t.Fatal(e)
		}
	}
	pin, e := relay.PinBSource(ctx, v.ID, task.RunID, f.p.git, host)
	if !errors.Is(e, c.ErrBlocked) || !pin.NativeInterrupt || pin.MayDispatch || pin.DestinationReceipt || pin.WorkspacePinned || pin.Fingerprint != "" || pin.Reason != "native_interrupt_seen_original_peer_not_cleanly_reaped" || host.reads != 0 {
		t.Fatal("product source-check accepted an unconfirmed original peer", pin, e)
	}
	var pins int
	if e := f.db.QueryRowContext(ctx, "SELECT count(*) FROM relay_b_source_pins WHERE task=?", v.ID).Scan(&pins); e != nil || pins != 0 {
		t.Fatal("blocked product check wrote a pin", pins, e)
	}
	var code int
	var how string
	if e = f.db.QueryRowContext(ctx, "SELECT code,outcome FROM pending_os_wait WHERE t=? AND r=?", task.ID, task.RunID).Scan(&code, &how); e != nil || code != 0 || how != "wait-after-stdio-close" {
		t.Fatal("original OS wait missing", e, how, code)
	}
	if _, e = f.db.ExecContext(ctx, "DROP TRIGGER hold_wait"); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []struct {
		code    any
		outcome string
	}{{7, how}, {0, "forced-local-kill"}, {nil, "forced-local-kill-no-numeric-exit"}} {
		if _, e = f.db.ExecContext(ctx, "UPDATE dispatch_coding_v1 SET local_exit_code=?,local_wait=? WHERE task=? AND run=?", bad.code, bad.outcome, task.ID, task.RunID); e != nil {
			t.Fatal(e)
		}
		if got, e = check(capture); !errors.Is(e, app.ErrRelayBPeer) || got.SourceFingerprint != "" || host.reads != 0 || captures != 0 {
			t.Fatal("unverified/forced local result was trusted", got, e)
		}
	}
	// Publish the unchanged wait(2) result actually produced by the original peer.
	if _, e = f.db.ExecContext(ctx, "UPDATE dispatch_coding_v1 SET local_exit_code=?,local_wait=? WHERE task=? AND run=?", code, how, task.ID, task.RunID); e != nil {
		t.Fatal(e)
	}
	host.expireFirst = true
	got, e = check(func(string) error {
		captures++
		timer := time.NewTimer(time.Until(host.first.Add(5 * time.Millisecond)))
		defer timer.Stop()
		select {
		case <-timer.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	if !errors.Is(e, app.ErrRelayBWriter) || !got.Terminal || got.SourceFingerprint != "" || host.reads != 2 || captures != 1 {
		t.Fatal("expired first sample renewed over an unprotected capture", got, e, host.reads, captures)
	}
	host.reads = 0
	host.expireFirst = false
	got, e = check(capture)
	if e != nil || got.SourceFingerprint == "" || host.reads != 2 || captures != 2 {
		t.Fatal(got, e)
	}
	if f.calls(t, "turn/start") != 1 || f.calls(t, "turn/interrupt") != 1 {
		t.Fatal("source was replayed")
	}
	held, e := svc.Read(ctx, task.ID)
	if e != nil || held.Queue == nil || !held.Queue.LeaseHeld {
		t.Fatal("observation released worktree", e)
	}
}
