// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSupportedAgentsUseRealProviders(t *testing.T) {
	ids := map[string]bool{}
	for _, spec := range Supported() {
		if spec.Provider == "" || ids[spec.ID] {
			t.Fatalf("bad spec %+v", spec)
		}
		ids[spec.ID] = true
	}
	for _, id := range []string{"claude-code", "codex", "antigravity", "gemini", "kimi", "copilot", "grok", "minimax", "cursor"} {
		if !ids[id] {
			t.Fatalf("missing %s", id)
		}
	}
	if ids["deepseek-harness"] {
		t.Fatal("planned harness must stay off the monitor")
	}
}

func TestEvidenceUsesFixturePathAndIgnoresFileContents(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(home, ".claude", ".credentials.json")
	if err := os.WriteFile(secret, []byte(`{"token":"should-not-matter"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := Evidence(Supported()[0], home, func(string) string { return "" }, nil)
	if got != ".claude/.credentials.json" {
		t.Fatalf("evidence %q", got)
	}
}

func TestMonitorDoesNotInventQuota(t *testing.T) {
	rows, err := Monitor(t.TempDir(), func(string) string { return "" }, nil, emptyReader{}, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.RemainingPercent != nil || row.SecondsRemaining != nil {
			t.Fatalf("invented numbers %+v", row)
		}
		if row.Verdict != "unknown" || row.Status != StatusNotDetected {
			t.Fatalf("%s %+v", row.ID, row)
		}
	}
}

func TestMonitorReadsStoredWindow(t *testing.T) {
	now := time.Date(2026, 12, 8, 5, 0, 0, 0, time.UTC)
	reset := now.Add(2 * time.Hour)
	reader := mapReader{"codex": Window{Points: []Point{
		{At: now.Add(-3 * time.Hour), Utilization: 10, ResetsAt: reset, ResetKnown: true},
		{At: now.Add(-2 * time.Hour), Utilization: 20, ResetsAt: reset, ResetKnown: true},
		{At: now.Add(-time.Hour), Utilization: 30, ResetsAt: reset, ResetKnown: true},
		{At: now.Add(-time.Minute), Utilization: 40, ResetsAt: reset, ResetKnown: true},
	}}}
	cost := 5.0
	rows, err := Monitor("", func(string) string { return "" }, nil, reader, &cost, now)
	if err != nil {
		t.Fatal(err)
	}
	var codex Row
	for _, row := range rows {
		if row.ID == "codex" {
			codex = row
		}
	}
	if codex.Status != StatusLive || codex.RemainingPercent == nil || *codex.RemainingPercent != 60 {
		t.Fatalf("%+v", codex)
	}
	if codex.Verdict == "unknown" || codex.Verdict == "" {
		t.Fatalf("verdict %+v", codex)
	}
	if codex.SecondsRemaining == nil || *codex.SecondsRemaining != 7200 {
		t.Fatalf("countdown %+v", codex)
	}
}

type emptyReader struct{}

func (emptyReader) Window(string) (Window, error) { return Window{}, nil }

type mapReader map[string]Window

func (m mapReader) Window(provider string) (Window, error) { return m[provider], nil }
