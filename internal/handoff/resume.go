package handoff

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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
	man, _, err := readVerified(pkgDir)
	if err != nil {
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
	srcRoot, err := os.OpenRoot(pkgDir)
	if err != nil {
		return Checkpoint{}, err
	}
	defer srcRoot.Close()
	destRoot, err := os.OpenRoot(worktree)
	if err != nil {
		return Checkpoint{}, err
	}
	defer destRoot.Close()
	cp := Checkpoint{Package: pkgDir, Worktree: worktree, CreatedAt: time.Now().UTC()}
	if len(man.Files) > 0 {
		if err := destRoot.Mkdir("context", 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return cp, err
		}
		info, err := destRoot.Lstat("context")
		if err != nil || !info.IsDir() {
			return cp, errors.New("handoff: receiving context must be an actual directory")
		}
	}
	for _, f := range man.Files {
		incoming, err := readPackageFile(srcRoot, f.Path, maxPackageFile)
		if err != nil {
			return cp, err
		}
		sum := sha256.Sum256(incoming)
		if hex.EncodeToString(sum[:]) != f.SHA256 || int64(len(incoming)) != f.Bytes {
			return cp, errors.New("handoff: an attachment changed after verification")
		}
		info, err := destRoot.Lstat(f.Path)
		if err == nil {
			if !info.Mode().IsRegular() || info.Size() > maxPackageFile {
				cp.Conflicts = append(cp.Conflicts, f.Path)
				continue
			}
			existing, err := destRoot.ReadFile(f.Path)
			if err != nil {
				return cp, err
			}
			if !bytes.Equal(existing, incoming) {
				cp.Conflicts = append(cp.Conflicts, f.Path)
			} else {
				cp.Copied = append(cp.Copied, f.Path)
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return cp, err
		}
		dst, err := destRoot.OpenFile(f.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return cp, err
		}
		_, err = dst.Write(incoming)
		closeErr := dst.Close()
		if err != nil {
			return cp, err
		}
		if closeErr != nil {
			return cp, closeErr
		}
		cp.Copied = append(cp.Copied, f.Path)
	}
	raw, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return cp, err
	}
	checkpoint, err := destRoot.OpenFile(".soundingline-checkpoint.json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return cp, err
	}
	_, err = checkpoint.Write(append(raw, '\n'))
	closeErr := checkpoint.Close()
	if err != nil {
		return cp, err
	}
	if closeErr != nil {
		return cp, closeErr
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
