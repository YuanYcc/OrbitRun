// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"bytes"
	"context"
	"crypto/sha1" // Git's existing object identifier, not our integrity digest.
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	stdhash "hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

var ErrWorkScope = errors.New("checkpoint needs a bounded local Git root with ordinary files and a committed HEAD; no partial snapshot saved")
var ErrWorkChanged = errors.New("checkpoint no longer matches this physical checkout, Git state or local ledger; no dispatch")

const maxWorkPaths = 4096
const maxWorkBytes = 64 << 20
const maxFileBytes = 8 << 20

type WorkChange struct {
	Path    string `json:"path"`
	Index   string `json:"index"`
	Working string `json:"workingBytes"`
}
type WorkGit struct {
	Identity string       `json:"physicalRootId"`
	Branch   string       `json:"branchOrDetached"`
	Head     string       `json:"head"`
	Content  string       `json:"bytesAndIndexSha256"`
	Changes  []WorkChange `json:"changes"`
}

type limitedOut struct {
	bytes.Buffer
	cap int
}

func (w *limitedOut) Write(p []byte) (int, error) {
	if len(p) > w.cap-w.Len() {
		return 0, ErrWorkScope
	}
	return w.Buffer.Write(p)
}

// Don't accidentally use bytes.Buffer.ReadFrom (would bypass Write's bound).
type boundedGitWriter struct{ w *limitedOut }

func (b boundedGitWriter) Write(p []byte) (int, error) { return b.w.Write(p) }
func checkpointGit(ctx context.Context, git, dir string, limit int, args ...string) ([]byte, error) {
	c := exec.CommandContext(ctx, git, append([]string{"--no-pager", "--no-replace-objects", "--literal-pathspecs", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-C", dir}, args...)...)
	c.Env = []string{"LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}
	if v := os.Getenv("SystemRoot"); v != "" {
		c.Env = append(c.Env, "SystemRoot="+v)
	}
	w := limitedOut{cap: limit}
	c.Stdout = boundedGitWriter{&w}
	c.WaitDelay = 250 * time.Millisecond
	if e := c.Run(); e != nil {
		return nil, ErrWorkScope
	}
	return w.Bytes(), nil
}
func workName(s string) bool {
	if len(s) > 512 || !utf8.ValidString(s) || strings.Contains(s, "\\") || strings.Contains(s, ":") || !filepath.IsLocal(filepath.FromSlash(s)) || filepath.ToSlash(filepath.Clean(filepath.FromSlash(s))) != s || handoff.ContainsSecret(s) || strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) >= 0 {
		return false
	}
	for _, c := range strings.Split(strings.ToLower(s), "/") {
		if c == "." || c == ".." || c == ".git" || c == ".ssh" || c == ".aws" || c == ".gnupg" || strings.HasPrefix(c, ".env") || strings.Contains(c, "credential") || strings.HasPrefix(c, "id_rsa") || strings.HasPrefix(c, "id_ed25519") {
			return false
		}
	}
	for _, suffix := range []string{".pem", ".key", ".p12", ".pfx", ".kdbx", ".sqlite", ".sqlite3", ".db"} {
		if strings.HasSuffix(strings.ToLower(s), suffix) {
			return false
		}
	}
	return true
}

type gitObject struct{ Mode, ID string }
type fileWitness struct {
	Path        string
	Head, Index gitObject
	WorkingSHA  string
	Executable  bool
}

func zeroRows(b []byte) ([]string, error) {
	if len(b) == 0 {
		return nil, nil
	}
	if b[len(b)-1] != 0 {
		return nil, ErrWorkScope
	}
	v := strings.Split(string(b[:len(b)-1]), "\x00")
	if len(v) > maxWorkPaths {
		return nil, ErrWorkScope
	}
	return v, nil
}
func gitOID(s string, n int) bool {
	if n != 40 && n != 64 || len(s) != n {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
func parseTree(b []byte, index bool, n int) (map[string]gitObject, error) {
	rows, e := zeroRows(b)
	if e != nil {
		return nil, e
	}
	out := map[string]gitObject{}
	for _, r := range rows {
		meta, path, ok := strings.Cut(r, "\t")
		v := strings.Fields(meta)
		if !ok || !workName(path) || len(v) != 3 || v[0] != "100644" && v[0] != "100755" || out[path].Mode != "" {
			return nil, ErrWorkScope
		}
		oid := v[2]
		if index {
			if v[2] != "0" {
				return nil, ErrWorkScope
			}
			oid = v[1]
		} else if v[1] != "blob" {
			return nil, ErrWorkScope
		}
		if !gitOID(oid, n) {
			return nil, ErrWorkScope
		}
		out[path] = gitObject{v[0], oid}
	}
	return out, nil
}
func diskFile(root *os.Root, path string, remain *int64, oidLen int) (fp, oid string, x bool, err error) {
	rel := filepath.FromSlash(path)
	s, e := root.Lstat(rel)
	if errors.Is(e, os.ErrNotExist) {
		return "", "", false, nil
	}
	if e != nil || !s.Mode().IsRegular() || s.Size() > maxFileBytes || s.Size() > *remain {
		return "", "", false, ErrWorkScope
	}
	for p := filepath.Dir(rel); p != "."; p = filepath.Dir(p) {
		pi, e := root.Lstat(p)
		if e != nil || !pi.IsDir() {
			return "", "", false, ErrWorkScope
		}
	}
	f, e := root.Open(rel)
	if e != nil {
		return "", "", false, ErrWorkScope
	}
	defer f.Close()
	before, e := f.Stat()
	if e != nil || !os.SameFile(s, before) || s.Size() != before.Size() {
		return "", "", false, ErrWorkScope
	}
	var obj stdhash.Hash = sha1.New()
	if oidLen == 64 {
		obj = sha256.New()
	}
	fmt.Fprintf(obj, "blob %d\x00", before.Size())
	raw := sha256.New()
	n, e := io.Copy(io.MultiWriter(obj, raw), io.LimitReader(f, before.Size()+1))
	after, e2 := f.Stat()
	named, e3 := root.Lstat(rel)
	if e != nil || e2 != nil || e3 != nil || n != before.Size() || !os.SameFile(before, named) || before.Mode() != named.Mode() || n != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return "", "", false, ErrWorkScope
	}
	*remain -= n
	return hex.EncodeToString(raw.Sum(nil)), hex.EncodeToString(obj.Sum(nil)), before.Mode().Perm()&0100 != 0, nil
}
func captureGit(ctx context.Context, git, dir string) (WorkGit, error) {
	var z WorkGit
	if !filepath.IsAbs(git) || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || strings.HasPrefix(dir, "//") || strings.HasPrefix(dir, "\u005c\u005c") {
		return z, ErrWorkScope
	}
	resolved, e := filepath.EvalSymlinks(dir)
	if e != nil || resolved != dir {
		return z, ErrWorkScope
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	wt, e := dispatchqueue.InspectGit(ctx, git, dir)
	if e != nil {
		return z, ErrWorkScope
	}
	key, e := wt.RootCheckpointID()
	if e != nil {
		return z, ErrWorkScope
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return z, ErrWorkScope
	}
	defer root.Close()
	run := func(limit int, args ...string) ([]byte, error) { return checkpointGit(ctx, git, dir, limit, args...) }
	refs := func() (string, string, error) {
		b, e := run(128, "rev-parse", "--verify", "HEAD^{commit}")
		if e != nil {
			return "", "", e
		}
		h := strings.TrimSpace(string(b))
		if !gitOID(h, len(h)) {
			return "", "", ErrWorkScope
		}
		// --symbolic-full-name HEAD prints literal HEAD for a detached checkout.
		b, e = run(512, "rev-parse", "--symbolic-full-name", "HEAD")
		if e != nil {
			return "", "", e
		}
		branch := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
		if branch != "HEAD" && (!strings.HasPrefix(branch, "refs/heads/") || !workName(branch)) {
			return "", "", ErrWorkScope
		}
		return h, branch, nil
	}
	head, branch, e := refs()
	if e != nil {
		return z, e
	}
	tree, e := run(1<<20, "ls-tree", "-r", "-z", head)
	if e != nil {
		return z, e
	}
	index := func() ([]byte, error) { return run(1<<20, "ls-files", "--stage", "-z") }
	untracked := func() ([]byte, error) { return run(512<<10, "ls-files", "--others", "--exclude-standard", "-z") }
	ib, e := index()
	if e != nil {
		return z, e
	}
	other, e := untracked()
	if e != nil {
		return z, e
	}
	H, e := parseTree(tree, false, len(head))
	if e != nil {
		return z, e
	}
	I, e := parseTree(ib, true, len(head))
	if e != nil {
		return z, e
	}
	names := map[string]bool{}
	for n := range H {
		names[n] = true
	}
	for n := range I {
		names[n] = true
	}
	rows, e := zeroRows(other)
	if e != nil {
		return z, e
	}
	for _, n := range rows {
		if !workName(n) {
			return z, ErrWorkScope
		}
		names[n] = true
	}
	if len(names) > maxWorkPaths {
		return z, ErrWorkScope
	}
	paths := make([]string, 0, len(names))
	for p := range names {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	all := make([]fileWitness, 0, len(paths))
	changes := []WorkChange{}
	remain := int64(maxWorkBytes)
	for _, p := range paths {
		if ctx.Err() != nil {
			return z, ErrWorkScope
		}
		h, i := H[p], I[p]
		fp, oid, x, e := diskFile(root, p, &remain, len(head))
		if e != nil {
			return z, e
		}
		idx, disk := "unchanged", "unchanged"
		if h != i {
			switch {
			case h.ID == "":
				idx = "added"
			case i.ID == "":
				idx = "deleted"
			default:
				idx = "modified"
			}
		}
		switch {
		case i.ID == "" && fp != "":
			disk = "untracked"
		case i.ID != "" && fp == "":
			disk = "deleted"
		case i.ID != "" && (i.ID != oid || runtime.GOOS != "windows" && (i.Mode == "100755") != x):
			disk = "modified"
		}
		if idx != "unchanged" || disk != "unchanged" {
			changes = append(changes, WorkChange{p, idx, disk})
			if len(changes) > 128 {
				return z, ErrWorkScope
			}
		}
		all = append(all, fileWitness{p, h, i, fp, x})
	}
	h2, b2, e := refs()
	if e != nil || h2 != head || b2 != branch {
		return z, ErrWorkChanged
	}
	i2, e := index()
	if e != nil || !bytes.Equal(i2, ib) {
		return z, ErrWorkChanged
	}
	u2, e := untracked()
	if e != nil || !bytes.Equal(u2, other) {
		return z, ErrWorkChanged
	}
	key2, e := wt.RootCheckpointID()
	if e != nil || key2 != key {
		return z, ErrWorkChanged
	}
	return WorkGit{key, branch, head, hash(all), changes}, nil
}
