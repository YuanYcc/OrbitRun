// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	a "github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
	plan "github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	q "github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	st "github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
	_ "modernc.org/sqlite"
)

type profiles struct {
	git, root, exe, count           string
	tree                            q.Worktree
	exhausted, broken, wrongBinding bool
}

func (p *profiles) Resolve(_ context.Context, c app.Choice) (app.Profile, error) {
	if c.Account == "unbound" {
		return app.Profile{}, app.ErrNoBinding
	}
	t := plan.Target{Platform: string(c.Platform), Account: c.Account, Model: c.Model}
	now := time.Now()
	remaining := 8000
	if p.exhausted {
		remaining = 0
	}
	cand := plan.Candidate{Target: t, Healthy: true, CanStart: true, Capabilities: []string{"read-only-native-turn"}, ApplicableLimitsKnown: true, ChargeKnown: true,
		Windows: []plan.WindowRule{{ID: "short", FloorBPS: 100, EstimatedBPS: 50, EstimateKnown: true}},
		Samples: []plan.WindowSample{{ID: "short", Target: t, RemainingBPS: remaining, ObservedAt: now, ResetsAt: now.Add(time.Hour)}}}
	w := p.tree
	if p.wrongBinding {
		w = q.Worktree{}
	}
	env := []string{"COUNT=" + p.count}
	if p.broken {
		env = append(env, "BROKEN=1")
	}
	return app.Profile{Choice: c, Candidate: cand, QueueWorktree: w, WorkspaceIsolated: true, IncludedBillingOnly: true,
		Binding: a.Binding{ID: "fixture-queue", Platform: c.Platform, Account: c.Account, ExactModels: []string{c.Model}, Workspace: p.root, Executable: p.exe}, Environment: env}, nil
}

type appFx struct {
	svc *app.Service
	p   *profiles
	db  *sql.DB
}

func appFixture(t *testing.T) appFx {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Linux shell fixture, not a Windows runtime test")
	}
	dir := testhome.CanonicalTempDir(t)
	root := filepath.Join(dir, "checkout")
	git, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	command := exec.Command(git, "init", "-q", root)
	command.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	if o, e := command.CombinedOutput(); e != nil {
		t.Fatalf("local git fixture: %v %s", e, o)
	}
	tree, e := q.InspectGit(context.Background(), git, root)
	if e != nil {
		t.Fatal(e)
	}
	exe := filepath.Join(dir, "codex")
	const script = `#!/bin/sh
printf 'one\n' >> "$COUNT"
if [ "$BROKEN" = "1" ]; then printf 'unstructured local fixture\n'; exit 0; fi
printf '%s\n' '{"type":"thread.started","thread_id":"0199a213-81c0-7800-8aa1-bbab2a035a53"}' '{"type":"turn.started"}' '{"type":"item.completed","item":{"type":"agent_message","text":"OK-local-only"}}' '{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}'
`
	if e = os.WriteFile(exe, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	f := &profiles{git: git, root: root, exe: exe, count: filepath.Join(dir, "count"), tree: tree}
	db, e := sql.Open("sqlite", filepath.Join(dir, "dispatch.sqlite")+"?_pragma=busy_timeout(2500)")
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	svc, e := app.New(context.Background(), db, f)
	if e != nil {
		t.Fatal(e)
	}
	return appFx{svc, f, db}
}
func (f appFx) draft(t *testing.T, account string) app.Task {
	t.Helper()
	task, e := f.svc.Create(context.Background(), app.Choice{Platform: a.Codex, Account: account, Model: "gpt-fixture-1", Workspace: "approved-local-tree"}, "local only", a.TextDigest("OK-local-only"))
	if e != nil {
		t.Fatal(e)
	}
	return task
}
func (f appFx) detail(t *testing.T, id string) app.Task {
	t.Helper()
	r, e := f.svc.Read(context.Background(), id)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func (f appFx) countRuns(t *testing.T, want int) {
	t.Helper()
	b, e := os.ReadFile(f.p.count)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		t.Fatal(e)
	}
	if n := strings.Count(string(b), "one\n"); n != want {
		t.Fatalf("got %d actual fixture invocations, want %d", n, want)
	}
}
func (f appFx) run(t *testing.T, id string) app.Task {
	t.Helper()
	d := f.detail(t, id)
	r, e := f.svc.Confirm(context.Background(), id, d.Revision, d.Choice, "local only", true)
	if e != nil {
		t.Fatalf("run: %v %+v", e, r)
	}
	if r.Task.Phase != st.Verifying {
		t.Fatal(r)
	}
	return r.Task
}
func (f appFx) deny(t *testing.T, id, why string) {
	t.Helper()
	d := f.detail(t, id)
	r, e := f.svc.Confirm(context.Background(), id, d.Revision, d.Choice, "local only", true)
	if !errors.Is(e, app.ErrBlocked) || len(r.Readiness.Reasons) == 0 || r.Readiness.Reasons[0].Code != why {
		t.Fatalf("expected %s, got %+v %v", why, r, e)
	}
}
func (f appFx) verify(t *testing.T, d app.Task) app.Task {
	t.Helper()
	v, e := f.svc.Verify(context.Background(), d.ID, d.Revision)
	if e != nil || v.Phase != st.Completed {
		t.Fatal(e, v)
	}
	return v
}
func TestIntegratedQueueConfirmationReceiptVerificationAndLegacyMigration(t *testing.T) {
	ctx := context.Background()
	f := appFixture(t)
	p := f.draft(t, "parent")
	child := f.draft(t, "child")
	legacy := f.draft(t, "legacy")
	unbound := f.draft(t, "unbound")
	// Simulate upgrading a clean P0-only store: drop *only* the new, empty
	// scheduler tables and reopen the actual application, retaining older tasks.
	for _, table := range []string{"dispatchq_ancestors", "dispatchq_deps", "dispatchq_entries", "dispatchq_leases", "dispatchq_scopes", "dispatchq_config"} {
		if _, e := f.db.Exec("DROP TABLE " + table); e != nil {
			t.Fatal(e)
		}
	}
	svc, e := app.New(ctx, f.db, f.p)
	if e != nil {
		t.Fatal(e)
	}
	f.svc = svc
	if v := f.detail(t, legacy.ID); v.Queue != nil || v.Digest != legacy.Digest {
		t.Fatal(v)
	}
	if e = f.svc.Enqueue(ctx, []app.QueueSpec{{Task: p.ID}, {Task: unbound.ID}}); !errors.Is(e, app.ErrNoBinding) {
		t.Fatal(e)
	}
	if v := f.detail(t, p.ID); v.Queue != nil {
		t.Fatal("partial enrollment")
	}
	if e = f.svc.Enqueue(ctx, []app.QueueSpec{{Task: child.ID, Priority: 100, DependsOn: []string{p.ID}}, {Task: p.ID, Priority: 50}}); e != nil {
		t.Fatal(e)
	}
	// No approval on enrollment. A preexisting single task keeps the P0 path.
	f.countRuns(t, 0)
	v := f.run(t, legacy.ID)
	if v.Queue != nil {
		t.Fatal(v)
	}
	f.deny(t, p.ID, "queue_legacy_run_active")
	f.countRuns(t, 1)
	f.verify(t, v)
	f.deny(t, child.ID, "queue_dependency_not_verified")
	f.p.exhausted = true
	f.deny(t, p.ID, "window_exhausted")
	f.p.exhausted = false
	r, e := f.svc.Confirm(ctx, p.ID, 0, p.Choice, "local only", false)
	if !errors.Is(e, app.ErrReview) {
		t.Fatal(r, e)
	}
	f.countRuns(t, 1)
	f.p.wrongBinding = true
	f.deny(t, p.ID, "queue_workspace_binding_changed")
	f.countRuns(t, 1)
	var unmatched int
	if e = f.db.QueryRow("SELECT count(*) FROM dispatch_capacity WHERE account=?", p.Choice.Account).Scan(&unmatched); e != nil || unmatched != 0 {
		t.Fatal("workspace rejection leaked account capacity", unmatched, e)
	}
	f.p.wrongBinding = false
	p = f.run(t, p.ID)
	if p.Queue == nil || !p.Queue.LeaseHeld {
		t.Fatal(p)
	}
	f.countRuns(t, 2)
	sibling := f.draft(t, "legacy-2")
	f.deny(t, sibling.ID, "queue_legacy_run_active")
	f.deny(t, child.ID, "queue_dependency_not_verified")
	p = f.verify(t, p)
	if p.Queue == nil || p.Queue.LeaseHeld {
		t.Fatal("terminal verification did not settle lease", p)
	}
	if c := f.detail(t, child.ID); c.Queue == nil || c.Queue.DependencyBlocked || c.Queue.WorkspaceBlocked {
		t.Fatal(c)
	}
	child = f.run(t, child.ID)
	f.verify(t, child)
	f.countRuns(t, 3)
}
func TestIntegratedUncertainLeaseNeverFreesFromRestartOrCrossAccount(t *testing.T) {
	ctx := context.Background()
	f := appFixture(t)
	p := f.draft(t, "first")
	other := f.draft(t, "separate-account")
	if e := f.svc.Enqueue(ctx, []app.QueueSpec{{Task: p.ID}, {Task: other.ID}}); e != nil {
		t.Fatal(e)
	}
	f.p.broken = true
	_, e := f.svc.Confirm(ctx, p.ID, 0, p.Choice, "local only", true)
	if !errors.Is(e, dispatchflow.ErrUncertain) {
		t.Fatal(e)
	}
	f.p.broken = false
	f.svc, e = app.New(ctx, f.db, f.p)
	if e != nil {
		t.Fatal(e)
	}
	s := f.detail(t, p.ID)
	if s.Phase != st.NeedsEvidence || s.Queue == nil || !s.Queue.LeaseHeld {
		t.Fatal(s)
	}
	if _, e = f.svc.Reconcile(ctx, p.ID); !errors.Is(e, dispatchflow.ErrUncertain) {
		t.Fatal(e)
	}
	f.deny(t, other.ID, "queue_workspace_in_use")
	f.countRuns(t, 1)
}
func TestOfflinePlanRequiresSeparateHostBindThenExplicitRun(t *testing.T) {
	ctx := context.Background()
	f := appFixture(t)
	t0 := f.draft(t, "verified")
	f.svc, _ = app.New(ctx, f.db, nil)
	if e := f.svc.PlanQueue(ctx, []app.QueueSpec{{Task: t0.ID, Priority: 2}}); e != nil {
		t.Fatal(e)
	}
	if v := f.detail(t, t0.ID); v.Queue == nil || v.Queue.WorkspaceBound || v.Queue.LeaseHeld {
		t.Fatal(v)
	}
	if _, e := f.svc.BindQueue(ctx, t0.ID, 0, true); !errors.Is(e, app.ErrNoBinding) {
		t.Fatal(e)
	}
	f.countRuns(t, 0)
	var e error
	f.svc, e = app.New(ctx, f.db, f.p)
	if e != nil {
		t.Fatal(e)
	}
	f.deny(t, t0.ID, "queue_workspace_not_bound")
	if _, e = f.svc.BindQueue(ctx, t0.ID, 0, false); !errors.Is(e, app.ErrReview) {
		t.Fatal(e)
	}
	t0, e = f.svc.BindQueue(ctx, t0.ID, 0, true)
	if e != nil || !t0.Queue.WorkspaceBound || t0.Queue.LeaseHeld || t0.RunID != "" {
		t.Fatal(e, t0)
	}
	if _, e = f.svc.BindQueue(ctx, t0.ID, 0, true); !errors.Is(e, q.ErrDuplicate) {
		t.Fatal(e)
	}
	f.countRuns(t, 0)
	v := f.run(t, t0.ID)
	if !v.Queue.LeaseHeld {
		t.Fatal(v)
	}
	f.verify(t, v)
	f.countRuns(t, 1)
}
