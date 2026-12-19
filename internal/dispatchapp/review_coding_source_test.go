// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp_test

import (
	"context"
	"encoding/json"
	"errors"
	cr "github.com/onllm-dev/onwatch/v2/internal/crossreview"
	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDReadsOnlyCorrectlyBoundCompletedNativeSource(t *testing.T) {
	ctx := context.Background()
	f := newCodingFixture(t, "completed")
	g := func(args ...string) string {
		t.Helper()
		c := exec.Command(f.p.git, append([]string{"-C", f.p.root, "-c", "user.name=Offline specimen", "-c", "user.email=offline@invalid.example", "-c", "commit.gpgsign=false"}, args...)...)
		c.Env = []string{"LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatal(string(b), e)
		}
		return strings.TrimSpace(string(b))
	}
	if e := os.WriteFile(filepath.Join(f.p.root, "fixture-only.txt"), []byte("safe old line\n"), 0600); e != nil {
		t.Fatal(e)
	}
	g("add", "--", "fixture-only.txt")
	g("commit", "-qm", "before")
	base := g("rev-parse", "HEAD")
	w, e := f.svc.CrossReviews(ctx, f.p.git, nil)
	if e != nil {
		t.Fatal(e)
	}
	if v, e := w.Sources(ctx); e != nil || len(v) != 0 {
		t.Fatal(v, e)
	}
	got, e := f.run(ctx)
	if e != nil || got.Coding == nil || !got.Coding.TerminalIdentityVerified {
		t.Fatal(e, got)
	}
	g("add", "--", "fixture-only.txt")
	g("commit", "-qm", "after")
	head := g("rev-parse", "HEAD")
	sources, e := w.Sources(ctx)
	if e != nil || len(sources) != 1 || sources[0].Task != got.ID || sources[0].Model != got.Choice.Model || sources[0].Origin != "codex-bound-completed-turn" {
		t.Fatal(sources, e)
	}
	serialized, _ := json.Marshal(sources)
	for _, private := range []string{fSession, fTurn, fThread, f.p.root, got.Coding.Receipt, fixtureText, got.Choice.Account} {
		if strings.Contains(string(serialized), private) {
			t.Fatal("private data in index", private)
		}
	}
	src, packet, e := w.Preview(ctx, got.ID, base, head, []string{"fixture-only.txt"})
	if e != nil || !packet.Valid() || src.Run != got.RunID || src.SessionKey != cr.SessionKey(src.Author, fSession) || len(packet.Lines) != 2 {
		t.Fatal(src, packet, e)
	}
	d := app.ReviewDraft{Task: got.ID, Base: base, Head: head, Files: packet.Files, Reviewers: []cr.Target{src.Author}, MaxRounds: 1, Digest: packet.Digest, Reviewed: true}
	if _, e = w.Create(ctx, d); !errors.Is(e, cr.ErrScope) {
		t.Fatal("author could review itself", e)
	}
	d.Reviewers = []cr.Target{{Platform: "local", Account: "isolated", Model: "other-2"}}
	job, e := w.Create(ctx, d)
	if e != nil {
		t.Fatal(e)
	}
	if w.TransportConfigured() {
		t.Fatal("a packet reader became a model")
	}
	if _, e = w.Confirm(ctx, cr.Grant{Approved: true, Case: job.ID, Digest: packet.Digest, Round: 1, Reviewer: d.Reviewers[0], Expires: time.Now().Add(time.Minute)}); !errors.Is(e, cr.ErrUnavailable) {
		t.Fatal(e)
	}
	deny := func() {
		t.Helper()
		lst, e := w.Sources(ctx)
		if e != nil || len(lst) != 0 {
			t.Fatal(lst, e)
		}
		if _, _, e = w.Preview(ctx, got.ID, base, head, packet.Files); !errors.Is(e, cr.ErrUnavailable) {
			t.Fatal(e)
		}
	}
	f.p.wrongBinding = true
	deny()
	f.p.wrongBinding = false
	// Join against the saved source task's exact input/model/worktree. The
	// original terminal still structurally verifies but the new choice is not it.
	edited := got.Choice
	edited.Model = "unattested-model-9"
	b, _ := json.Marshal(edited)
	if _, e = f.db.ExecContext(ctx, "UPDATE dispatch_meta SET choice=? WHERE id=?", b, got.ID); e != nil {
		t.Fatal(e)
	}
	deny()
	b, _ = json.Marshal(got.Choice)
	if _, e = f.db.ExecContext(ctx, "UPDATE dispatch_meta SET choice=? WHERE id=?", b, got.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.db.ExecContext(ctx, "UPDATE dispatch_coding_v1 SET receipt=? WHERE task=?", strings.Repeat("1", 64), got.ID); e != nil {
		t.Fatal(e)
	}
	deny()
	if f.calls(t, "turn/start") != 1 || f.calls(t, "thread/read") != 0 {
		t.Fatal("source preview started or re-read a model")
	}
}
