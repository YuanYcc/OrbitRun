package main

import (
	"bufio"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

// freshSetup() - choices 1 (Synthetic), 2 (Z.ai), 3 (Multiple)

func TestFreshSetup_SyntheticOnly(t *testing.T) {
	input := strings.Join([]string{
		"1",            // Synthetic only
		"syn_abc12345", // valid key
		"admin",        // admin user
		"mypassword",   // password
		"9211",         // port
		"60",           // interval
	}, "\n") + "\n"

	reader := bufio.NewReader(strings.NewReader(input))
	cfg, err := freshSetup(reader)
	if err != nil {
		t.Fatalf("freshSetup choice 1 error: %v", err)
	}
	if cfg.syntheticKey != "syn_abc12345" {
		t.Fatalf("expected synthetic key 'syn_abc12345', got %q", cfg.syntheticKey)
	}
	if cfg.zaiKey != "" {
		t.Fatalf("expected empty zai key, got %q", cfg.zaiKey)
	}
	if cfg.adminUser != "admin" {
		t.Fatalf("expected admin user 'admin', got %q", cfg.adminUser)
	}
	if cfg.port != 9211 {
		t.Fatalf("expected port 9211, got %d", cfg.port)
	}
}

func TestFreshSetup_ZaiOnly(t *testing.T) {
	input := strings.Join([]string{
		"2",          // Z.ai only
		"zai-secret", // zai key
		"y",          // use default URL
		"",           // default admin user
		"",           // auto-generate password
		"9211",       // port
		"60",         // interval
	}, "\n") + "\n"

	reader := bufio.NewReader(strings.NewReader(input))
	cfg, err := freshSetup(reader)
	if err != nil {
		t.Fatalf("freshSetup choice 2 error: %v", err)
	}
	if cfg.zaiKey != "zai-secret" {
		t.Fatalf("expected zai key 'zai-secret', got %q", cfg.zaiKey)
	}
	if cfg.zaiBaseURL != "https://api.z.ai/api" {
		t.Fatalf("expected default zai URL, got %q", cfg.zaiBaseURL)
	}
	if cfg.syntheticKey != "" {
		t.Fatalf("expected empty synthetic key, got %q", cfg.syntheticKey)
	}
	if cfg.adminPass == "" {
		t.Fatal("expected auto-generated password")
	}
}

func TestFreshSetup_AllProviders(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	// Disable keychain tools so no auto-detect occurs for anthropic/codex
	t.Setenv("PATH", "")

	input := strings.Join([]string{
		"16",           // All providers
		"syn_abc12345", // synthetic key
		"zai-key",      // zai key
		"y",            // use default zai URL
		"",             // anthropic: skip auto-detect prompt (none found), manual entry
		"anth-token",   // anthropic manual token
		"",             // codex: no auto-detect, manual entry
		"codex-token",  // codex manual token
		"n",            // opencode: not detected, skip
		"n",            // grok: not detected, skip
		"ollama-key",   // ollama cloud API key
		"",             // muse: no key, auto-detect later
		"n",            // muse: do not enable without credentials
		"",             // commandcode: no key, auto-detect later
		"n",            // commandcode: do not enable without credentials
		"zenmux-key",   // zenmux Management API Key
		"",             // opencode go: skip
		"",             // alibaba cookies file: none, configure from the dashboard
		"",             // alibaba region: default
		"1",            // antigravity source: both
		"",             // admin user (default)
		"",             // auto-generate password
		"9211",         // port
		"60",           // interval
	}, "\n") + "\n"

	reader := bufio.NewReader(strings.NewReader(input))
	cfg, err := freshSetup(reader)
	if err != nil {
		t.Fatalf("freshSetup all providers error: %v", err)
	}
	if cfg.syntheticKey == "" {
		t.Fatal("expected synthetic key to be set")
	}
	if cfg.zaiKey == "" {
		t.Fatal("expected zai key to be set")
	}
	if !cfg.antigravityEnabled {
		t.Fatal("expected antigravity enabled for 'all'")
	}
	if !cfg.geminiEnabled {
		t.Fatal("expected gemini enabled for 'all'")
	}
	if cfg.ollamaKey == "" {
		t.Fatal("expected ollama key to be set for 'all'")
	}
}

func TestFreshSetup_MultipleProviders_Choice6(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	// Disable keychain tools so no auto-detect occurs
	t.Setenv("PATH", "")

	input := strings.Join([]string{
		"15",           // Multiple
		"y",            // add synthetic
		"syn_abc12345", // synthetic key
		"n",            // skip zai
		"n",            // skip anthropic
		"n",            // skip codex
		"n",            // skip opencode
		"y",            // add antigravity
		"n",            // skip gemini
		"n",            // skip grok
		"n",            // skip ollama
		"n",            // skip muse
		"n",            // skip commandcode
		"n",            // skip zenmux
		"n",            // skip opencode go
		"n",            // skip alibaba
		"1",            // antigravity source: both
		"",             // admin user (default)
		"",             // auto-generate password
		"9211",         // port
		"60",           // interval
	}, "\n") + "\n"

	reader := bufio.NewReader(strings.NewReader(input))
	cfg, err := freshSetup(reader)
	if err != nil {
		t.Fatalf("freshSetup multiple error: %v", err)
	}
	if cfg.syntheticKey == "" {
		t.Fatal("expected synthetic key")
	}
	if !cfg.antigravityEnabled {
		t.Fatal("expected antigravity enabled")
	}
	if cfg.zaiKey != "" {
		t.Fatalf("expected empty zai key, got %q", cfg.zaiKey)
	}
}

func TestFreshSetup_AnthropicOnly(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	// Disable keychain tools and PATH so no auto-detect occurs
	t.Setenv("PATH", "")

	// No credentials file -> fallback to manual entry
	input := strings.Join([]string{
		"3",        // Anthropic only
		"anth-tok", // manual anthropic token
		"",         // admin user (default)
		"testpass", // password
		"9211",     // port
		"60",       // interval
	}, "\n") + "\n"

	reader := bufio.NewReader(strings.NewReader(input))
	cfg, err := freshSetup(reader)
	if err != nil {
		t.Fatalf("freshSetup choice 3 error: %v", err)
	}
	if cfg.anthropicToken == "" {
		t.Fatal("expected anthropic token to be set")
	}
}

func TestFreshSetup_CodexOnly(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))

	// No codex auth file -> fallback to manual entry
	input := strings.Join([]string{
		"4",           // Codex only
		"codex-token", // manual codex token
		"",            // admin user (default)
		"",            // auto-generate password
		"9211",        // port
		"60",          // interval
	}, "\n") + "\n"

	reader := bufio.NewReader(strings.NewReader(input))
	cfg, err := freshSetup(reader)
	if err != nil {
		t.Fatalf("freshSetup choice 4 error: %v", err)
	}
	if cfg.codexToken == "" {
		t.Fatal("expected codex token to be set")
	}
}

// freshSetup() error path - no providers selected

func TestFreshSetup_NoProviderSelected_ReturnsError(t *testing.T) {
	// Provide choice 7 (Multiple), answer "n" to everything.
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	// Disable keychain tools so no auto-detect occurs
	t.Setenv("PATH", "")

	input := strings.Join([]string{
		"8", // Multiple
		"n", // skip synthetic
		"n", // skip zai
		"n", // skip anthropic
		"n", // skip codex
		"n", // skip opencode
		"n", // skip antigravity
		"n", // skip gemini
	}, "\n") + "\n"

	reader := bufio.NewReader(strings.NewReader(input))
	_, err := freshSetup(reader)
	if err == nil {
		t.Fatal("expected error when no providers selected")
	}
	if !strings.Contains(err.Error(), "at least one provider is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFreshSetup_AntigravityOnlySafeBranch(t *testing.T) {
	input := strings.Join([]string{
		"6",     // antigravity only
		"1",     // antigravity source: both
		"",      // default admin user
		"",      // auto-generate password
		"70000", // invalid port
		"9211",  // valid port
		"9",     // invalid interval
		"60",    // valid interval
	}, "\n") + "\n"

	reader := bufio.NewReader(strings.NewReader(input))
	cfg, err := freshSetup(reader)
	if err != nil {
		t.Fatalf("freshSetup returned error: %v", err)
	}
	if !cfg.antigravityEnabled {
		t.Fatal("expected antigravity enabled")
	}
	if cfg.adminUser != "admin" {
		t.Fatalf("expected default admin user, got %q", cfg.adminUser)
	}
	if cfg.adminPass == "" {
		t.Fatal("expected generated password")
	}
	if cfg.port != 9211 || cfg.pollInterval != 60 {
		t.Fatalf("unexpected optional settings: port=%d interval=%d", cfg.port, cfg.pollInterval)
	}
}
