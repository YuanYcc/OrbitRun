package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

// getProviderFromRequest extracts and validates the provider from the request
func (h *Handler) getProviderFromRequest(r *http.Request) (string, error) {
	if h.config == nil {
		return "", fmt.Errorf("configuration not available")
	}

	providers := h.config.AvailableProviders()
	if len(providers) == 0 {
		return "", fmt.Errorf("no providers configured")
	}

	provider := r.URL.Query().Get("provider")
	if provider == "" {
		// Default to first available provider
		return providers[0], nil
	}

	// Normalize provider name
	provider = strings.ToLower(provider)

	// "both" is a virtual provider - allowed when multiple are configured
	if provider == "both" {
		if h.config.HasMultipleProviders() {
			return "both", nil
		}
		return "", fmt.Errorf("'both' requires multiple providers to be configured")
	}

	// Validate provider is available
	if !h.config.HasProvider(provider) {
		return "", fmt.Errorf("provider '%s' is not configured", provider)
	}

	return provider, nil
}

func (h *Handler) providerVisibilitySettings() map[string]interface{} {
	if h.store == nil {
		return map[string]interface{}{}
	}
	visJSON, err := h.store.GetSetting("provider_visibility")
	if err != nil || visJSON == "" {
		return map[string]interface{}{}
	}
	var vis map[string]interface{}
	if err := json.Unmarshal([]byte(visJSON), &vis); err != nil {
		return map[string]interface{}{}
	}
	return vis
}

func (h *Handler) apiIntegrationsVisibilityMap() map[string]bool {
	if h.store == nil {
		return map[string]bool{}
	}
	raw, err := h.store.GetSetting("api_integrations_visibility")
	if err != nil || raw == "" {
		return map[string]bool{}
	}
	var vis map[string]bool
	if err := json.Unmarshal([]byte(raw), &vis); err != nil {
		return map[string]bool{}
	}
	return vis
}

func (h *Handler) apiIntegrationsDashboardVisible() bool {
	vis := h.apiIntegrationsVisibilityMap()
	if dashboard, ok := vis["dashboard"]; ok {
		return dashboard
	}
	return true
}

func (h *Handler) saveAPIIntegrationsVisibility(vis map[string]bool) error {
	if h.store == nil {
		return fmt.Errorf("store not available")
	}
	data, err := json.Marshal(vis)
	if err != nil {
		return err
	}
	if err := h.store.SetSetting("api_integrations_visibility", string(data)); err != nil {
		return err
	}
	// Dashboard visibility gates provider card selection.
	h.invalidateMenubarSnapshot()
	return nil
}

func providerPollingValue(entry interface{}) (bool, bool) {
	switch v := entry.(type) {
	case map[string]interface{}:
		raw, exists := v["polling"]
		if !exists {
			return true, false
		}
		b, ok := raw.(bool)
		return b, ok
	case map[string]bool:
		b, exists := v["polling"]
		return b, exists
	}
	return true, false
}

func providerTelemetryEnabled(visibility map[string]interface{}, providerKey string) bool {
	if visibility == nil {
		return true
	}
	if polling, exists := providerPollingValue(visibility[providerKey]); exists {
		return polling
	}
	return true
}

func codexAccountTelemetryEnabled(visibility map[string]interface{}, accountID int64) bool {
	accountKey := fmt.Sprintf("codex:%d", accountID)
	if polling, exists := providerPollingValue(visibility[accountKey]); exists {
		return polling
	}
	return providerTelemetryEnabled(visibility, "codex")
}

type providerCatalogItem struct {
	Key            string
	Name           string
	Description    string
	AutoDetectable bool
}

func providerCatalog() []providerCatalogItem {
	return []providerCatalogItem{
		{Key: "anthropic", Name: "Anthropic", Description: "Claude Code usage tracking", AutoDetectable: true},
		{Key: "synthetic", Name: "Synthetic", Description: "Synthetic API quota monitoring"},
		{Key: "zai", Name: "Z.ai", Description: "Z.ai API usage tracking"},
		{Key: "copilot", Name: "Copilot", Description: "GitHub Copilot premium request tracking"},
		{Key: "codex", Name: "Codex", Description: "OpenAI Codex usage tracking", AutoDetectable: true},
		{Key: "antigravity", Name: "Antigravity", Description: "Antigravity model usage tracking", AutoDetectable: true},
		{Key: "minimax", Name: "MiniMax", Description: "MiniMax Coding Plan usage tracking"},
		{Key: "openrouter", Name: "OpenRouter", Description: "OpenRouter credits usage tracking"},
		{Key: "moonshot", Name: "Moonshot", Description: "Moonshot Kimi balance tracking"},
		{Key: "deepseek", Name: "DeepSeek", Description: "DeepSeek API balance tracking"},
		{Key: "gemini", Name: "Gemini", Description: "Google Gemini CLI quota tracking", AutoDetectable: true},
		{Key: "cursor", Name: "Cursor", Description: "Cursor usage and quota tracking", AutoDetectable: true},
		{Key: "grok", Name: "Grok", Description: "Grok (xAI) usage tracking", AutoDetectable: true},
		{Key: "kimi", Name: "Kimi Code", Description: "Kimi Code CLI OAuth quota tracking", AutoDetectable: true},
		{Key: "mistral", Name: "Mistral", Description: "Included API, Vibe Code and pay-as-you-go tracking", AutoDetectable: true},
		{Key: "opencode", Name: "OpenCode Go", Description: "OpenCode Go quota tracking", AutoDetectable: false},
		{Key: "ollama", Name: "Ollama Cloud", Description: "Ollama Cloud included usage tracking", AutoDetectable: false},
		{Key: "muse", Name: "Muse", Description: "Meta Muse coding-plan quota tracking", AutoDetectable: true},
		{Key: "commandcode", Name: "Command Code", Description: "Command Code credit and rate-limit tracking", AutoDetectable: true},
		{Key: "zenmux", Name: "Zenmux", Description: "Zenmux subscription quota tracking"},
		{Key: "alibaba", Name: "Alibaba Token Plan", Description: "Alibaba Cloud Model Studio Token Plan usage tracking (browser cookies)"},
	}
}

func (h *Handler) providerVisibilityMap() map[string]map[string]bool {
	if h.store == nil {
		return map[string]map[string]bool{}
	}
	raw, err := h.store.GetSetting("provider_visibility")
	if err != nil || raw == "" {
		return map[string]map[string]bool{}
	}
	var vis map[string]map[string]bool
	if err := json.Unmarshal([]byte(raw), &vis); err != nil {
		return map[string]map[string]bool{}
	}
	return vis
}

// isProviderConfigured reports whether a provider has credentials. The config
// fields are read under a short read lock; any detection (keychain reads, the
// 2s Antigravity probe, the MiniMax store query) runs outside the lock, so a
// slow probe never blocks a settings save.
func (h *Handler) isProviderConfigured(provider string) bool {
	if h.config == nil {
		return false
	}
	h.config.ReadLock()
	configured, needsDetect := h.providerConfiguredFromConfig(provider)
	h.config.ReadUnlock()
	if configured || !needsDetect {
		return configured
	}
	return h.providerConfiguredByDetection(provider)
}

// providerConfiguredFromConfig evaluates the config-only half of the check
// while the caller holds the read lock. needsDetect is true when a false result
// may still be resolved by detection outside the lock.
func (h *Handler) providerConfiguredFromConfig(provider string) (configured, needsDetect bool) {
	switch provider {
	case "anthropic":
		return strings.TrimSpace(h.config.AnthropicToken) != "" || h.config.AnthropicHasAccounts, true
	case "synthetic":
		return strings.TrimSpace(h.config.SyntheticAPIKey) != "", false
	case "zai":
		return strings.TrimSpace(h.config.ZaiAPIKey) != "", false
	case "copilot":
		return strings.TrimSpace(h.config.CopilotToken) != "", false
	case "codex":
		return strings.TrimSpace(h.config.CodexToken) != "", true
	case "antigravity":
		return h.config.AntigravityEnabled, true
	case "minimax":
		return strings.TrimSpace(h.config.MiniMaxAPIKey) != "", true
	case "openrouter":
		return strings.TrimSpace(h.config.OpenRouterAPIKey) != "", false
	case "moonshot":
		return strings.TrimSpace(h.config.MoonshotAPIKey) != "", false
	case "deepseek":
		return strings.TrimSpace(h.config.DeepSeekAPIKey) != "", false
	case "gemini":
		return h.config.GeminiEnabled, false
	case "cursor":
		return strings.TrimSpace(h.config.CursorToken) != "", true
	case "grok":
		return h.config.GrokEnabled || strings.TrimSpace(h.config.GrokToken) != "", true
	case "kimi":
		return strings.TrimSpace(h.config.KimiToken) != "" || h.config.KimiEnabled, true
	case "mistral":
		return h.config.HasProviderLocked("mistral"), false
	case "opencode":
		return h.config.OpenCodeGoConfiguredLocked(), false
	case "ollama":
		return strings.TrimSpace(h.config.OllamaAPIKey) != "", false
	case "muse":
		// MUSE_ENABLED=false is an explicit opt-out and wins over everything,
		// including a key that is present in the environment.
		if h.config.MuseDisabled {
			return false, false
		}
		return h.config.MuseEnabled || strings.TrimSpace(h.config.MuseAPIKey) != "", true
	case "zenmux":
		return !h.config.ZenmuxDisabled && strings.TrimSpace(h.config.ZenmuxManagementAPIKey) != "", false
	case "commandcode":
		// COMMANDCODE_ENABLED=false is an explicit opt-out and wins over
		// everything, including a key that is present in the environment.
		if h.config.CommandCodeDisabled {
			return false, false
		}
		return h.config.CommandCodeEnabled || strings.TrimSpace(h.config.CommandCodeAPIKey) != "", true
	case "alibaba":
		// ALIBABA_ENABLED=false is an explicit opt-out. Otherwise cookies from
		// the environment, a cookies file or a UI account (checked by
		// detection, outside the lock) configure the provider.
		if h.config.AlibabaDisabled {
			return false, false
		}
		return h.config.AlibabaEnabled || strings.TrimSpace(h.config.AlibabaCookies) != "" || strings.TrimSpace(h.config.AlibabaCookiesFile) != "", true
	default:
		return false, false
	}
}

// testHookBeforeDetect, when set, runs at the start of credential detection.
// Tests use it to prove detection runs without the config lock held.
var testHookBeforeDetect func(provider string)

// providerConfiguredByDetection runs credential detection without holding the
// config lock.
func (h *Handler) providerConfiguredByDetection(provider string) bool {
	if testHookBeforeDetect != nil {
		testHookBeforeDetect(provider)
	}
	switch provider {
	case "anthropic":
		return strings.TrimSpace(api.DetectAnthropicToken(h.logger)) != ""
	case "codex":
		return strings.TrimSpace(api.DetectCodexToken(h.logger)) != ""
	case "antigravity":
		return h.detectAntigravityConnection() != nil
	case "minimax":
		// Configured if any active MiniMax accounts have API keys.
		if h.store != nil {
			if accounts, err := h.store.QueryActiveProviderAccounts("minimax"); err == nil {
				for _, acc := range accounts {
					if acc.Metadata != "" && strings.Contains(acc.Metadata, "api_key") {
						return true
					}
				}
			}
		}
		return false
	case "cursor":
		return strings.TrimSpace(api.DetectCursorToken(h.logger)) != ""
	case "grok":
		creds := api.DetectGrokCredentials(h.logger)
		return creds != nil && strings.TrimSpace(creds.AccessToken) != ""
	case "kimi":
		return api.DetectKimiCredentials(h.logger) != nil
	case "muse":
		// Cached: detection can shell out to the keychain with a multi-second
		// deadline, and this runs on every provider-list request.
		return api.DetectMuseCredentialsCached(h.logger) != nil
	case "commandcode":
		// Reading a few small JSON files, so no cache is needed.
		return api.DetectCommandCodeCredentials(h.logger) != nil
	case "alibaba":
		// Configured if any active Alibaba account has cookies.
		if h.store != nil {
			if accounts, err := h.store.QueryActiveProviderAccounts("alibaba"); err == nil {
				for _, acc := range accounts {
					if alibabaAccountHasCookies(acc.Metadata) {
						return true
					}
				}
			}
		}
		return false
	default:
		return false
	}
}

func (h *Handler) providerPollingEnabled(provider string, vis map[string]map[string]bool) bool {
	if pv, ok := vis[provider]; ok {
		if polling, exists := pv["polling"]; exists {
			return polling
		}
	}
	return true
}

func (h *Handler) providerDashboardVisible(provider string, vis map[string]map[string]bool) bool {
	if pv, ok := vis[provider]; ok {
		if dashboard, exists := pv["dashboard"]; exists {
			return dashboard
		}
	}
	return true
}

func (h *Handler) saveProviderVisibility(vis map[string]map[string]bool) error {
	if h.store == nil {
		return fmt.Errorf("store not available")
	}
	data, err := json.Marshal(vis)
	if err != nil {
		return err
	}
	if err := h.store.SetSetting("provider_visibility", string(data)); err != nil {
		return err
	}
	// Dashboard visibility and polling state select which cards the menubar
	// shows.
	h.invalidateMenubarSnapshot()
	return nil
}

func (h *Handler) setProviderVisibility(provider string, polling, dashboard *bool) error {
	vis := h.providerVisibilityMap()
	if vis[provider] == nil {
		vis[provider] = map[string]bool{
			"polling":   true,
			"dashboard": true,
		}
	}
	if polling != nil {
		vis[provider]["polling"] = *polling
	}
	if dashboard != nil {
		vis[provider]["dashboard"] = *dashboard
	}
	return h.saveProviderVisibility(vis)
}
