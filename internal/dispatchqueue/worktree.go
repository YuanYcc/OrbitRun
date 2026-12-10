// SPDX-License-Identifier: AGPL-3.0-only
package dispatchqueue

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var ErrWorkspace = errors.New("not a verified local Git worktree")

// Worktree is opaque and must be constructed by a trusted local host, not
// decoded from HTTP input. Discovery does not checkout a branch, run hooks,
// clean a tree or grant the right to execute code inside it.
type Worktree struct {
	path, gitdir, gitKey, scope, scopeKey string
	ancestors                             []string // leaf first. Device/volume + file identity, not user-supplied ID.
}

func directoryKey(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", ErrWorkspace
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.IsDir() {
		return "", ErrWorkspace
	}
	return fileKey(f, st)
}

func collect(path string) ([]string, error) {
	var keys []string
	for {
		k, e := directoryKey(path)
		if e != nil {
			return nil, e
		}
		keys = append(keys, k)
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		if len(keys) > 256 {
			return nil, ErrWorkspace
		}
		path = parent
	}
	return keys, nil
}
func fresh(w Worktree) ([]string, error) {
	if w.path == "" || w.gitdir == "" || w.scope == "" || len(w.ancestors) == 0 {
		return nil, ErrWorkspace
	}
	keys, e := collect(w.path)
	if e != nil || len(keys) != len(w.ancestors) {
		return nil, ErrWorkspace
	}
	for i, k := range keys {
		if k != w.ancestors[i] {
			return nil, ErrWorkspace
		}
	}
	scope, e := directoryKey(w.scope)
	if e != nil || scope != w.scopeKey {
		return nil, ErrWorkspace
	}
	k, e := markerKey(w.path)
	if e != nil || k != w.gitKey {
		return nil, ErrWorkspace
	}
	return keys, nil
}

// BoundTo verifies the exact authorized native working directory, not just the repository root.
func (w Worktree) BoundTo(canonicalDirectory string) bool {
	if w.scope == "" || canonicalDirectory != w.scope {
		return false
	}
	_, e := fresh(w)
	return e == nil
}

// A linked worktree stores its administrative directory in a .git file. Check
// that binding again at every write; an old administrative directory can still
// exist after a checkout's pointer has been replaced.
func markerKey(root string) (string, error) {
	marker := filepath.Join(root, ".git")
	st, e := os.Stat(marker)
	if e != nil {
		return "", ErrWorkspace
	}
	if st.IsDir() {
		return directoryKey(marker)
	}
	if !st.Mode().IsRegular() || st.Size() < 9 || st.Size() > 16384 {
		return "", ErrWorkspace
	}
	f, e := os.Open(marker)
	if e != nil {
		return "", ErrWorkspace
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 16385))
	if e != nil || len(b) > 16384 {
		return "", ErrWorkspace
	}
	line := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	v, ok := strings.CutPrefix(line, "gitdir: ")
	if !ok || v == "" || strings.ContainsAny(v, "\x00\r\n") {
		return "", ErrWorkspace
	}
	if !filepath.IsAbs(v) {
		v = filepath.Join(root, v)
	}
	return directoryKey(v)
}

// InspectGit accepts only an absolute, host-selected Git executable and an
// explicit existing checkout path. No shell, remote, API or provider is used.
func InspectGit(ctx context.Context, git, checkout string) (Worktree, error) {
	if !filepath.IsAbs(git) || !filepath.IsAbs(checkout) {
		return Worktree{}, ErrWorkspace
	}
	checkout, e := filepath.EvalSymlinks(checkout)
	if e != nil {
		return Worktree{}, ErrWorkspace
	}
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(bounded, git, "-C", checkout, "rev-parse", "--path-format=absolute", "--show-toplevel", "--absolute-git-dir")
	cmd.Env = []string{"LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	if v := os.Getenv("SystemRoot"); v != "" {
		cmd.Env = append(cmd.Env, "SystemRoot="+v)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return Worktree{}, ErrWorkspace
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(out.String(), "\r\n", "\n"), "\n"), "\n")
	if len(lines) != 2 || !filepath.IsAbs(lines[0]) || !filepath.IsAbs(lines[1]) {
		return Worktree{}, ErrWorkspace
	}
	root, e := filepath.EvalSymlinks(lines[0])
	if e != nil {
		return Worktree{}, ErrWorkspace
	}
	rel, e := filepath.Rel(root, checkout)
	if e != nil || !filepath.IsLocal(rel) {
		return Worktree{}, ErrWorkspace
	}
	admin, e := filepath.EvalSymlinks(lines[1])
	if e != nil {
		return Worktree{}, ErrWorkspace
	}
	keys, e := collect(root)
	if e != nil {
		return Worktree{}, e
	}
	gk, e := directoryKey(admin)
	if e != nil {
		return Worktree{}, e
	}
	if marker, e := markerKey(root); e != nil || marker != gk {
		return Worktree{}, ErrWorkspace
	}
	scope, e := directoryKey(checkout)
	if e != nil {
		return Worktree{}, e
	}
	return Worktree{path: root, gitdir: admin, gitKey: gk, scope: checkout, scopeKey: scope, ancestors: keys}, nil
}
