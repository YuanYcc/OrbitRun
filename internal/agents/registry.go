// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"os"
	"path/filepath"
)

const (
	// StatusLive is a stored window with a remaining amount.
	StatusLive = "live"
	// StatusHistory is an old sample or one without a future reset.
	StatusHistory = "history"
	// StatusUnavailable means the tracker failed or supplied an invalid sample.
	StatusUnavailable = "unavailable"
	// StatusNoSample means the agent is present and the tracker has no row yet.
	StatusNoSample = "no_sample"
	// StatusNotDetected means no local evidence and no stored quota.
	StatusNotDetected = "not_detected"
)

// Spec is one coding agent whose quota already has a reader in this tree.
// Paths are relative to the home directory and come from this repository's
// existing provider detection. Env names are checked for presence only.
type Spec struct {
	ID       string
	Name     string
	Provider string
	Paths    []string
	Env      []string
	Binary   string
}

// Supported is the user-visible list. Each provider is read by QuotaHistory
// or by a latest-snapshot query in the web handler, except Harness, which
// reports distinct local-usage and optional wallet observations.
func Supported() []Spec {
	return []Spec{
		{ID: "claude-code", Name: "Claude Code", Provider: "anthropic", Paths: []string{".claude/.credentials.json", ".claude.json"}},
		{ID: "codex", Name: "Codex CLI", Provider: "codex", Binary: "codex", Paths: []string{".codex/auth.json", ".local/share/opencode/auth.json"}},
		{ID: "antigravity", Name: "Antigravity", Provider: "antigravity", Binary: "agy"},
		{ID: "gemini", Name: "Gemini CLI", Provider: "gemini", Paths: []string{".gemini/oauth_creds.json"}},
		{ID: "kimi", Name: "Kimi Code", Provider: "kimi", Paths: []string{".kimi-code/credentials/kimi-code.json"}},
		{ID: "copilot", Name: "GitHub Copilot", Provider: "copilot", Env: []string{"COPILOT_TOKEN"}},
		{ID: "grok", Name: "Grok CLI", Provider: "grok", Paths: []string{".grok/auth.json"}},
		{ID: "minimax", Name: "MiniMax", Provider: "minimax", Env: []string{"MINIMAX_API_KEY"}},
		{ID: "cursor", Name: "Cursor", Provider: "cursor"},
		{ID: deepSeekHarnessID, Name: "DeepSeek Harness", Provider: deepSeekHarnessID, Binary: "dsh"},
	}
}

// Evidence reports why an agent counts as present. It does not read file contents.
func Evidence(spec Spec, home string, getenv func(string) string, lookPath func(string) bool) string {
	if spec.ID == deepSeekHarnessID {
		return DetectDSH(home, getenv, lookPath)
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	for _, env := range spec.Env {
		if getenv(env) != "" {
			return "env " + env
		}
	}
	if spec.ID == "codex" {
		if scoped := getenv("CODEX_HOME"); filepath.IsAbs(scoped) && fileExists(filepath.Join(scoped, "auth.json")) {
			return "scoped Codex profile metadata"
		}
	}
	for _, rel := range spec.Paths {
		if home != "" && fileExists(filepath.Join(home, rel)) {
			return rel
		}
	}
	if spec.Binary != "" && lookPath != nil && lookPath(spec.Binary) {
		return "command " + spec.Binary
	}
	return ""
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
