// SPDX-License-Identifier: AGPL-3.0-only
package crossreview

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitFixture(t *testing.T) (git, repo, base, head string) {
	t.Helper()
	git, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	repo = t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		c := exec.Command(git, append([]string{"-C", repo}, args...)...)
		c.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_AUTHOR_DATE=2020-01-02T03:04:05Z", "GIT_COMMITTER_DATE=2020-01-02T03:04:05Z"}
		o, e := c.CombinedOutput()
		if e != nil {
			t.Fatalf("local git: %s %v", o, e)
		}
		return strings.TrimSpace(string(o))
	}
	write := func(p, s string) {
		if e := os.WriteFile(filepath.Join(repo, p), []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	run("init", "-q")
	write("counter.go", "package counter\n// untouched comment never disclosed\nconst Limit = 3\n")
	write("other.txt", "not in scope\n")
	run("add", ".")
	commit := func() string {
		run("-c", "user.name=Local", "-c", "user.email=fixture@invalid.example", "-c", "commit.gpgsign=false", "commit", "-qam", "fixture")
		return run("rev-parse", "HEAD")
	}
	base = commit()
	write("counter.go", "package counter\n// untouched comment never disclosed\nconst Limit = 4\n")
	write("other.txt", "unsent change\n")
	head = commit()
	write("untracked.txt", "untracked never disclosed\n")
	return
}
func TestOnlySelectedCommittedChangedLines(t *testing.T) {
	git, repo, a, b := gitFixture(t)
	p, e := BuildPacket(context.Background(), git, repo, a, b, []string{"counter.go"})
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Lines) != 2 || p.Lines[0].Side != "old" || p.Lines[1].Side != "new" || p.Lines[1].Number != 3 || p.Lines[1].Text != "const Limit = 4" {
		t.Fatal(p)
	}
	if len(p.Digest) != 64 || !p.Valid() {
		t.Fatal("invalid digest")
	}
	for _, s := range []string{"counter.go\n../", "../counter.go", ".env", ".git/config", "nested/.secret", "/abs"} {
		if _, e = BuildPacket(context.Background(), git, repo, a, b, []string{s}); e == nil {
			t.Fatalf("accepted %q", s)
		}
	}
	altered := p
	altered.Lines = append([]Line(nil), p.Lines...)
	altered.Lines[0].Text = "different"
	if altered.Valid() {
		t.Fatal("modified snapshot had valid commitment")
	}
}
