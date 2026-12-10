// SPDX-License-Identifier: AGPL-3.0-only

// Package crossreview exchanges explicitly approved, immutable diff packets;
// reviewers do not receive a checkout, shell, write/merge tool or credentials.
package crossreview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

var (
	ErrPacketReader = errors.New("no trusted local Git packet reader is bound")
	ErrScope        = errors.New("review scope or immutable diff is invalid")
	ErrLimit        = errors.New("review resource limit reached")
	ErrEvidence     = errors.New("review result is not supported by the scoped evidence")
	ErrApproval     = errors.New("explicit approval for this reviewer, round and digest is required")
	ErrConflict     = errors.New("review state changed; reload")
	ErrUnavailable  = errors.New("independent packet-only reviewer or current included quota unavailable")
	ErrUncertain    = errors.New("review may have started; check original run without sending again")
)
var commitID = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)
var digestID = regexp.MustCompile(`^[a-f0-9]{64}$`)
var relpath = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]{0,159}$`)
var hunk = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@(?: .*)?$`)
var credential = regexp.MustCompile(`(?i)(authorization|passwd|password|api[_-]?key|access[_-]?token|client[_-]?secret|bearer|cookie)(?:["' ]*)[=:][\t ]*[^\s,;}]+`)

const maxPacket = 32 << 10

func hash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func cleanText(v string, n int) bool {
	return len(v) <= n && utf8.ValidString(v) && strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) && r != '\t' }) < 0 && !handoff.ContainsSecret(v) && !credential.MatchString(v)
}
func pathOK(v string) bool {
	if !relpath.MatchString(v) || path.Clean(v) != v || strings.Contains(v, "//") {
		return false
	}
	for _, p := range strings.Split(strings.ToLower(v), "/") {
		if p == "" || p[0] == '.' || strings.ContainsAny(p, "~:") || strings.Contains(p, "credential") || strings.Contains(p, "secret") || strings.Contains(p, "private_key") || p == "id_rsa" || p == "id_ed25519" {
			return false
		}
	}
	for _, x := range []string{".pem", ".crt", ".p12", ".pfx", ".key", ".env", ".db", ".sqlite", ".kdbx"} {
		if strings.HasSuffix(strings.ToLower(v), x) {
			return false
		}
	}
	return true
}

type Line struct {
	File   string `json:"file"`
	Side   string `json:"side"`
	Number int    `json:"line"`
	Text   string `json:"text"`
	ID     string `json:"evidence"`
}
type Packet struct {
	Base   string   `json:"base"`
	Head   string   `json:"head"`
	Files  []string `json:"files"`
	Lines  []Line   `json:"lines"`
	Digest string   `json:"digest"`
}

func (p Packet) digest() string {
	return hash([]any{"orbitrun:cross-review:1", p.Base, p.Head, p.Files, p.Lines})
}
func (p Packet) Valid() bool {
	if !commitID.MatchString(p.Base) || !commitID.MatchString(p.Head) || len(p.Base) != len(p.Head) || p.Head == p.Base || len(p.Files) < 1 || len(p.Files) > 8 || len(p.Lines) < 1 || len(p.Lines) > 192 || !slices.IsSorted(p.Files) || len(slices.Compact(slices.Clone(p.Files))) != len(p.Files) {
		return false
	}
	for _, f := range p.Files {
		if !pathOK(f) {
			return false
		}
	}
	n := 0
	seen := map[string]bool{}
	for _, l := range p.Lines {
		if !slices.Contains(p.Files, l.File) || (l.Side != "old" && l.Side != "new") || l.Number < 1 || l.Number > 1<<22 || !cleanText(l.Text, 1024) || l.ID != lineID(l) || seen[l.ID] {
			return false
		}
		seen[l.ID] = true
		n += len(l.Text)
	}
	if n > 12<<10 {
		return false
	}
	b, _ := json.Marshal(p)
	return len(b) <= maxPacket && p.Digest == p.digest()
}
func lineID(l Line) string { return hash([]any{l.File, l.Side, l.Number, l.Text}) }

type limitedBytes struct {
	buf   bytes.Buffer
	limit int
}

func (w *limitedBytes) Write(b []byte) (int, error) {
	if len(b) > w.limit-w.buf.Len() {
		return 0, ErrLimit
	}
	return w.buf.Write(b)
}

// BuildPacket reads two literal, locally available commits, never worktree data,
// untracked files, hooks, external diff tools, textconv, or a lazy remote fetch.
// git and repo must be trusted local host selections, never HTTP-provided paths.
func BuildPacket(ctx context.Context, git, repo, base, head string, files []string) (Packet, error) {
	var z Packet
	if !filepath.IsAbs(git) || !filepath.IsAbs(repo) || !commitID.MatchString(base) || !commitID.MatchString(head) || len(base) != len(head) || base == head || len(files) < 1 || len(files) > 8 {
		return z, ErrScope
	}
	fs := slices.Clone(files)
	slices.Sort(fs)
	if len(slices.Compact(slices.Clone(fs))) != len(fs) {
		return z, ErrScope
	}
	for _, f := range fs {
		if !pathOK(f) {
			return z, ErrScope
		}
	}
	bounded, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	run := func(max int, args ...string) (string, error) {
		c := exec.CommandContext(bounded, git, append([]string{"--no-pager", "--no-replace-objects", "--literal-pathspecs", "-c", "core.fsmonitor=false", "-C", repo}, args...)...)
		c.Env = []string{"LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}
		if v := os.Getenv("SystemRoot"); v != "" {
			c.Env = append(c.Env, "SystemRoot="+v)
		}
		var out limitedBytes
		out.limit = max
		c.Stdout = &out
		c.WaitDelay = 250 * time.Millisecond
		if e := c.Run(); e != nil {
			return "", ErrScope
		}
		return out.buf.String(), nil
	}
	for _, id := range []string{base, head} {
		out, e := run(32, "cat-file", "-t", id)
		if e != nil || out != "commit\n" {
			return z, ErrScope
		}
	}
	p := Packet{Base: base, Head: head, Files: fs}
	for _, f := range fs {
		for _, id := range []string{base, head} {
			v, e := run(1024, "ls-tree", "-l", "-z", id, "--", f)
			if e != nil {
				return z, e
			}
			if v == "" {
				continue
			}
			meta, name, ok := strings.Cut(strings.TrimSuffix(v, "\x00"), "\t")
			fields := strings.Fields(meta)
			if !ok || name != f || len(fields) != 4 || (fields[0] != "100644" && fields[0] != "100755") || fields[1] != "blob" {
				return z, ErrScope
			}
			size, e := strconv.Atoi(fields[3])
			if e != nil || size < 0 || size > 128<<10 {
				return z, ErrLimit
			}
		}
		v, e := run(32<<10, "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-color", "--ignore-submodules=all", "--diff-algorithm=myers", "--unified=0", base, head, "--", f)
		if e != nil {
			return z, e
		}
		lines, e := changed(f, v)
		if e != nil {
			return z, e
		}
		p.Lines = append(p.Lines, lines...)
		if len(p.Lines) > 192 {
			return z, ErrLimit
		}
	}
	p.Digest = p.digest()
	if !p.Valid() {
		return z, ErrScope
	}
	return p, nil
}
func changed(file, raw string) ([]Line, error) {
	if strings.ContainsRune(raw, 0) || !utf8.ValidString(raw) {
		return nil, ErrScope
	}
	var out []Line
	old, next, no, nn := 0, 0, 0, 0
	started := false
	num := func(v string, def int) (int, bool) {
		if v == "" {
			return def, true
		}
		i, e := strconv.Atoi(v)
		return i, e == nil && i >= 0 && i <= 1<<22
	}
	for _, s := range strings.Split(strings.TrimSuffix(raw, "\n"), "\n") {
		if m := hunk.FindStringSubmatch(s); m != nil {
			if no != 0 || nn != 0 {
				return nil, ErrScope
			}
			var ok bool
			old, ok = num(m[1], 0)
			if !ok {
				return nil, ErrScope
			}
			no, ok = num(m[2], 1)
			if !ok {
				return nil, ErrScope
			}
			next, ok = num(m[3], 0)
			if !ok {
				return nil, ErrScope
			}
			nn, ok = num(m[4], 1)
			if !ok {
				return nil, ErrScope
			}
			started = true
			continue
		}
		if s == "\\ No newline at end of file" {
			continue
		}
		if !started {
			if strings.HasPrefix(s, "Binary files ") || strings.HasPrefix(s, "GIT binary patch") {
				return nil, ErrScope
			}
			continue
		}
		if len(s) < 1 {
			return nil, ErrScope
		}
		l := Line{File: file, Text: s[1:]}
		switch s[0] {
		case '-':
			if no < 1 {
				return nil, ErrScope
			}
			l.Side = "old"
			l.Number = old
			old++
			no--
		case '+':
			if nn < 1 {
				return nil, ErrScope
			}
			l.Side = "new"
			l.Number = next
			next++
			nn--
		default:
			return nil, ErrScope
		}
		if !cleanText(l.Text, 1024) {
			return nil, ErrScope
		}
		l.ID = lineID(l)
		out = append(out, l)
	}
	if no != 0 || nn != 0 {
		return nil, fmt.Errorf("%w: truncated hunk", ErrScope)
	}
	return out, nil
}
