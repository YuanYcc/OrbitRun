package main

import (
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agent"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

// Factory registration must not poll a provider. Even an empty installation
// needs the factories that can be configured without restarting the daemon.
func TestProviderRuntimeRegistration(t *testing.T) {
	testhome.SetTestHome(t, t.TempDir())
	t.Setenv("GEMINI_ENABLED", "false")
	db, err := store.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	logger := slog.New(slog.DiscardHandler)
	cfg := &config.Config{PollInterval: time.Minute, SessionIdleTimeout: 5 * time.Minute}
	p := newProviderRuntime(cfg, db, logger, nil)
	if got := p.manager.RegisteredProviders(); !slices.Equal(got, []string{"mistral", "opencode", "zenmux"}) {
		t.Fatalf("fresh installation registered %v", got)
	}
	if p.trackers.opencode == nil {
		t.Fatal("cannot enable OpenCode at runtime without its tracker")
	}
	for _, provider := range p.manager.RegisteredProviders() {
		if err := p.manager.Start(provider); err == nil {
			p.manager.StopAll()
			t.Fatalf("%s started without configuration", provider)
		}
	}
}

func TestProviderRuntimeConfiguredDashboard(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("GEMINI_ENABLED", "false")
	db, err := store.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.SetSetting("provider_settings", `{"codex":{"profiles_dir":"profiles"}}`); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		DBPath: home + "/test.db", PollInterval: time.Minute, SessionIdleTimeout: 5 * time.Minute,
		SyntheticAPIKey: "test", ZaiAPIKey: "test", AnthropicToken: "test", AnthropicSource: "api",
		CopilotToken: "test", CodexHasProfiles: true, AntigravityEnabled: true, AntigravityBaseURL: "https://example.invalid",
		MiniMaxAPIKey: "test", AlibabaEnabled: true, OpenRouterAPIKey: "test",
		MoonshotAPIKey: "test", MoonshotBaseURL: "https://example.invalid/",
		DeepSeekAPIKey: "test", DeepSeekBaseURL: "https://example.invalid/",
		CursorToken: "test", GrokToken: "test", KimiToken: "test", OllamaAPIKey: "test",
		MuseEnabled: true, MuseAPIKey: "test", MuseModel: "test", MuseBaseURL: "https://example.invalid",
		CommandCodeAPIKey: "test", CommandCodeBaseURL: "https://example.invalid",
		APIIntegrationsEnabled: true, APIIntegrationsDir: home,
	}
	p := newProviderRuntime(cfg, db, slog.New(slog.DiscardHandler), nil)
	want := []string{
		"alibaba", "anthropic", "antigravity", "api_integrations", "codex", "commandcode", "copilot", "cursor",
		"deepseek", "grok", "kimi", "minimax", "mistral", "moonshot", "muse", "ollama", "opencode", "openrouter",
		"synthetic", "zai", "zenmux",
	}
	if got := p.manager.RegisteredProviders(); !slices.Equal(got, want) {
		t.Fatalf("factories = %v, want %v", got, want)
	}
	previous := agent.GetPollStatusRegistry()
	defer agent.SetPollStatusRegistry(previous)
	h := p.dashboardHandler()
	if h == nil || agent.GetPollStatusRegistry() == nil || agent.GetPollStatusRegistry() == previous {
		t.Fatal("dashboard did not install a fresh poll status registry")
	}
	for _, key := range want {
		if p.manager.IsRunning(key) {
			t.Errorf("%s started before serve", key)
		}
	}
}
