// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/continuation"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

func TestRelayCLIShortcutsDoNotTouchState(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"--help"}, {"example", "--fixture"},
	} {
		var out bytes.Buffer
		if err := relayCommand(context.Background(), args, &out); err != nil {
			t.Fatal(err)
		}
		if out.Len() == 0 {
			t.Fatal("missing output")
		}
	}
	for _, args := range [][]string{
		{"example"}, {"example", "--fixture", "--state-dir", dir}, {"run", "--id", "a"},
		{"draft", "--state-dir", dir}, {"run", "--state-dir", dir, "--id", "a", "--id", "b"},
		{"approve", "--state-dir", dir, "--id", "a", "--role", "both", "--digest", strings.Repeat("a", 64)},
		{"allow-auto-api", "--state-dir", dir, "--id", "a", "--digest", "wrong"},
		{"render", "--state-dir", dir, "--id", "a", "--format", "html"},
		{"run", "--state-dir", dir, "--id", "bad;cmd"}, {"dry-run", "--state-dir", dir, "--id", "a"},
	} {
		var out bytes.Buffer
		if err := relayCommand(context.Background(), args, &out); err == nil {
			t.Fatalf("accepted invalid options %q", args)
		}
		if out.Len() != 0 {
			t.Fatalf("invalid command wrote a result: %q", out.String())
		}
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 0 {
		t.Fatalf("shortcut wrote files: %v %v", entries, e)
	}
}

func TestRelayCLIRejectsAmbiguousJSONBeforeOpeningAnyDB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "input.json")
	type name struct {
		Label string `json:"label"`
	}
	for _, raw := range []string{`{"label":"a","Label":"b"}`, `{"label":"a"}{"label":"b"}`, `{"other":"x"}`, "{}", strings.Repeat(" ", relayInputLimit+1)} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		var dst name
		err := relayReadJSON(path, &dst)
		if raw == "{}" {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err == nil {
			t.Fatalf("accepted invalid JSON: %.80q", raw)
		}
	}
	if err := os.WriteFile(path, []byte(`{"label":"accepted"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var dst name
	if err := relayReadJSON(path, &dst); err != nil || dst.Label != "accepted" {
		t.Fatal(dst, err)
	}
	if err := relayReadJSON("https://invalid.example/spec.json", &dst); err == nil {
		t.Fatal("remote file accepted")
	}
	link := filepath.Join(dir, "ln.json")
	if os.Symlink(path, link) == nil && relayReadJSON(link, &dst) == nil {
		t.Fatal("symlink accepted")
	}
}

func TestRelayCLIRefusesUnprivateStateAndSidecars(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test needs POSIX ownership and mode changes; Windows ACL test requires Windows provisioned account")
	}
	dir := t.TempDir()
	// On macOS, the default temp dir can contain a system-owned retained alias.
	abs, e := filepath.EvalSymlinks(dir)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chmod(abs, 0755); e != nil {
		t.Fatal(e)
	}
	if root, _, e := relayOpenStateDir(abs); e == nil {
		root.Close()
		t.Fatal("group/world-visible directory accepted")
	}
	if e = os.Chmod(abs, 0700); e != nil {
		t.Fatal(e)
	}
	root, path, e := relayOpenStateDir(abs)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	untrusted := filepath.Join(abs, "other")
	if e = os.WriteFile(untrusted, []byte("not a database"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(untrusted, filepath.Join(abs, "relay.sqlite3-wal")); e == nil {
		if db, e := relayOpenDB(context.Background(), root, path, "relay.sqlite3", true); e == nil {
			db.Close()
			t.Fatal("symlinked WAL accepted")
		}
		if e = os.Remove(filepath.Join(abs, "relay.sqlite3-wal")); e != nil {
			t.Fatal(e)
		}
	}
	if e = os.Link(untrusted, filepath.Join(abs, "relay.sqlite3")); e == nil {
		if db, e := relayOpenDB(context.Background(), root, path, "relay.sqlite3", true); e == nil {
			db.Close()
			t.Fatal("hardlinked database accepted")
		}
	}
}

func TestRelayCLIExampleIsStrictlyJSON(t *testing.T) {
	var out bytes.Buffer
	if e := relayCommand(context.Background(), []string{"example", "--fixture"}, &out); e != nil {
		t.Fatal(e)
	}
	var v map[string]json.RawMessage
	if e := json.Unmarshal(out.Bytes(), &v); e != nil || len(v) == 0 {
		t.Fatal(e)
	}
}

func TestRelayCLIWatchRepeatsOnlyKnownRunningStates(t *testing.T) {
	for _, c := range []struct {
		name, phase string
		err         error
		expected    int
	}{
		{"known-running", "running", nil, 2},
		{"uncertain-stops", "running", continuation.ErrUncertain, 1},
		{"paused-stops", "paused", nil, 1},
		{"conflict-stops", "running", continuation.ErrConflict, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			attempts := 0
			got, err := relayWatch(context.Background(), "abc", func(ctx context.Context, id string) (continuation.View, error) {
				attempts++
				if attempts == 1 {
					return continuation.View{ID: id, Phase: c.phase}, c.err
				}
				return continuation.View{ID: id, Phase: "completed"}, nil
			}, time.Second, time.Millisecond)
			if err != c.err || attempts != c.expected || got.ID != "abc" {
				t.Fatal(got, err, attempts)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	got, err := relayWatch(ctx, "abc", func(_ context.Context, id string) (continuation.View, error) {
		attempts++
		cancel()
		return continuation.View{ID: id, Phase: "running"}, nil
	}, time.Second, time.Hour)
	if !errors.Is(err, context.Canceled) || attempts != 1 || got.Phase != "running" {
		t.Fatal(got, err, attempts)
	}
}

func TestRelayCLIExportsExactReimportableEnvelope(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a provisioned private Windows relay DACL")
	}
	dir, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	cli := func(command string, opts ...string) []byte {
		t.Helper()
		args := append([]string{command, "--state-dir", dir, "--fixture"}, opts...)
		var b bytes.Buffer
		if err := relayCommand(ctx, args, &b); err != nil {
			t.Fatalf("%s: %v\n%s", command, err, b.Bytes())
		}
		return b.Bytes()
	}
	draft := filepath.Join(dir, "spec.json")
	b, e := json.Marshal(continuation.Example(time.Now()))
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(draft, b, 0600); e != nil {
		t.Fatal(e)
	}
	var v continuation.View
	if e = json.Unmarshal(cli("draft", "--file", draft), &v); e != nil {
		t.Fatal(e)
	}
	cli("approve", "--id", v.ID, "--role", "source", "--digest", v.SourceApproval)
	cli("approve", "--id", v.ID, "--role", "destination", "--digest", v.DestinationApproval)
	cli("allow-auto-api", "--id", v.ID, "--digest", v.APIPermission)
	if e = json.Unmarshal(cli("run", "--id", v.ID), &v); e != nil || v.Phase != "completed" {
		t.Fatal(v.Phase, e)
	}
	env, e := continuation.ExtractEnvelope(cli("render", "--id", v.ID, "--format", "json"))
	if e != nil || env.SHA256 != v.CheckpointDigest {
		t.Fatal("unmodified CLI JSON stdout cannot be reimported", e)
	}
	if _, e := handoff.ReadManual(cli("render", "--id", v.ID, "--format", "markdown")); e != nil {
		t.Fatal("unmodified Markdown stdout cannot be reimported", e)
	}
}

func TestRelayCLIEnforcesStoredModeBeforeOpeningAnyBroker(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("separate target ACL acceptance is required")
	}
	dir := testhome.CanonicalTempDir(t)
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	p, e := json.Marshal(continuation.Example(time.Now()))
	if e != nil {
		t.Fatal(e)
	}
	spec := filepath.Join(dir, "reviewed.json")
	if e = os.WriteFile(spec, p, 0600); e != nil {
		t.Fatal(e)
	}
	var buf bytes.Buffer
	run := func(args ...string) error {
		buf.Reset()
		return relayCommand(context.Background(), append(args, "--state-dir", dir), &buf)
	}
	if e = run("draft", "--fixture", "--file", spec); e != nil {
		t.Fatal(e)
	}
	var v continuation.View
	if json.Unmarshal(buf.Bytes(), &v) != nil || v.ID == "" {
		t.Fatal("missing draft")
	}
	if e = run("run", "--fixture", "--id", v.ID); e == nil {
		t.Fatal("unauthorized run accepted")
	}
	if _, e = os.Stat(filepath.Join(dir, "fixture-provider.sqlite3")); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("unapproved initial run opened provider DB")
	}
	// Owner copying a fixture DB to the normal name never converts its mode.
	copied, e := os.ReadFile(filepath.Join(dir, "fixture-relay.sqlite3"))
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "relay.sqlite3"), copied, 0600); e != nil {
		t.Fatal(e)
	}
	if e = run("status", "--id", v.ID); e == nil || !strings.Contains(e.Error(), "stored plan") {
		t.Fatal("fixture disguised as a real plan", e)
	}
}
