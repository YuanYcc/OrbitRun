// SPDX-License-Identifier: AGPL-3.0-only
package personalai

import (
	"context"
	"database/sql"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	_ "modernc.org/sqlite"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type stubSource struct {
	drafts            map[string]Draft
	phase             string
	verified          bool
	verificationKnown bool
}

func (s stubSource) Snapshot(_ context.Context, id string) (Draft, error) {
	d, ok := s.drafts[id]
	if !ok {
		return Draft{}, sql.ErrNoRows
	}
	return d, nil
}
func (s stubSource) Outcome(_ context.Context, id string) (string, *bool, error) {
	if s.verified || s.verificationKnown {
		return s.phase, &s.verified, nil
	}
	return s.phase, nil, nil
}

type storeFixture struct {
	s      *Store
	src    *stubSource
	q      *dispatchqueue.Store
	db     *sql.DB
	blue   Blueprint
	policy Policy
	ctx    context.Context
}

func storeSetup(t *testing.T) storeFixture {
	t.Helper()
	ctx := context.Background()
	db, e := sql.Open("sqlite", filepath.Join(t.TempDir(), "personal.sqlite")+"?_pragma=busy_timeout(2500)")
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	st, e := dispatchstate.NewStore(ctx, db)
	if e != nil {
		t.Fatal(e)
	}
	q, e := dispatchqueue.New(ctx, db, 4)
	if e != nil {
		t.Fatal(e)
	}
	a := fixture("a", "codex", "local", "model-1", 0, 9000)
	b := fixture("b", "claude-code", "work", "model-2", 0, 9000)
	b.Candidate.Capabilities = append(b.Candidate.Capabilities, "verification")
	a.Revision = 0
	b.Revision = 0
	for _, d := range []Draft{a, b} {
		if e = st.Create(ctx, d.ID); e != nil {
			t.Fatal(e)
		}
	}
	src := &stubSource{drafts: map[string]Draft{a.ID: a, b.ID: b}, phase: "pending"}
	s, e := New(ctx, db, src, q)
	if e != nil {
		t.Fatal(e)
	}
	s.now = func() time.Time { return moment }
	blue, _ := Template("investigate")
	return storeFixture{s, src, q, db, blue, Policy{Drafts: map[string][]string{"inspect": {a.ID}, "verify": {b.ID}}}, ctx}
}
func TestConsentPinningBoundedReplansAndRestart(t *testing.T) {
	f := storeSetup(t)
	if _, e := f.s.Create(f.ctx, f.blue, f.policy); !errors.Is(e, ErrOff) {
		t.Fatal(e)
	}
	if e := f.s.SetEnabled(f.ctx, true); e != nil {
		t.Fatal(e)
	}
	v, e := f.s.Create(f.ctx, f.blue, f.policy)
	if e != nil || !v.Report.Queueable {
		t.Fatal(v, e)
	}
	if _, e = f.s.Adopt(f.ctx, v.ID, v.Revision, id("0")+id("0"), false); !errors.Is(e, ErrReview) {
		t.Fatal(e)
	}
	if _, e = f.s.Replan(f.ctx, v.ID, 0); !errors.Is(e, ErrState) {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		v, e = f.s.Replan(f.ctx, v.ID, v.Revision)
		if e != nil {
			t.Fatal(e)
		}
	}
	if _, e = f.s.Replan(f.ctx, v.ID, v.Revision); !errors.Is(e, ErrLimit) {
		t.Fatal(e)
	}
	if _, e = f.s.Adopt(f.ctx, v.ID, v.Revision-1, v.Fingerprint, false); !errors.Is(e, ErrState) {
		t.Fatal(e)
	}
	f.s.now = func() time.Time { return moment.Add(3 * time.Minute) }
	if _, e = f.s.Adopt(f.ctx, v.ID, v.Revision, v.Fingerprint, false); !errors.Is(e, ErrBlocked) {
		t.Fatal(e)
	}
	fresh, e := New(f.ctx, f.db, f.src, f.q)
	if e != nil {
		t.Fatal(e)
	}
	again, e := fresh.Read(f.ctx, v.ID)
	if e != nil || again.Replans != 2 || again.Fingerprint != v.Fingerprint {
		t.Fatal(again, e)
	}
	if e = f.s.SetEnabled(f.ctx, false); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Read(f.ctx, v.ID); !errors.Is(e, ErrOff) {
		t.Fatal(e)
	}
}
func TestVerifiedAndOfflineAdmissionAreDifferent(t *testing.T) {
	for _, offline := range []bool{false, true} {
		f := storeSetup(t)
		if e := f.s.SetEnabled(f.ctx, true); e != nil {
			t.Fatal(e)
		}
		if offline {
			for k, d := range f.src.drafts {
				d.Binding = false
				f.src.drafts[k] = d
			}
		}
		v, e := f.s.Create(f.ctx, f.blue, f.policy)
		if e != nil || !v.Report.ManualQueueable || v.Report.Queueable == offline {
			t.Fatal(v, e)
		}
		if offline {
			if _, e = f.s.Adopt(f.ctx, v.ID, v.Revision, v.Fingerprint, false); !errors.Is(e, ErrBlocked) {
				t.Fatal(e)
			}
		}
		got, e := f.s.Adopt(f.ctx, v.ID, v.Revision, v.Fingerprint, offline)
		if e != nil || !got.Adopted || got.Offline != offline || len(got.Progress) != 2 || got.Progress[0].State != "pending" {
			t.Fatal(got, e)
		}
		for _, k := range []string{id("a"), id("b")} {
			view, e := f.q.Inspect(f.ctx, k)
			if e != nil || view.WorkspaceBound || view.HeldRun != "" || view.Phase != dispatchstate.Pending {
				t.Fatal(view, e)
			}
		}
		deps, e := f.q.Dependencies(f.ctx, id("b"))
		if e != nil || len(deps) != 1 || deps[0] != id("a") {
			t.Fatal(deps, e)
		}
		for phase, state := range map[string]string{"paused": "paused", "waiting-for-quota": "waiting_quota", "waiting-for-approval": "waiting_approval", "handoff": "handoff_pending", "unrecognized": "evidence_required"} {
			f.src.phase = phase
			got, e = f.s.Read(f.ctx, v.ID)
			if e != nil || got.Progress[0].State != state {
				t.Fatal(got, e)
			}
		}
		f.src.phase = "completed"
		got, e = f.s.Read(f.ctx, v.ID)
		if e != nil || got.Progress[0].State != "evidence_required" {
			t.Fatal(got, e)
		}
		f.src.verified = true
		got, e = f.s.Read(f.ctx, v.ID)
		if e != nil || got.Progress[0].State != "verified" {
			t.Fatal(got, e)
		}
		f.src.phase = "failed"
		got, e = f.s.Read(f.ctx, v.ID)
		if e != nil || got.Progress[0].State != "stopped" {
			t.Fatal(got, e)
		}
		if _, e = f.s.Replan(f.ctx, v.ID, got.Revision); !errors.Is(e, ErrState) {
			t.Fatal(e)
		}
		if e = f.s.Forget(f.ctx, v.ID, got.Revision); e != nil {
			t.Fatal(e)
		}
		if _, e = f.q.Inspect(f.ctx, id("a")); e != nil {
			t.Fatal("forget deleted queue", e)
		}
	}
}
func TestAtomicQueueConflictAndConcurrentDoubleClick(t *testing.T) {
	f := storeSetup(t)
	if e := f.s.SetEnabled(f.ctx, true); e != nil {
		t.Fatal(e)
	}
	v, e := f.s.Create(f.ctx, f.blue, f.policy)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.q.Plan(f.ctx, []dispatchqueue.Entry{{Task: id("b"), Priority: 1}}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Adopt(f.ctx, v.ID, v.Revision, v.Fingerprint, false); e == nil {
		t.Fatal("partial commit")
	}
	again, e := f.s.Read(f.ctx, v.ID)
	if e != nil || again.Adopted || again.Revision != v.Revision {
		t.Fatal(again, e)
	}
	if _, e = f.q.Inspect(f.ctx, id("a")); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("partial queue item", e)
	}
	g := storeSetup(t)
	if e = g.s.SetEnabled(g.ctx, true); e != nil {
		t.Fatal(e)
	}
	v, e = g.s.Create(g.ctx, g.blue, g.policy)
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := g.s.Adopt(g.ctx, v.ID, v.Revision, v.Fingerprint, false)
			results <- e
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for e := range results {
		if e == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatal(wins)
	}
	var count int
	if e = g.db.QueryRow("SELECT count(*) FROM dispatchq_entries").Scan(&count); e != nil || count != 2 {
		t.Fatal(count, e)
	}
}
