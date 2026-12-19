// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"context"
	"database/sql"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	"github.com/onllm-dev/onwatch/v2/internal/personalai"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type boundAIProfiles struct {
	offlineAIProfiles
	tree dispatchqueue.Worktree
}

func (p boundAIProfiles) Resolve(ctx context.Context, c dispatchapp.Choice) (dispatchapp.Profile, error) {
	v, e := p.offlineAIProfiles.Resolve(ctx, c)
	v.QueueWorktree = p.tree
	return v, e
}
func TestPersonalAIRegisteredNativeVerification(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only local adapter fixture")
	}
	ctx := context.Background()
	dir := testhome.CanonicalTempDir(t)
	repo := filepath.Join(dir, "project")
	git, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.CommandContext(ctx, git, "init", "-q", repo)
	cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	if o, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(o))
	}
	tree, e := dispatchqueue.InspectGit(ctx, git, repo)
	if e != nil {
		t.Fatal(e)
	}
	const script = `#!/bin/sh
printf 'one\n' >> "$COUNT"
printf '%s\n' '{"type":"thread.started","thread_id":"0199a213-81c0-7800-8aa1-bbab2a035a53"}' '{"type":"turn.started"}' '{"type":"item.completed","item":{"type":"agent_message","text":"fixture answer"}}' '{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}'
`
	if e = os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", filepath.Join(dir, "test.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	host := boundAIProfiles{offlineAIProfiles{&workbenchFixtures{path: dir, workspace: repo, home: dir}}, tree}
	svc, e := dispatchapp.New(ctx, db, host)
	if e != nil {
		t.Fatal(e)
	}
	s, e := personalai.New(ctx, db, planSource{svc}, svc)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.SetEnabled(ctx, true); e != nil {
		t.Fatal(e)
	}
	const text = "safe local fixture"
	draft := func(model, expected string) dispatchapp.Task {
		t.Helper()
		d, e := svc.Create(ctx, dispatchapp.Choice{Platform: dispatchadapter.Codex, Account: "local", Workspace: "tree", Model: model}, text, dispatchadapter.TextDigest(expected))
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	a, b := draft("model-1", "fixture answer"), draft("model-2", "different")
	blue, _ := personalai.Template("investigate")
	p, e := s.Create(ctx, blue, personalai.Policy{Drafts: map[string][]string{"inspect": {a.ID}, "verify": {b.ID}}})
	if e != nil || !p.Report.Queueable {
		t.Fatal(p, e)
	}
	p, e = s.Adopt(ctx, p.ID, p.Revision, p.Fingerprint, false)
	if e != nil || !p.Adopted {
		t.Fatal(p, e)
	}
	count := func(want int) {
		t.Helper()
		raw, e := os.ReadFile(filepath.Join(dir, "runs"))
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			t.Fatal(e)
		}
		if n := strings.Count(string(raw), "one\n"); n != want {
			t.Fatal(n, want)
		}
	}
	count(0)
	for _, d := range []dispatchapp.Task{a, b} {
		if _, e = svc.BindQueue(ctx, d.ID, d.Revision, true); e != nil {
			t.Fatal(e)
		}
	}
	run := func(d dispatchapp.Task) dispatchapp.Task {
		t.Helper()
		v, e := svc.Confirm(ctx, d.ID, d.Revision, d.Choice, text, true)
		if e != nil || v.Task.Phase != dispatchstate.Verifying {
			t.Fatal(v, e)
		}
		return v.Task
	}
	block := func(d dispatchapp.Task) {
		t.Helper()
		_, e := svc.Confirm(ctx, d.ID, d.Revision, d.Choice, text, true)
		if !errors.Is(e, dispatchapp.ErrBlocked) {
			t.Fatal(e)
		}
	}
	progress := func(i int, want string) {
		t.Helper()
		v, e := s.Read(ctx, p.ID)
		if e != nil || v.Progress[i].State != want {
			t.Fatal(v, e)
		}
	}
	verify := func(d dispatchapp.Task, want dispatchstate.Phase) {
		t.Helper()
		v, e := svc.Verify(ctx, d.ID, d.Revision)
		if e != nil || v.Phase != want {
			t.Fatal(v, e)
		}
	}
	block(b)
	count(0)
	a = run(a)
	count(1)
	progress(0, "evidence_required")
	block(b)
	count(1)
	verify(a, dispatchstate.Completed)
	progress(0, "verified")
	b = run(b)
	count(2)
	progress(1, "evidence_required")
	verify(b, dispatchstate.Failed)
	progress(1, "stopped")
	count(2)
}
