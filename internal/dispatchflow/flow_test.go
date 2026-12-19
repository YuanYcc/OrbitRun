// SPDX-License-Identifier: AGPL-3.0-only
package dispatchflow

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	_ "modernc.org/sqlite"
)

type adapt func(context.Context, Launch) (Started, error)

func (a adapt) Start(c context.Context, r Launch) (Started, error) { return a(c, r) }

func TestScopedTwoAdapterWorkflowWithDurableReservations(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "flow.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := dispatchstate.NewStore(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Create(ctx, "task"); err != nil {
		t.Fatal(err)
	}
	apply := func(rev int64, event dispatchstate.Event, e dispatchstate.Evidence) {
		t.Helper()
		if _, err := store.Apply(ctx, "task", rev, event, e); err != nil {
			t.Fatal(err)
		}
	}
	apply(0, dispatchstate.Plan, dispatchstate.Evidence{})
	apply(1, dispatchstate.Assign, dispatchstate.Evidence{})
	a := dispatchplan.Target{Platform: "codex", Account: "local-codex", Model: "configured-codex"}
	b := dispatchplan.Target{Platform: "claude", Account: "local-claude", Model: "configured-claude"}
	now := time.Now()
	req := dispatchplan.Request{AuthorizedTargets: []dispatchplan.Target{a, b}, MaxSampleAge: time.Minute}
	candidate := func(id dispatchplan.Target) dispatchplan.Candidate {
		return dispatchplan.Candidate{Target: id, Healthy: true, CanStart: true, ChargeKnown: true, ApplicableLimitsKnown: true,
			Windows: []dispatchplan.WindowRule{{ID: "week", FloorBPS: 500, EstimatedBPS: 900, EstimateKnown: true}},
			Samples: []dispatchplan.WindowSample{{ID: "week", Target: id, RemainingBPS: 8000, ObservedAt: now, ResetsAt: now.Add(time.Hour)}}}
	}
	cd, cl := candidate(a), candidate(b)
	p := Permit{TaskID: "task", WorkspaceID: "approved-worktree", Target: a, ExpiresAt: now.Add(time.Minute), Auto: true, AllowStart: true}
	var calls []Launch
	f := Flow{State: store, Driver: adapt(func(_ context.Context, l Launch) (Started, error) {
		s, err := store.Read(ctx, l.TaskID)
		if err != nil || s.RunID != l.RunID || (s.Phase != dispatchstate.Starting && s.Phase != dispatchstate.Resuming) {
			t.Fatalf("launch without persisted reservation: %+v %v", s, err)
		}
		calls = append(calls, l)
		return Started{l.RunID, l.Target, "verified fixture receipt"}, nil
	})}
	if _, err := f.Start(ctx, now, req, []dispatchplan.Candidate{cd, cl}, p, "task", "different", "bad", 2, true, ""); !errors.Is(err, ErrPermission) {
		t.Fatal(err)
	}
	s, err := f.Start(ctx, now, req, []dispatchplan.Candidate{cd, cl}, p, "task", p.WorkspaceID, "first", 2, true, "")
	if err != nil || s.Phase != dispatchstate.Running {
		t.Fatalf("%+v %v", s, err)
	}
	if _, err := f.Start(ctx, now, req, []dispatchplan.Candidate{cd, cl}, p, "task", p.WorkspaceID, "duplicate", 2, true, ""); !errors.Is(err, dispatchstate.ErrRevision) {
		t.Fatal(err)
	}
	apply(4, dispatchstate.CheckpointLowQuota, dispatchstate.Evidence{RunID: "first", CheckpointID: "cp", Receipt: "fixture stop ack"})
	apply(5, dispatchstate.PrepareHandoff, dispatchstate.Evidence{CheckpointID: "cp"})
	p.Target = b
	if _, err := f.Start(ctx, now, req, []dispatchplan.Candidate{cl}, p, "task", p.WorkspaceID, "second", 6, true, "cp"); !errors.Is(err, ErrPermission) {
		t.Fatal(err)
	}
	p.AllowHandoff = true
	cd.Samples[0].RemainingBPS = 0
	s, err = f.Start(ctx, now, req, []dispatchplan.Candidate{cd, cl}, p, "task", p.WorkspaceID, "second", 6, true, "cp")
	if err != nil || s.Phase != dispatchstate.Running || len(calls) != 2 || calls[1].Target != b || calls[1].CheckpointID != "cp" {
		t.Fatalf("%+v %v calls=%+v", s, err, calls)
	}
	apply(8, dispatchstate.ConfirmExit, dispatchstate.Evidence{RunID: "second", Receipt: "fixture exit"})
	apply(9, dispatchstate.PassVerification, dispatchstate.Evidence{RunID: "second", Receipt: "fixture test result"})
}
