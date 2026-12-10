// SPDX-License-Identifier: AGPL-3.0-only
package dispatchstate

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	_ "modernc.org/sqlite"
)

func TestPersistentRunAndHandoff(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "dispatch.sqlite")
	open := func() (*sql.DB, *Store) {
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		s, err := NewStore(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		return db, s
	}
	db, s := open()
	if err := s.Create(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	apply := func(rev int64, event Event, ev Evidence, phase Phase) {
		t.Helper()
		got, err := s.Apply(ctx, "demo", rev, event, ev)
		if err != nil || got.Phase != phase || got.Revision != rev+1 {
			t.Fatalf("%s: got %+v %v", event, got, err)
		}
	}
	apply(0, Plan, Evidence{}, Planning)
	apply(1, RequireApproval, Evidence{}, Approval)
	apply(2, Assign, Evidence{}, Assigned)
	var wins atomic.Int32
	var wg sync.WaitGroup
	for _, run := range []string{"first", "duplicate"} {
		wg.Add(1)
		go func(run string) {
			defer wg.Done()
			if _, err := s.Apply(ctx, "demo", 3, Reserve, Evidence{RunID: run}); err == nil {
				wins.Add(1)
			} else if !errors.Is(err, ErrRevision) {
				t.Errorf("unexpected result: %v", err)
			}
		}(run)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("expected one reservation, got %d", wins.Load())
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, s = open()
	defer db.Close()
	got, err := s.Read(ctx, "demo")
	if err != nil || got.Phase != Starting {
		t.Fatalf("not persisted: %+v %v", got, err)
	}
	run := got.RunID
	apply(4, ObserveUncertainRun, Evidence{RunID: run}, NeedsEvidence)
	if _, err := s.Apply(ctx, "demo", 5, ReserveResume, Evidence{RunID: "b", CheckpointID: "snap"}); !errors.Is(err, ErrTransition) {
		t.Fatalf("uncertain runner replayed: %v", err)
	}
	apply(5, ConfirmStopped, Evidence{RunID: run, Receipt: "stopped", CheckpointID: "snap"}, Paused)
	apply(6, PrepareHandoff, Evidence{CheckpointID: "snap"}, Handoff)
	apply(7, ReserveResume, Evidence{RunID: "b", CheckpointID: "snap"}, Resuming)
	if _, err := s.Apply(ctx, "demo", 8, ConfirmStarted, Evidence{RunID: run, Receipt: "wrong"}); !errors.Is(err, ErrTransition) {
		t.Fatalf("old receipt accepted: %v", err)
	}
	apply(8, ConfirmStarted, Evidence{RunID: "b", Receipt: "started"}, Running)
	apply(9, ConfirmExit, Evidence{RunID: "b", Receipt: "ok"}, Verifying)
	apply(10, PassVerification, Evidence{RunID: "b", Receipt: "tested"}, Completed)
}
