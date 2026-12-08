package handoff

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Checkpoint is the receiving side of a handoff. Conflicts are files that
// already differed; they are not overwritten.
type Checkpoint struct {
	Package   string    `json:"package"`
	Worktree  string    `json:"worktree"`
	Copied    []string  `json:"copied"`
	Conflicts []string  `json:"conflicts"`
	CreatedAt time.Time `json:"created_at"`
}

// Import verifies the package, refuses a repository with uncommitted work,
// and checks the files out in a new git worktree. Existing files that differ
// are reported and left untouched.
func Import(pkgDir, repo string) (Checkpoint, error) {
	if err := Verify(pkgDir); err != nil {
		return Checkpoint{}, err
	}
	if err := gitDirty(repo); err != nil {
		return Checkpoint{}, err
	}
	id := time.Now().UTC().Format("20060102T150405.000000000Z")
	worktree := filepath.Join(repo, ".soundingline", "worktrees", id)
	if err := os.MkdirAll(filepath.Dir(worktree), 0o700); err != nil {
		return Checkpoint{}, err
	}
	cmd := exec.Command("git", "-C", repo, "worktree", "add", "--detach", worktree, "HEAD")
	if out, err := cmd.CombinedOutput(); err != nil {
		return Checkpoint{}, fmt.Errorf("handoff: worktree: %s", strings.TrimSpace(string(out)))
	}
	data, err := os.ReadFile(filepath.Join(pkgDir, "manifest.json"))
	if err != nil {
		return Checkpoint{}, err
	}
	var man manifest
	if err := json.Unmarshal(data, &man); err != nil {
		return Checkpoint{}, err
	}
	cp := Checkpoint{Package: pkgDir, Worktree: worktree, CreatedAt: time.Now().UTC()}
	for _, f := range man.Files {
		src := filepath.Join(pkgDir, filepath.FromSlash(f.Path))
		dest := filepath.Join(worktree, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return cp, err
		}
		incoming, err := os.ReadFile(src)
		if err != nil {
			return cp, err
		}
		existing, err := os.ReadFile(dest)
		if err == nil && !bytes.Equal(existing, incoming) {
			cp.Conflicts = append(cp.Conflicts, f.Path)
			continue
		}
		if err == nil && bytes.Equal(existing, incoming) {
			cp.Copied = append(cp.Copied, f.Path)
			continue
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return cp, err
		}
		if err := os.WriteFile(dest, incoming, 0o600); err != nil {
			return cp, err
		}
		cp.Copied = append(cp.Copied, f.Path)
	}
	raw, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return cp, err
	}
	if err := os.WriteFile(filepath.Join(worktree, ".soundingline-checkpoint.json"), append(raw, '\n'), 0o600); err != nil {
		return cp, err
	}
	return cp, nil
}

// Resume reads a checkpoint and refuses to continue while conflicts remain.
func Resume(path string) (Checkpoint, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Checkpoint{}, err
	}
	var cp Checkpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return Checkpoint{}, err
	}
	if len(cp.Conflicts) > 0 {
		return cp, fmt.Errorf("handoff: %d file conflict(s) were left untouched", len(cp.Conflicts))
	}
	return cp, nil
}

func gitDirty(repo string) error {
	cmd := exec.Command("git", "-C", repo, "status", "--porcelain")
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("handoff: git status: %w", err)
	}
	if strings.TrimSpace(string(out)) != "" {
		return errors.New("handoff: the repository has uncommitted work; import will not overwrite it")
	}
	return nil
}
