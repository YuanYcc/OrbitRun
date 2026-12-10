// SPDX-License-Identifier: AGPL-3.0-only

// Package dispatchadapter constructs and reads narrow, read-only native CLI contracts.
// It has no process launcher, credential access, permissions store, network transport,
// implicit retries, or automatic promotion of transcript text to authorized events.
package dispatchadapter

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Platform string

const (
	Codex  Platform = "codex"
	Claude Platform = "claude-code"
)

type Mode string

const (
	New     Mode = "new"
	Resume  Mode = "resume"
	Handoff Mode = "reviewed-handoff"
)

var (
	ErrScope       = errors.New("native adapter: permission or scope mismatch")
	ErrInput       = errors.New("native adapter: invalid request")
	ErrUnavailable = errors.New("native adapter: exact native binding unavailable")
)
var stable = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,127}$`)
var uuid = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

func validSessionID(s string) bool {
	return uuid.MatchString(s) && s != "00000000-0000-0000-0000-000000000000"
}
func knownPlatform(s Platform) bool { return s == Codex || s == Claude }
func knownModel(s string) bool {
	if !stable.MatchString(s) || !strings.ContainsAny(s, "0123456789") {
		return false
	}
	for _, part := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune("-_.:", r) }) {
		if part == "latest" || part == "auto" || part == "default" || part == "inherit" {
			return false
		}
	}
	return true
}

type Target struct {
	Platform                  Platform
	Account, Model, Workspace string
}
type Session struct {
	Target Target
	ID     string
}

// Binding is a trusted, installed, per-account adapter profile. Executable and workspace must
// be canonical absolute paths. The bridge, not a browser/request payload, supplies Bindings.
type Binding struct {
	ID                             string
	Platform                       Platform
	Account, Workspace, Executable string
	ExactModels                    []string
	// ClosedSessions must originate in trusted local state; never discover via "last", titles,
	// user-supplied transcript files, or unrelated active sessions.
	ClosedSessions []Session
}

// Request.Text is stdin-only; never serialize Request/Invocation wholesale into a log.
type Request struct {
	RunID, BindingID, GrantID string
	Target                    Target
	Mode                      Mode
	Prior                     Session // re-open this acknowledged native session under the identical target
	Source                    Session // provenance only when handing a reviewed summary to a fresh session
	ReviewID                  string
	Text                      string
}

// Grant is looked up in the caller's durable, revocable consent ledger, not manufactured
// from the request. Digest commits to all fields, including the exact reviewed input.
// A trusted broker must atomically reserve RunID, check revocation and bind the account
// environment before any launch (and prevent execution of a reused grant).
type ReviewedExport struct {
	ID, CheckpointID, TextDigest string
	Source                       Session
	Destination                  Target
}

// TextDigest pins the exact redacted bytes approved to cross an agent boundary.
func TextDigest(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}

type Grant struct {
	ID, RunID, Digest string
	ExpiresAt         time.Time
	Export            *ReviewedExport // authoritative export registry record; required only for summaries
}

func Commitment(r Request) string {
	j, _ := json.Marshal(r)
	h := sha256.Sum256(append([]byte("orbitrun:native-readonly:v1\x00"), j...))
	return hex.EncodeToString(h[:])
}

type Invocation struct {
	Program, Dir string
	Args         []string
	Stdin        string
}
type Plan struct {
	run, grant, binding string
	target              Target
	mode                Mode
	prior               Session
	invoke              Invocation
}

// MessageID is an RFC 9562 UUIDv8 bound to the authorized invocation. It gives
// streaming Claude results an exact input correlation; it is not a native session ID.
func (p Plan) MessageID() string {
	raw, _ := json.Marshal([]string{"orbitrun:input-uuid:v1", p.binding, p.grant, p.run})
	h := sha256.Sum256(raw)
	h[6] = h[6]&0x0f | 0x80
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[:4], h[4:6], h[6:8], h[8:10], h[10:16])
}
func (p Plan) Invocation() Invocation { v := p.invoke; v.Args = slices.Clone(v.Args); return v }
func (p Plan) RunID() string          { return p.run }
func (p Plan) Target() Target         { return p.target }
func canonical(p string, dir bool) bool {
	if strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") || !filepath.IsAbs(p) || p != filepath.Clean(p) || len(p) > 4096 || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return false
	}
	c, e := filepath.EvalSymlinks(p)
	if e != nil || c != p {
		return false
	}
	s, e := os.Stat(p)
	return e == nil && (dir || runtime.GOOS == "windows" || s.Mode()&0111 != 0) && ((dir && s.IsDir() && filepath.Dir(p) != p) || (!dir && s.Mode().IsRegular()))
}
func validTarget(t Target) bool {
	return knownPlatform(t.Platform) && stable.MatchString(t.Account) && knownModel(t.Model) && canonical(t.Workspace, true)
}
func Prepare(b Binding, g Grant, r Request, now time.Time) (Plan, error) {
	if b.Workspace == "" || r.Target.Workspace != b.Workspace {
		return Plan{}, ErrScope
	}
	if !stable.MatchString(r.RunID) || !stable.MatchString(r.BindingID) || !validTarget(r.Target) || len(r.Text) == 0 || len(r.Text) > 32768 || strings.TrimSpace(r.Text) == "" || !utf8.ValidString(r.Text) || strings.IndexFunc(r.Text, func(c rune) bool { return unicode.IsControl(c) && c != '\n' && c != '\r' && c != '\t' }) >= 0 {
		return Plan{}, ErrInput
	}
	if !stable.MatchString(g.ID) || g.ID != r.GrantID || g.RunID != r.RunID || g.Digest != Commitment(r) || now.IsZero() || !now.Before(g.ExpiresAt) {
		return Plan{}, ErrScope
	}
	if g.Export != nil && r.Mode != Handoff {
		return Plan{}, ErrScope
	}
	if rel, e := filepath.Rel(b.Workspace, b.Executable); e == nil && filepath.IsLocal(rel) {
		return Plan{}, ErrUnavailable
	}
	if b.ID != r.BindingID || b.Account != r.Target.Account || b.Platform != r.Target.Platform || b.Workspace != r.Target.Workspace || !slices.Contains(b.ExactModels, r.Target.Model) || !canonical(b.Executable, false) {
		return Plan{}, ErrUnavailable
	}
	base := strings.ToLower(filepath.Base(b.Executable))
	expected := "codex"
	if b.Platform == Claude {
		expected = "claude"
	}
	if base != expected && base != expected+".exe" {
		return Plan{}, ErrUnavailable
	}
	empty := Session{}
	switch r.Mode {
	case New:
		if r.Prior != empty || r.Source != empty || r.ReviewID != "" {
			return Plan{}, ErrScope
		}
	case Resume:
		if !validSessionID(r.Prior.ID) || r.Prior.Target != r.Target || !slices.Contains(b.ClosedSessions, r.Prior) || r.Source != empty || r.ReviewID != "" {
			return Plan{}, ErrScope
		}
	case Handoff:
		ev := g.Export
		if ev == nil || ev.ID != r.ReviewID || ev.Source != r.Source || ev.Destination != r.Target || !stable.MatchString(ev.CheckpointID) || ev.TextDigest != TextDigest(r.Text) {
			return Plan{}, ErrScope
		}
		if r.Prior != empty || !(knownPlatform(r.Source.Target.Platform) && stable.MatchString(r.Source.Target.Account) && knownModel(r.Source.Target.Model) && r.Source.Target.Workspace != "" && len(r.Source.Target.Workspace) <= 4096 && strings.IndexFunc(r.Source.Target.Workspace, unicode.IsControl) < 0) || !validSessionID(r.Source.ID) || !stable.MatchString(r.ReviewID) || r.Source.Target == r.Target {
			return Plan{}, ErrScope
		}
	default:
		return Plan{}, ErrInput
	}
	plan := Plan{run: r.RunID, grant: g.ID, binding: b.ID, target: r.Target, mode: r.Mode, prior: r.Prior}
	v := Invocation{Program: b.Executable, Dir: b.Workspace, Stdin: r.Text}
	if b.Platform == Codex {
		v.Args = []string{"--ask-for-approval", "never", "exec", "--json", "--sandbox", "read-only", "--model", r.Target.Model, "-C", b.Workspace}
		if r.Mode == Resume {
			v.Args = append(v.Args, "resume", r.Prior.ID)
		}
		v.Args = append(v.Args, "-")
	} else {
		session := "default"
		if r.Mode == Resume {
			session = r.Prior.ID
		}
		msg := map[string]any{"type": "user", "uuid": plan.MessageID(), "parent_tool_use_id": nil, "session_id": session, "message": map[string]string{"role": "user", "content": r.Text}}
		encoded, _ := json.Marshal(msg)
		v.Stdin = string(encoded) + "\n"
		v.Args = []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--model", r.Target.Model, "--permission-mode", "default", "--restricted", "--tools", "", "--strict-mcp-config", "--disallowedTools", "mcp__*", "--max-turns", "1"}
		if r.Mode == Resume {
			v.Args = append(v.Args, "--resume", r.Prior.ID)
		}
	}
	plan.invoke = v
	return plan, nil
}
