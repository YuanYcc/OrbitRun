// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
	st "github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

// Only the new boundary is exercised: a lost first reply, followed by a read
// while the SAME turn has not finished. This real child speaks a synthetic
// protocol; it has no model, account, network or right to incur charges.
func TestCodingReadOwnedActiveAfterLostACK(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	f := newCodingFixture(t, "lost-turn-ack")
	first, e := f.run(ctx)
	if !errors.Is(e, dispatchflow.ErrUncertain) || first.Coding == nil || first.Coding.Turn != "" || first.Phase != st.NeedsEvidence || f.calls(t, "turn/start") != 1 {
		t.Fatal("fixture must drop first ACK", first.Coding, e)
	}
	f.p.exhaust = true // read may be authorized; any new model turn is not.
	n := 0
	read := func(mode string) (app.Task, error) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(f.p.home, "offline-fixture-mode"), []byte(mode), 0600); err != nil {
			t.Fatal(err)
		}
		v, err := f.reopen(t).ReconcileCodexCoding(ctx, first.ID)
		n++
		if f.calls(t, "turn/start") != 1 || f.calls(t, "thread/start") != 1 || f.calls(t, "thread/read") != n || f.calls(t, "thread/resume") != 0 || f.calls(t, "turn/interrupt") != 0 {
			t.Fatal("non-read provider operation or duplicate lookup")
		}
		return v, err
	}
	for _, mode := range []string{"recover-active-wrong-input", "recover-active-error"} {
		v, e := read(mode)
		if !errors.Is(e, dispatchflow.ErrUncertain) || v.Coding == nil || v.Coding.Turn != "" {
			t.Fatal("unbound/contradictory read became accepted", mode, v.Coding, e)
		}
	}
	for i := 0; i < 2; i++ {
		v, e := read("recover-active")
		if e != nil || v.Coding == nil || v.Coding.Stage != "tracking" || v.Coding.Session != fSession || v.Coding.Thread != fThread || v.Coding.Turn != fTurn || v.RunID != first.RunID || v.Coding.Terminal != "" || v.Coding.TerminalSource != "" || v.Coding.Receipt != "" || v.Coding.TerminalIdentityVerified || v.Phase != st.NeedsEvidence || v.Coding.StopRequested || v.Queue == nil || !v.Queue.LeaseHeld {
			t.Fatal("not an exact non-terminal observation", v.Coding, v.Phase, e)
		}
		re, e := f.reopen(t).Read(ctx, v.ID)
		if e != nil || re.Coding == nil || re.Coding.Turn != fTurn || re.Coding.Terminal != "" {
			t.Fatal("identity not durable after reopening", e)
		}
	}
	v, e := read("recover-active-other-turn")
	if !errors.Is(e, dispatchflow.ErrUncertain) || v.Coding == nil || v.Coding.Turn != fTurn {
		t.Fatal("replaced the previously bound turn", v.Coding, e)
	}
	done, e := read("lost-turn-ack")
	if e != nil || done.Coding == nil || done.Coding.Turn != fTurn || done.Coding.Terminal != "completed" || !done.Coding.TerminalIdentityVerified || done.Coding.TerminalSource != "thread/read" || done.Phase != st.Verifying {
		t.Fatal("later exact terminal not verified", done.Coding, e)
	}
}

// A read before the owner receives its ACK must not make that owner abandon a
// healthy turn. A later real turn/completed still wins exactly once.
func TestCodingReadOwnedActiveRacingDelayedACK(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	f := newCodingFixture(t, "recover-active-delayed-ack")
	type result struct {
		task app.Task
		err  error
	}
	ch := make(chan result, 1)
	go func() { v, e := f.run(ctx); ch <- result{v, e} }()
	release := func() {
		if e := os.WriteFile(filepath.Join(f.p.home, "release-synthetic-ack"), []byte("test"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	defer func() {
		if _, e := os.Stat(filepath.Join(f.p.home, "release-synthetic-ack")); os.IsNotExist(e) {
			release()
			<-ch
		}
	}()
	for {
		if _, e := os.Stat(filepath.Join(f.p.home, "synthetic-peer-history.json")); e == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(5 * time.Millisecond)
	}
	pending, e := f.reopen(t).ReconcileCodexCoding(ctx, f.task.ID)
	if e != nil || pending.Coding == nil || pending.Coding.Turn != fTurn || pending.Coding.TerminalIdentityVerified || pending.Phase != st.Starting {
		t.Fatal("read invented a launch or terminal receipt", pending.Coding, pending.Phase, e)
	}
	release()
	v := <-ch
	if v.err != nil || v.task.Coding == nil || !v.task.Coding.TerminalIdentityVerified || v.task.Coding.TerminalSource != "turn/completed" || v.task.Coding.Turn != fTurn || v.task.Phase != st.Verifying {
		t.Fatal("delayed true ACK lost to exact readback", v.task.Coding, v.err)
	}
	if f.calls(t, "turn/start") != 1 || f.calls(t, "thread/read") != 1 || f.calls(t, "thread/resume") != 0 || f.calls(t, "turn/interrupt") != 0 {
		t.Fatal("unexpected provider operation")
	}
}
