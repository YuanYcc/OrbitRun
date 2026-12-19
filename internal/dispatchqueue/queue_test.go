// SPDX-License-Identifier: AGPL-3.0-only
package dispatchqueue_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	q "github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	st "github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	_ "modernc.org/sqlite"
)

type fixture struct {
	db    *sql.DB
	q     *q.Store
	state *st.Store
}

func open(t *testing.T, path string, slots int) *fixture {
	t.Helper()
	db, e := sql.Open("sqlite", path+"?_pragma=busy_timeout(10000)")
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, e = db.Exec("PRAGMA journal_mode=WAL"); e != nil {
		t.Fatal(e)
	}
	qq, e := q.New(context.Background(), db, slots)
	if e != nil {
		t.Fatal(e)
	}
	state, e := st.NewStore(context.Background(), db)
	if e != nil {
		t.Fatal(e)
	}
	return &fixture{db, qq, state}
}

func (f *fixture) create(t *testing.T, names ...string) {
	t.Helper()
	for _, id := range names {
		if e := f.state.Create(context.Background(), id); e != nil {
			t.Fatal(e)
		}
	}
}
func (f *fixture) add(t *testing.T, e ...q.Entry) {
	t.Helper()
	if err := f.q.Enqueue(context.Background(), e); err != nil {
		t.Fatal(err)
	}
}
func (f *fixture) step(t *testing.T, id string, event st.Event, evidence st.Evidence) st.Snapshot {
	t.Helper()
	ctx := context.Background()
	s, e := f.state.Read(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	s, e = f.state.Apply(ctx, id, s.Revision, event, evidence)
	if e != nil {
		t.Fatalf("%s %s: %v", id, event, e)
	}
	return s
}
func (f *fixture) assign(t *testing.T, ids ...string) {
	t.Helper()
	for _, id := range ids {
		f.step(t, id, st.Plan, st.Evidence{})
		f.step(t, id, st.Assign, st.Evidence{})
	}
}
func (f *fixture) reserve(id string, rev int64, event st.Event, run, checkpoint string, w q.Worktree) error {
	ctx := context.Background()
	tx, e := f.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	_, e = f.q.ReserveIn(ctx, tx, id, rev, event, st.Evidence{RunID: run, CheckpointID: checkpoint}, w)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func (f *fixture) mustReserve(t *testing.T, id, run string, w q.Worktree) {
	t.Helper()
	if e := f.reserve(id, 2, st.Reserve, run, "", w); e != nil {
		t.Fatal(id, e)
	}
}
func (f *fixture) view(t *testing.T, id string) q.View {
	t.Helper()
	v, e := f.q.Inspect(context.Background(), id)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func assertErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
func next(t *testing.T, qq *q.Store) []string {
	t.Helper()
	views, e := qq.Next(context.Background(), 32)
	if e != nil {
		t.Fatal(e)
	}
	ids := []string{}
	for _, v := range views {
		ids = append(ids, v.Task)
	}
	return ids
}

type gitFixture struct {
	git, root, sibling string
	main, other        q.Worktree
}

func gitCmd(t *testing.T, git string, args ...string) {
	t.Helper()
	cmd := exec.Command(git, args...)
	cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "PATH=" + os.Getenv("PATH")}
	if v := os.Getenv("SystemRoot"); v != "" {
		cmd.Env = append(cmd.Env, "SystemRoot="+v)
	}
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("local git %v: %v: %s", args, e, out)
	}
}
func checkedTree(t *testing.T, git, path string) q.Worktree {
	t.Helper()
	w, e := q.InspectGit(context.Background(), git, path)
	if e != nil {
		t.Fatalf("inspect %s: %v", path, e)
	}
	return w
}
func trees(t *testing.T) gitFixture {
	t.Helper()
	git, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	git, e = filepath.Abs(git)
	if e != nil {
		t.Fatal(e)
	}
	base := t.TempDir()
	root := filepath.Join(base, "parent")
	sibling := filepath.Join(base, "sibling")
	gitCmd(t, git, "init", "-q", root)
	if e = os.WriteFile(filepath.Join(root, "one.txt"), []byte("original\n"), 0600); e != nil {
		t.Fatal(e)
	}
	gitCmd(t, git, "-C", root, "add", "one.txt")
	gitCmd(t, git, "-C", root, "-c", "user.name=OrbitRun test", "-c", "user.email=test@invalid.example", "-c", "commit.gpgsign=false", "commit", "-qm", "local fixture")
	gitCmd(t, git, "-C", root, "worktree", "add", "-q", "--detach", sibling, "HEAD")
	return gitFixture{git, root, sibling, checkedTree(t, git, root), checkedTree(t, git, sibling)}
}

func TestImmutableDAGRejectsCyclesAndRollsBackWholeBatch(t *testing.T) {
	ctx := context.Background()
	g := trees(t)
	f := open(t, filepath.Join(t.TempDir(), "queue.sqlite"), 3)
	f.create(t, "a", "b", "c", "d", "e")
	entry := func(id string, deps ...string) q.Entry { return q.Entry{Task: id, Worktree: g.main, DependsOn: deps} }
	for _, c := range []struct {
		batch []q.Entry
		want  error
	}{
		{[]q.Entry{entry("a", "b"), entry("b", "a")}, q.ErrCycle},
		{[]q.Entry{entry("a", "a")}, q.ErrCycle},
		{[]q.Entry{entry("a"), entry("a")}, q.ErrDuplicate},
		{[]q.Entry{entry("a"), entry("b", "a", "a")}, q.ErrInput},
		{[]q.Entry{entry("a"), entry("b", "c")}, q.ErrDependency},
	} {
		assertErr(t, f.q.Enqueue(ctx, c.batch), c.want)
		_, e := f.q.Inspect(ctx, "a")
		assertErr(t, e, sql.ErrNoRows)
	}
	// Child may be listed before its new parent. Existing edges cannot be modified later.
	f.add(t, q.Entry{Task: "b", Worktree: g.other, Priority: 100, DependsOn: []string{"a"}}, q.Entry{Task: "a", Worktree: g.main, Priority: 10}, q.Entry{Task: "c", Worktree: g.other, Priority: 10}, q.Entry{Task: "d", Worktree: g.other, Priority: 50})
	assertErr(t, f.q.Enqueue(ctx, []q.Entry{entry("a", "b")}), q.ErrDuplicate)
	if got := next(t, f.q); !reflect.DeepEqual(got, []string{"d", "a", "c"}) {
		t.Fatalf("priority/FIFO or dependency: %v", got)
	}
	if !f.view(t, "b").DependencyBlocked {
		t.Fatal("dependent runnable before verification")
	}
	f.assign(t, "a", "b")
	assertErr(t, f.reserve("b", 2, st.Reserve, "run-b", "", g.other), q.ErrDependency)
	f.mustReserve(t, "a", "run-a", g.main)
	evidence := st.Evidence{RunID: "run-a", Receipt: "local test receipt"}
	f.step(t, "a", st.ConfirmStarted, evidence)
	f.step(t, "a", st.ConfirmExit, evidence)
	if !f.view(t, "b").DependencyBlocked {
		t.Fatal("native exit treated as verified")
	}
	assertErr(t, f.q.Release(ctx, "a", "run-a"), q.ErrHeld)
	f.step(t, "a", st.PassVerification, evidence)
	if f.view(t, "b").DependencyBlocked {
		t.Fatal("verified completion did not unblock")
	}
	assertErr(t, f.q.Release(ctx, "a", "stale-run"), q.ErrHeld)
	if e := f.q.Release(ctx, "a", "run-a"); e != nil {
		t.Fatal(e)
	}
	assertErr(t, f.q.Prune(ctx, "a"), q.ErrDependency)
	f.mustReserve(t, "b", "run-b", g.other)
	ev := st.Evidence{RunID: "run-b", Receipt: "failure evidence"}
	f.step(t, "b", st.ConfirmStarted, ev)
	f.step(t, "b", st.ConfirmNativeFailure, ev)
	assertErr(t, f.q.Prune(ctx, "b"), q.ErrHeld)
	if e := f.q.Release(ctx, "b", "run-b"); e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"b", "a"} {
		if e := f.q.Prune(ctx, id); e != nil {
			t.Fatal(e)
		}
		_, e := f.q.Inspect(ctx, id)
		assertErr(t, e, sql.ErrNoRows)
		if _, e = f.state.Read(ctx, id); e != nil {
			t.Fatal("removed original audit record", e)
		}
	}
}

func TestRealGitWorktreesAliasesSubtreesAndCapacity(t *testing.T) {
	ctx := context.Background()
	g := trees(t)
	f := open(t, filepath.Join(t.TempDir(), "queue.sqlite"), 2)
	npath := filepath.Join(g.root, "nested")
	gitCmd(t, g.git, "init", "-q", npath)
	nested := checkedTree(t, g.git, npath)
	p3 := filepath.Join(filepath.Dir(g.root), "third")
	gitCmd(t, g.git, "-C", g.root, "worktree", "add", "-q", "--detach", p3, "HEAD")
	third := checkedTree(t, g.git, p3)
	plainSub := filepath.Join(g.root, "plain")
	if e := os.Mkdir(plainSub, 0700); e != nil {
		t.Fatal(e)
	}
	same := checkedTree(t, g.git, plainSub)
	f.create(t, "main", "same", "nested", "sibling", "third")
	f.add(t, q.Entry{Task: "main", Worktree: g.main}, q.Entry{Task: "same", Worktree: same}, q.Entry{Task: "nested", Worktree: nested}, q.Entry{Task: "sibling", Worktree: g.other}, q.Entry{Task: "third", Worktree: third})
	f.assign(t, "main", "nested", "sibling", "same", "third")
	f.mustReserve(t, "main", "main-run", g.main)
	for _, x := range []struct {
		id string
		w  q.Worktree
	}{{"same", same}, {"nested", nested}} {
		if !f.view(t, x.id).WorkspaceBlocked {
			t.Fatal("unblocked alias or nested checkout")
		}
		assertErr(t, f.reserve(x.id, 2, st.Reserve, "x-"+x.id, "", x.w), q.ErrOverlap)
	}
	assertErr(t, f.reserve("sibling", 2, st.Reserve, "wrong", "", g.main), q.ErrWorkspace)
	f.mustReserve(t, "sibling", "sibling-run", g.other)
	if !f.view(t, "third").CapacityBlocked {
		t.Fatal("global limit ignored")
	}
	assertErr(t, f.reserve("third", 2, st.Reserve, "third-run", "", third), q.ErrCapacity)
	if e := os.WriteFile(filepath.Join(g.sibling, "one.txt"), []byte("changed in isolated checkout"), 0600); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(g.root, "one.txt"))
	if e != nil || string(b) != "original\n" {
		t.Fatal("sibling file leaked into main", e)
	}
	_, e = q.New(ctx, f.db, 4)
	assertErr(t, e, q.ErrConfig)
}

func TestAtomicClaimRaceAcrossIndependentDatabaseHandles(t *testing.T) {
	ctx := context.Background()
	g := trees(t)
	dbpath := filepath.Join(t.TempDir(), "queue.sqlite")
	a, b := open(t, dbpath, 8), open(t, dbpath, 8)
	a.create(t, "first", "second")
	a.add(t, q.Entry{Task: "first", Worktree: g.main}, q.Entry{Task: "second", Worktree: g.main})
	a.assign(t, "first", "second")
	if _, e := a.db.Exec("CREATE TABLE test_account(run TEXT PRIMARY KEY)"); e != nil {
		t.Fatal(e)
	}
	// Account and queue state in the caller-owned transaction both roll back together.
	tx, e := a.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec("INSERT INTO test_account VALUES('aborted')"); e != nil {
		t.Fatal(e)
	}
	if _, e = a.q.ReserveIn(ctx, tx, "first", 2, st.Reserve, st.Evidence{RunID: "aborted"}, g.main); e != nil {
		t.Fatal(e)
	}
	if e = tx.Rollback(); e != nil {
		t.Fatal(e)
	}
	var count int
	if e = a.db.QueryRow("SELECT count(*) FROM test_account").Scan(&count); e != nil || count != 0 {
		t.Fatal(e, count)
	}
	if v := a.view(t, "first"); v.HeldRun != "" || v.Phase != st.Assigned || v.Revision != 2 {
		t.Fatal(v)
	}
	var wg sync.WaitGroup
	results := make(chan error, 16)
	start := make(chan struct{})
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			id := "first"
			if i%2 == 1 {
				id = "second"
			}
			s := a
			if i%4 >= 2 {
				s = b
			}
			results <- s.reserve(id, 2, st.Reserve, fmt.Sprintf("r-%d", i), "", g.main)
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	wins := 0
	for e := range results {
		if e == nil {
			wins++
			continue
		}
		if !errors.Is(e, st.ErrRevision) && !errors.Is(e, q.ErrOverlap) {
			t.Fatalf("unexpected contention result: %v", e)
		}
	}
	if wins != 1 {
		t.Fatalf("got %d committed claims, want 1", wins)
	}
	if e = a.db.QueryRow("SELECT count(*) FROM dispatchq_leases").Scan(&count); e != nil || count != 1 {
		t.Fatal(e, count)
	}
}

func TestRestartRetainsUncertainWorkAndCheckpointResumeIsFenced(t *testing.T) {
	ctx := context.Background()
	g := trees(t)
	path := filepath.Join(t.TempDir(), "queue.sqlite")
	f := open(t, path, 2)
	f.create(t, "old", "blocked")
	f.add(t, q.Entry{Task: "old", Worktree: g.main}, q.Entry{Task: "blocked", Worktree: g.main})
	f.assign(t, "old", "blocked")
	f.mustReserve(t, "old", "r1", g.main)
	f.step(t, "old", st.ObserveUncertainRun, st.Evidence{RunID: "r1"})
	if e := f.db.Close(); e != nil {
		t.Fatal(e)
	}
	f = open(t, path, 2)
	if v := f.view(t, "old"); v.Phase != st.NeedsEvidence || v.HeldRun != "r1" {
		t.Fatal(v)
	}
	assertErr(t, f.q.Release(ctx, "old", "r1"), q.ErrHeld)
	assertErr(t, f.reserve("blocked", 2, st.Reserve, "oops", "", g.main), q.ErrOverlap)
	assertErr(t, f.reserve("old", 4, st.ReserveResume, "r2", "untrusted", g.main), st.ErrTransition)
	s := f.step(t, "old", st.ConfirmStopped, st.Evidence{RunID: "r1", Receipt: "native stopped", CheckpointID: "checkpoint-1"})
	assertErr(t, f.q.Release(ctx, "old", "r1"), q.ErrHeld)
	assertErr(t, f.reserve("old", s.Revision, st.ReserveResume, "r2", "wrong", g.main), st.ErrTransition)
	if e := f.reserve("old", s.Revision, st.ReserveResume, "r2", "checkpoint-1", g.main); e != nil {
		t.Fatal(e)
	}
	assertErr(t, f.q.Release(ctx, "old", "r1"), q.ErrHeld)
	if v := f.view(t, "old"); v.Phase != st.Resuming || v.HeldRun != "r2" {
		t.Fatal(v)
	}
	ev := st.Evidence{RunID: "r2", Receipt: "trusted receipt", CheckpointID: "checkpoint-2"}
	f.step(t, "old", st.ConfirmStarted, ev)
	f.step(t, "old", st.CheckpointPaused, ev)
	f.step(t, "old", st.CancelBeforeLaunch, st.Evidence{})
	if e := f.q.Release(ctx, "old", "r2"); e != nil {
		t.Fatal(e)
	}
	f.mustReserve(t, "blocked", "allowed", g.main)
}

func TestReadOnlyInspectionRejectsUnverifiedAndReboundCheckout(t *testing.T) {
	ctx := context.Background()
	g := trees(t)
	for _, c := range []struct{ git, path string }{{"git", g.root}, {g.git, "."}, {g.git, t.TempDir()}} {
		_, e := q.InspectGit(ctx, c.git, c.path)
		assertErr(t, e, q.ErrWorkspace)
	}
	f := open(t, filepath.Join(t.TempDir(), "queue.sqlite"), 1)
	f.create(t, "target", "zero", "alias")
	assertErr(t, f.q.Enqueue(ctx, []q.Entry{{Task: "zero"}}), q.ErrWorkspace)
	f.add(t, q.Entry{Task: "target", Worktree: g.other})
	f.assign(t, "target")
	assertErr(t, f.reserve("target", 2, st.Reserve, "empty", "", q.Worktree{}), q.ErrWorkspace)
	p := filepath.Join(g.sibling, ".git")
	if e := os.WriteFile(p, []byte("gitdir: "+filepath.Join(g.root, ".git")+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	assertErr(t, f.reserve("target", 2, st.Reserve, "rebound", "", g.other), q.ErrWorkspace)
	if v := f.view(t, "target"); v.Phase != st.Assigned || v.HeldRun != "" {
		t.Fatal(v)
	}
	alias := filepath.Join(filepath.Dir(g.root), "alias")
	if e := os.Symlink(g.root, alias); e == nil {
		f.add(t, q.Entry{Task: "alias", Worktree: checkedTree(t, g.git, alias)})
		f.assign(t, "alias")
		f.mustReserve(t, "alias", "r-alias", g.main)
	}
}

func TestFailedPrerequisiteNeverUnblocksFollower(t *testing.T) {
	ctx := context.Background()
	g := trees(t)
	f := open(t, filepath.Join(t.TempDir(), "queue.sqlite"), 2)
	f.create(t, "p", "c")
	f.add(t, q.Entry{Task: "p", Worktree: g.main}, q.Entry{Task: "c", Worktree: g.other, DependsOn: []string{"p"}})
	f.assign(t, "p", "c")
	f.mustReserve(t, "p", "run-p", g.main)
	ev := st.Evidence{RunID: "run-p", Receipt: "local test"}
	f.step(t, "p", st.ConfirmStarted, ev)
	f.step(t, "p", st.ConfirmNativeFailure, ev)
	if e := f.q.Release(ctx, "p", "run-p"); e != nil {
		t.Fatal(e)
	}
	assertErr(t, f.reserve("c", 2, st.Reserve, "c-run", "", g.other), q.ErrDependency)
}
