// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/continuation"
)

// Each command reopens the actual private ledger. No fixture executable,
// account, model, test execution or permission is needed to capture/check.
func TestRelayLocalCheckpointCLI(t *testing.T) {
	state := t.TempDir()
	if e := os.Chmod(state, 0700); e != nil {
		t.Fatal(e)
	}
	state, e := filepath.EvalSymlinks(state)
	if e != nil {
		t.Fatal(e)
	}
	repo, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	g := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", repo}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		if b, e := c.CombinedOutput(); e != nil {
			t.Fatal(string(b), e)
		}
	}
	g("init", "-q")
	work := filepath.Join(repo, "elapsed.go")
	if e = os.WriteFile(work, []byte("package elapsed\n"), 0600); e != nil {
		t.Fatal(e)
	}
	g("add", ".")
	g("-c", "user.name=Test", "-c", "user.email=test@invalid", "commit", "-qm", "prepare")
	write := func(name string, v any) string {
		t.Helper()
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		p := filepath.Join(state, name)
		if e = os.WriteFile(p, b, 0600); e != nil {
			t.Fatal(e)
		}
		return p
	}
	call := func(args ...string) ([]byte, error) {
		t.Helper()
		var out bytes.Buffer
		e := relayCommand(context.Background(), append(args, "--state-dir", state), &out)
		return out.Bytes(), e
	}
	spec := continuation.Example(time.Now())
	spec.Mode = "provider"
	b, e := call("draft", "--file", write("plan.json", spec))
	var v continuation.View
	if e != nil || json.Unmarshal(b, &v) != nil {
		t.Fatal(string(b), e)
	}
	notes := continuation.WorkNotes{Acceptance: []string{"tests pass"}, CurrentGoal: "handle overlap", Results: []string{}, Pending: []string{}, Tests: []string{}, Issues: []string{}, Decisions: []string{}, Next: "run isolated tests"}
	if e = os.WriteFile(work, []byte("package elapsed\n// first change\n"), 0600); e != nil {
		t.Fatal(e)
	}
	b, e = call("checkpoint-save", "--id", v.ID, "--workspace", repo, "--notes", write("notes.json", notes))
	var saved continuation.WorkSummary
	if e != nil || json.Unmarshal(b, &saved) != nil || saved.ChangedFiles != 1 || saved.Digest == "" || bytes.Contains(b, []byte("elapsed.go")) {
		t.Fatal(string(b), e)
	}
	args := []string{"--id", v.ID, "--workspace", repo, "--digest", saved.Digest}
	b, e = call(append([]string{"checkpoint-check"}, args...)...)
	if e != nil || !bytes.Contains(b, []byte("source_stop_unverified_no_replay")) || bytes.Contains(b, []byte("elapsed.go")) {
		t.Fatal(string(b), e)
	}
	b, e = call(append([]string{"checkpoint-inspect"}, args...)...)
	if e != nil || !bytes.Contains(b, []byte("elapsed.go")) || !bytes.Contains(b, []byte("handle overlap")) {
		t.Fatal(string(b), e)
	}
	if e = os.WriteFile(work, []byte("same status, different bytes\n"), 0600); e != nil {
		t.Fatal(e)
	}
	b, e = call(append([]string{"checkpoint-inspect"}, args...)...)
	if !errors.Is(e, continuation.ErrWorkChanged) || bytes.Contains(b, []byte("handle overlap")) {
		t.Fatal(string(b), e)
	}
}
