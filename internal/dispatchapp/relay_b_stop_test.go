// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp_test

import (
	"context"
	"errors"
	c "github.com/onllm-dev/onwatch/v2/internal/continuation"
	a "github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Only an offline protocol peer. This test double is NOT registered in an app
// build, and the observation is never proof of real OS/provider quiescence.
type bSourceFakeFence struct {
	*codingFX
	broken string
	reads  int
}

func (h *bSourceFakeFence) ObserveRetainedRelayBWriteFence(ctx context.Context, s app.CodingScope, receipt, pair string) (app.RelayBWriteFence, error) {
	h.reads++
	w := app.RelayBWriteFence{Scope: app.RelayBWriteFenceScope(s, receipt, pair), Identity: a.TextDigest("test-only-fence-generation"), Expires: time.Now().Add(time.Minute)}
	switch h.broken {
	case "swapped":
		w.Scope = a.TextDigest("unrelated pairing")
	case "expired":
		w.Expires = time.Now().Add(-time.Second)
	case "changed":
		if h.reads%2 == 0 {
			w.Identity = a.TextDigest("a different test fence")
		}
	}
	return w, nil
}
func TestRelayBSourcePinSeam(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	f := newCodingFixture(t, "stop-verified")
	cmd := exec.Command(f.p.git, "-C", f.p.root, "-c", "user.name=B gate test", "-c", "user.email=test@invalid.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "independent synthetic baseline")
	cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	svc, e := c.New(ctx, f.db, nil)
	if e != nil {
		t.Fatal(e)
	}
	draft := func(target string) c.View {
		t.Helper()
		p := c.Example(time.Now())
		p.Mode = "provider"
		p.SourceTaskID = f.task.ID
		p.Workspace = f.task.Choice.Workspace
		p.Source = c.Target{Platform: string(f.task.Choice.Platform), Account: f.task.Choice.Account, Model: f.task.Choice.Model}
		p.Destination = c.Target{Platform: "B-service", Account: "bound-test-b", Model: target}
		v, e := svc.Draft(ctx, p)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	v := draft("target-1")
	id := v.ID
	goReady := make(chan struct{})
	errc := make(chan error, 1)
	go func() { close(goReady); _, e := f.run(ctx); errc <- e }()
	<-goReady
	var src app.Task
	for ctx.Err() == nil {
		src, e = f.svc.Read(ctx, f.task.ID)
		if e == nil && src.Coding != nil && src.Coding.Stage == "tracking" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if src.Coding == nil || src.Coding.Stage != "tracking" {
		t.Fatal("no active local test peer")
	}
	check := func(relay, run string, h app.Resolver) (c.BSourceCheck, error) {
		return svc.PinBSource(ctx, relay, run, f.p.git, h)
	}
	got, e := check(id, src.RunID, f.p)
	if !errors.Is(e, c.ErrApproval) || got.Reason != "review_both_exact_endpoints" {
		t.Fatal("scope", got, e)
	}
	approve := func(v c.View) {
		t.Helper()
		for _, k := range []struct{ role, proof string }{{"source", v.SourceApproval}, {"destination", v.DestinationApproval}} {
			if _, er := svc.Approve(ctx, v.ID, k.role, k.proof); er != nil {
				t.Fatal(er)
			}
		}
	}
	approve(v)
	got, e = check(id, src.RunID, f.p)
	if e == nil || got.NativeInterrupt || got.WorkspacePinned || got.MayDispatch || got.DestinationReceipt {
		t.Fatal("running accepted", got, e)
	}
	if _, e = f.svc.RequestCodexInterrupt(ctx, src.ID, src.RunID); e != nil {
		t.Fatal(e)
	}
	if e = <-errc; e != nil {
		t.Fatal(e)
	}
	count := func(table string) int {
		t.Helper()
		var n int
		if e := f.db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	got, e = check(id, src.RunID, f.p)
	if e == nil || !got.NativeInterrupt || got.WorkspacePinned || got.Reason != "native_interrupt_seen_writer_fence_missing" || count("relay_b_source_pins") != 0 {
		t.Fatal("terminal alone trusted", got, e)
	}
	for _, why := range []string{"swapped", "expired", "changed"} {
		h := &bSourceFakeFence{codingFX: f.p, broken: why}
		got, e = check(id, src.RunID, h)
		if e == nil || got.WorkspacePinned || count("relay_b_source_pins") != 0 {
			t.Fatal(why, got, e)
		}
	}
	h := &bSourceFakeFence{codingFX: f.p}
	got, e = check(id, strings.Repeat("0", 32), h)
	if e == nil || got.NativeInterrupt || count("relay_b_source_pins") != 0 {
		t.Fatal("wrong source run", got, e)
	}
	before := f.calls(t, "turn/start")
	got, e = check(id, src.RunID, h)
	if e != nil || !got.WorkspacePinned || len(got.Fingerprint) != 64 || got.MayDispatch || got.DestinationReceipt {
		t.Fatal("failed to bind actual fixture worktree", got, e)
	}
	pin := got.Fingerprint
	for i := 0; i < 2; i++ {
		g, er := check(id, src.RunID, h)
		if er != nil || g.Fingerprint != pin {
			t.Fatal("not idempotent", g, er)
		}
	}
	if count("relay_b_source_pins") != 1 || count("relay_runs") != 0 || count("relay_send_fences") != 0 || f.calls(t, "turn/start") != before {
		t.Fatal("inspection dispatched")
	}
	v2 := draft("target-2")
	approve(v2)
	g, er := check(v2.ID, src.RunID, h)
	if er != nil || g.Fingerprint == pin {
		t.Fatal("different target grants not bound", g, er)
	}
	if e = os.WriteFile(filepath.Join(f.p.root, "fixture-only.txt"), []byte("new dirty bytes under same filename"), 0600); e != nil {
		t.Fatal(e)
	}
	got, e = check(id, src.RunID, h)
	if !errors.Is(e, c.ErrWorkChanged) || got.WorkspacePinned || got.Reason != "source_or_workspace_changed_no_dispatch" {
		t.Fatal("silently repinned", got, e)
	}
	held, e := f.svc.Read(ctx, src.ID)
	if e != nil || held.Queue == nil || !held.Queue.LeaseHeld || count("relay_runs") != 0 || count("relay_send_fences") != 0 || f.calls(t, "turn/start") != before {
		t.Fatal("observer touched ownership")
	}
	if e = os.Rename(f.p.root, f.p.root+"-old"); e != nil {
		t.Fatal(e)
	}
	cmd = exec.Command(f.p.git, "clone", "--quiet", "--no-local", f.p.root+"-old", f.p.root)
	cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	if b, er := cmd.CombinedOutput(); er != nil {
		t.Fatal(string(b), er)
	}
	got, e = check(id, src.RunID, h)
	if e == nil || got.NativeInterrupt || got.WorkspacePinned {
		t.Fatal("replaced checkout accepted", got, e)
	}
}
