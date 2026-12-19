package handoff

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, repo string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func cleanRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); errors.Is(err, exec.ErrNotFound) {
		t.Skip("worktree integration requires Git")
	}
	repo := t.TempDir()
	git(t, repo, "init")
	git(t, repo, "config", "user.email", "test@example.com")
	git(t, repo, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("base\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "README.md")
	git(t, repo, "commit", "-m", "base")
	return repo
}

func TestImportRefusesUncommittedWork(t *testing.T) {
	repo := cleanRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("dirty\n"), 0600); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(t.TempDir(), "pkg")
	note := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(note, []byte("task note\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Export(Request{Task: "continue", OutputDir: pkg, Files: []string{note}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(pkg, repo); err == nil {
		t.Fatal("import overwrote a dirty repository")
	}
	body, err := os.ReadFile(filepath.Join(repo, "README.md"))
	if err != nil || string(body) != "dirty\n" {
		t.Fatalf("readme changed to %q", body)
	}
}

func TestImportUsesAWorktreeAndReportsConflicts(t *testing.T) {
	repo := cleanRepo(t)
	pkg := filepath.Join(t.TempDir(), "pkg")
	note := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(note, []byte("fresh\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Export(Request{Task: "continue", OutputDir: pkg, Files: []string{note}}); err != nil {
		t.Fatal(err)
	}
	cp, err := Import(pkg, repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(cp.Conflicts) != 0 {
		t.Fatalf("conflicts %+v", cp.Conflicts)
	}
	got, err := os.ReadFile(filepath.Join(cp.Worktree, "context", "note.txt"))
	if err != nil || string(got) != "fresh\n" {
		t.Fatalf("worktree file %q err %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(repo, "context", "note.txt")); !os.IsNotExist(err) {
		t.Fatal("import wrote into the main worktree")
	}
	loaded, err := Resume(filepath.Join(cp.Worktree, ".soundingline-checkpoint.json"))
	if err != nil || loaded.Worktree != cp.Worktree {
		t.Fatalf("%+v err %v", loaded, err)
	}
}

func TestImportWithoutGitLeavesDestinationUntouched(t *testing.T) {
	repo := t.TempDir()
	pkg := filepath.Join(t.TempDir(), "pkg")
	note := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(note, []byte("context"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Export(Request{Task: "continue", OutputDir: pkg, Files: []string{note}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := Import(pkg, repo); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("expected a missing Git executable, got %v", err)
	}
	if contents, err := os.ReadDir(repo); err != nil || len(contents) != 0 {
		t.Fatalf("destination changed without Git: %v (%v)", contents, err)
	}
}
