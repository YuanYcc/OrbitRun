// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// captureGit requires the canonical checkout path, including every parent.
// Windows TEMP can contain an 8.3 alias, and some systems symlink their temp root.
func checkpointTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func checkpointRepo(t *testing.T) (string, string, func(...string) string) {
	t.Helper()
	git, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	dir := checkpointTempDir(t)
	g := func(args ...string) string {
		t.Helper()
		c := exec.Command(git, append([]string{"-C", dir}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatalf("git %v: %s %v", args, b, e)
		}
		return string(bytes.TrimSpace(b))
	}
	g("init", "-q", "-b", "main")
	if e = os.WriteFile(filepath.Join(dir, "work.txt"), []byte("base\n"), 0600); e != nil {
		t.Fatal(e)
	}
	g("add", ".")
	g("-c", "user.name=Test", "-c", "user.email=test@invalid", "commit", "-qm", "base")
	return dir, git, g
}
func ckNotes() WorkNotes {
	return WorkNotes{Acceptance: []string{"all elapsed tests pass"}, CurrentGoal: "merge intervals", Results: []string{"first pass"}, Pending: []string{"overlap"}, Tests: []string{"initial go test failed"}, Issues: []string{"overlap missing"}, Decisions: []string{"do not edit tests"}, Next: "fix overlap"}
}

func TestLocalCheckpointFactsDurabilityAndNoReplay(t *testing.T) {
	dir, git, g := checkpointRepo(t)
	s, b, dbPath := fixtureService(t)
	spec := Example(time.Now())
	spec.Mode = "provider"
	v := draft(t, s, spec)
	write := func(body string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(dir, "work.txt"), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("partial\n")
	got, e := s.SaveWorkCheckpoint(testCtx, v.ID, git, dir, ckNotes())
	if e != nil {
		t.Fatal(e)
	}
	if got.Task != v.ID || len(got.Digest) != 64 || got.ChangedFiles != 1 || got.ResumeAllowed {
		t.Fatal(got)
	}
	again, e := s.SaveWorkCheckpoint(testCtx, v.ID, git, dir, ckNotes())
	if e != nil || again.Digest != got.Digest {
		t.Fatal(again, e)
	}
	restarted, e := New(testCtx, serviceDB(t, dbPath), nil)
	if e != nil {
		t.Fatal(e)
	}
	checked, e := restarted.CheckWorkCheckpoint(testCtx, v.ID, got.Digest, git, dir)
	if e != nil || !checked.WorkspaceMatched || checked.ResumeAllowed || checked.Reason != "source_stop_unverified_no_replay" {
		t.Fatal(checked, e)
	}
	if checked.Local.Git.Head != g("rev-parse", "HEAD") || checked.Local.Git.Changes[0].Path != "work.txt" || checked.Local.Git.Branch != "refs/heads/main" {
		t.Fatal(checked.Local.Git)
	}
	raw, _ := json.Marshal(got)
	for _, secret := range []string{dir, "work.txt", "merge intervals", "partial", checked.Local.Git.Head, spec.Source.Account} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("summary leaked %q", secret)
		}
	}
	if b.source.Load() != 0 || b.dest.Load() != 0 {
		t.Fatal("dispatched")
	}
	write("changed\n")
	if c, e := restarted.CheckWorkCheckpoint(testCtx, v.ID, got.Digest, git, dir); !errors.Is(e, ErrWorkChanged) || c.WorkspaceMatched || c.Local != nil {
		t.Fatalf("accepted dirty content drift %+v %v", c, e)
	}
	write("partial\n")
	g("add", "work.txt")
	if _, e = restarted.CheckWorkCheckpoint(testCtx, v.ID, got.Digest, git, dir); !errors.Is(e, ErrWorkChanged) {
		t.Fatal("index drift accepted", e)
	}
}

func TestLocalCheckpointIsolationAndAuthority(t *testing.T) {
	dir, git, g := checkpointRepo(t)
	s, _, _ := fixtureService(t)
	v := draft(t, s, Example(time.Now()))
	notes := ckNotes()
	got, e := s.SaveWorkCheckpoint(testCtx, v.ID, git, dir, notes)
	if e != nil {
		t.Fatal(e)
	}
	other := draft(t, s, Example(time.Now()))
	if _, e = s.CheckWorkCheckpoint(testCtx, other.ID, got.Digest, git, dir); e == nil {
		t.Fatal("different task read private evidence")
	}
	clone := filepath.Join(checkpointTempDir(t), "clone")
	if b, e := exec.Command(git, "clone", "--local", "--no-hardlinks", dir, clone).CombinedOutput(); e != nil {
		t.Fatal(string(b), e)
	}
	if _, e = s.CheckWorkCheckpoint(testCtx, v.ID, got.Digest, git, clone); !errors.Is(e, ErrWorkChanged) {
		t.Fatal("identical clone accepted", e)
	}
	if _, e = s.SaveWorkCheckpoint(testCtx, v.ID, git, clone, notes); !errors.Is(e, ErrWorkChanged) {
		t.Fatal("task rebound", e)
	}
	g("switch", "-qc", "other")
	if _, e = s.CheckWorkCheckpoint(testCtx, v.ID, got.Digest, git, dir); !errors.Is(e, ErrWorkChanged) {
		t.Fatal("branch drift", e)
	}
	g("switch", "-q", "main")
	if _, e = s.Approve(testCtx, v.ID, "source", v.SourceApproval); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CheckWorkCheckpoint(testCtx, v.ID, got.Digest, git, dir); !errors.Is(e, ErrWorkChanged) {
		t.Fatal("authorization drift", e)
	}
	updated, e := s.SaveWorkCheckpoint(testCtx, v.ID, git, dir, notes)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := s.CheckWorkCheckpoint(testCtx, v.ID, updated.Digest, git, dir); e != nil || !r.Local.Ledger.Grants[0].Approved || r.Local.Ledger.Grants[0].Proof != v.SourceApproval || r.Local.Ledger.Grants[1].Approved || r.ResumeAllowed {
		t.Fatal(r, e)
	}
	if _, e = s.db.Exec("UPDATE relay_work_checkpoints SET body='{}' WHERE digest=?", updated.Digest); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CheckWorkCheckpoint(testCtx, v.ID, updated.Digest, git, dir); !errors.Is(e, ErrUncertain) {
		t.Fatal("tampered packet accepted", e)
	}
}
func TestLocalCheckpointSafeBoundedGit(t *testing.T) {
	dir, git, g := checkpointRepo(t)
	if _, err := captureGit(testCtx, git, dir+string(os.PathSeparator)+"."); !errors.Is(err, ErrWorkScope) {
		t.Fatal("accepted noncanonical checkout path", err)
	}
	path := filepath.Join(dir, "work.txt")
	marker := filepath.Join(t.TempDir(), "hook-ran")
	// Git clean filters and fsmonitor should never run; the snapshot reads raw
	// file bytes, index entries and commit trees, not diff or status machinery.
	if e := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("work.txt filter=custom\n"), 0600); e != nil {
		t.Fatal(e)
	}
	g("config", "filter.custom.clean", "touch "+marker)
	g("config", "core.fsmonitor", "touch "+marker)
	if e := os.WriteFile(path, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	data, e := captureGit(testCtx, git, dir)
	if e != nil || len(data.Changes) != 2 {
		t.Fatal(data, e)
	}
	if _, e = os.Stat(marker); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("external filter or fsmonitor ran")
	}
	if e = os.WriteFile(filepath.Join(dir, ".env"), []byte("never read"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = captureGit(testCtx, git, dir); !errors.Is(e, ErrWorkScope) {
		t.Fatal("sensitive untracked path processed", e)
	}
	if e = os.Remove(filepath.Join(dir, ".env")); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(path, filepath.Join(dir, "alias.txt")); e == nil {
		if _, e = captureGit(testCtx, git, dir); !errors.Is(e, ErrWorkScope) {
			t.Fatal("symlink followed", e)
		}
	}
}

func TestLocalCheckpointUnknownRunSurvivesRestartWithoutResubmission(t *testing.T) {
	dir, git, _ := checkpointRepo(t)
	s, b, path := fixtureService(t)
	v := approveAll(t, s, draft(t, s, Example(time.Now())))
	b.receipt = func(k key, op string, _ *receipt) error {
		if k.Role == "source" && op == "start" {
			return ErrUncertain
		}
		return nil
	}
	got, e := s.Run(testCtx, v.ID)
	if !errors.Is(e, ErrUncertain) || got.RunID == "" || b.source.Load() != 1 {
		t.Fatal(got, e)
	}
	saved, e := s.SaveWorkCheckpoint(testCtx, v.ID, git, dir, ckNotes())
	if e != nil {
		t.Fatal(e)
	}
	restarted, e := New(testCtx, serviceDB(t, path), b)
	if e != nil {
		t.Fatal(e)
	}
	for range 2 {
		chk, e := restarted.CheckWorkCheckpoint(testCtx, v.ID, saved.Digest, git, dir)
		if e != nil || chk.ResumeAllowed || chk.Local == nil || chk.Local.Ledger.Run != got.RunID || chk.Reason != "source_stop_unverified_no_replay" || b.source.Load() != 1 || b.dest.Load() != 0 || b.stops.Load() != 0 {
			t.Fatal(chk, e)
		}
	}
}
