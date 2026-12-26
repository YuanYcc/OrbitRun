package web

import (
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func applyProviderConfig(dst, src *config.Config) {
	if dst == nil || src == nil {
		return
	}
	dst.SyntheticAPIKey = src.SyntheticAPIKey
	dst.ZaiAPIKey = src.ZaiAPIKey
	dst.ZaiBaseURL = src.ZaiBaseURL
	dst.AnthropicToken = src.AnthropicToken
	dst.AnthropicAutoToken = src.AnthropicAutoToken
	dst.CopilotToken = src.CopilotToken
	dst.CodexToken = src.CodexToken
	dst.CodexAutoToken = src.CodexAutoToken
	dst.CodexAutoSource = src.CodexAutoSource
	dst.MistralDisabled = src.MistralDisabled
	dst.MistralEnabled = src.MistralEnabled
	dst.MistralAuthCookie = src.MistralAuthCookie
	dst.MistralAuthMode = src.MistralAuthMode
	dst.MistralBrowser = src.MistralBrowser
	dst.MistralBrowserProfile = src.MistralBrowserProfile
	dst.OpenCodeEnabled = src.OpenCodeEnabled
	dst.OpenCodeGoWorkspaceID = src.OpenCodeGoWorkspaceID
	dst.OpenCodeGoAuthCookie = src.OpenCodeGoAuthCookie
	dst.OpenCodeGoAPIKey = src.OpenCodeGoAPIKey
	dst.OllamaAPIKey = src.OllamaAPIKey
	dst.OllamaMonthlyLimit = src.OllamaMonthlyLimit
	dst.OllamaResetDay = src.OllamaResetDay
	dst.MuseAPIKey = src.MuseAPIKey
	dst.MuseAutoToken = src.MuseAutoToken
	dst.MuseModel = src.MuseModel
	dst.MuseEnabled = src.MuseEnabled
	dst.MuseBaseURL = src.MuseBaseURL
	dst.MuseDisabled = src.MuseDisabled
	dst.CommandCodeAPIKey = src.CommandCodeAPIKey
	dst.CommandCodeAutoToken = src.CommandCodeAutoToken
	dst.CommandCodeEnabled = src.CommandCodeEnabled
	dst.CommandCodeDisabled = src.CommandCodeDisabled
	dst.CommandCodeBaseURL = src.CommandCodeBaseURL
	dst.ZenmuxManagementAPIKey = src.ZenmuxManagementAPIKey
	dst.ZenmuxDisabled = src.ZenmuxDisabled
	dst.AlibabaCookies = src.AlibabaCookies
	dst.AlibabaCookiesFile = src.AlibabaCookiesFile
	dst.AlibabaRegion = src.AlibabaRegion
	dst.AlibabaEnabled = src.AlibabaEnabled
	dst.AlibabaDisabled = src.AlibabaDisabled
	dst.AntigravityBaseURL = src.AntigravityBaseURL
	dst.AntigravityCSRFToken = src.AntigravityCSRFToken
	dst.AntigravityEnabled = src.AntigravityEnabled
	dst.MiniMaxAPIKey = src.MiniMaxAPIKey
	dst.OpenRouterAPIKey = src.OpenRouterAPIKey
	dst.MoonshotAPIKey = src.MoonshotAPIKey
	dst.MoonshotBaseURL = src.MoonshotBaseURL
	dst.DeepSeekAPIKey = src.DeepSeekAPIKey
	dst.GeminiEnabled = src.GeminiEnabled
	dst.GeminiAutoToken = src.GeminiAutoToken
	dst.GrokToken = src.GrokToken
	dst.GrokAutoToken = src.GrokAutoToken
	dst.GrokEnabled = src.GrokEnabled
	dst.KimiToken = src.KimiToken
	dst.KimiAutoToken = src.KimiAutoToken
	dst.KimiEnabled = src.KimiEnabled
	dst.ZaiRegion = src.ZaiRegion
	dst.MiniMaxRegion = src.MiniMaxRegion
	// Auto-start toggles with nothing saved in the dashboard follow .env.
	// Like every .env value, a reload picks up one that was not set when the
	// daemon started; changing one already loaded needs a restart, because
	// .env never overrides a variable already in the environment.
	dst.AnthropicAutoStart5h = src.AnthropicAutoStart5h
	dst.CodexAutoStart5h = src.CodexAutoStart5h
	dst.CodexAutoStart7d = src.CodexAutoStart7d
}

// providerSecretKeys lists the provider_settings field names that contain
// sensitive values (API keys, tokens). These are stripped from GET responses
// and replaced with a "{key}_set: true" flag so the UI can show status
// without exposing the actual values.
var providerSecretKeys = map[string]bool{
	"api_key":     true,
	"token":       true,
	"csrf_token":  true,
	"auth_cookie": true,
}

// stripProviderSecrets removes sensitive field values from provider_settings
// and replaces them with "{field}_set: true" flags for the UI.
func stripProviderSecrets(providers map[string]interface{}) {
	for _, provMap := range providers {
		m, ok := provMap.(map[string]interface{})
		if !ok {
			continue
		}
		for k, v := range m {
			if !providerSecretKeys[k] {
				continue
			}
			if str, ok := v.(string); ok && str != "" {
				m[k] = ""          // Don't send actual value
				m[k+"_set"] = true // Signal that it's configured
			}
		}
	}
}

// providerEnumFields defines valid values for enum-type provider settings.
// Fields not listed here pass through unvalidated (free-form strings, numbers).
var providerEnumFields = map[string]map[string][]string{
	"mistral": {"display_mode": {"usage", "available"}, "auth_mode": {"automatic", "manual"}, "browser": {"auto", "chrome", "firefox", "safari", "edge"}, "show_payg": {"true", "false"}},
	"global": {
		"display_mode": {"usage", "available"},
	},
	"codex": {
		"display_mode":  {"usage", "available"},
		"auto_start_5h": {"off", "on"},
		"auto_start_7d": {"off", "on"},
	},
	"anthropic": {
		"display_mode":  {"usage", "available"},
		"source":        {"auto", "statusline", "api"},
		"cc_detection":  {"on", "off"},
		"auto_start_5h": {"off", "on"},
	},
	"copilot": {
		"display_mode": {"usage", "available"},
	},
	"synthetic": {
		"display_mode": {"usage", "available"},
	},
	"zai": {
		"display_mode": {"usage", "available"},
		"region":       {"global", "cn"},
	},
	"minimax": {
		"display_mode": {"usage", "available"},
		"region":       {"global", "cn"},
	},
	"antigravity": {
		"display_mode": {"usage", "available"},
		"source":       {"both", "ide", "cli"},
	},
	"gemini": {
		"display_mode": {"usage", "available"},
	},
	"cursor": {
		"display_mode": {"usage", "available"},
	},
	"opencode": {
		"display_mode": {"usage", "available"},
	},
	"ollama": {
		"display_mode": {"usage", "available"},
	},
	"muse": {
		"display_mode": {"usage", "available"},
	},
	"commandcode": {
		"display_mode": {"usage", "available"},
	},
	"alibaba": {
		"display_mode": {"usage", "available"},
	},
}

// sanitizeProviderSettings validates enum fields and resets invalid values
// to their defaults before persisting to DB.
func sanitizeProviderSettings(providers map[string]interface{}) {
	for provKey, enumFields := range providerEnumFields {
		provMap, ok := providers[provKey].(map[string]interface{})
		if !ok {
			continue
		}
		for field, validValues := range enumFields {
			val, ok := provMap[field].(string)
			if !ok || val == "" {
				continue
			}
			valid := false
			for _, v := range validValues {
				if val == v {
					valid = true
					break
				}
			}
			if !valid {
				// Reset to first valid value (the default)
				provMap[field] = validValues[0]
			}
		}
	}
}

// ApplyProviderSettingsFromDB loads provider_settings from the DB and applies
// API keys, tokens, and region overrides to the runtime config. This allows
// the UI to override .env values without requiring a daemon restart. The whole
// apply is serialized on the config write lock so it cannot interleave with a
// concurrent agent-factory snapshot or another save.
func ApplyProviderSettingsFromDB(st *store.Store, cfg *config.Config, logger *slog.Logger) {
	cfg.WriteLock()
	defer cfg.WriteUnlock()
	applyProviderSettingsFromDBLocked(st, cfg, logger)
}

func applyProviderSettingsFromDBLocked(st *store.Store, cfg *config.Config, logger *slog.Logger) {
	applyProviderSettingsLocked(st, cfg, logger, nil)
}

// applyProviderSettingsLocked applies stored provider_settings to cfg. When
// only is non-nil, only those providers are applied, and every field is written
// only when it differs from the current value. A save that touches one provider
// therefore never rewrites another provider's fields, which handlers and the
// menubar read without the config lock (a write there would be a data race
// even when the value is unchanged).
func applyProviderSettingsLocked(st *store.Store, cfg *config.Config, logger *slog.Logger, only map[string]bool) {
	provJSON, err := st.GetSetting("provider_settings")
	if err != nil || provJSON == "" {
		return
	}
	var provSettings map[string]map[string]interface{}
	if json.Unmarshal([]byte(provJSON), &provSettings) != nil {
		return
	}
	if only != nil {
		for provider := range provSettings {
			if !only[provider] {
				delete(provSettings, provider)
			}
		}
	}

	// applySecret sets *dst from a stored secret field, honoring an explicit
	// clear (a "<field>_cleared" marker) while an absent or legacy-blank field
	// keeps the current value. The value is written only when it differs.
	applySecret := func(dst *string, s map[string]interface{}, field string) {
		if v, _ := s[field].(string); v != "" {
			if *dst != v {
				*dst = v
			}
		} else if providerSettingIsCleared(s, field) {
			if *dst != "" {
				*dst = ""
			}
		}
	}
	// setString writes only when the value differs, so an unchanged save never
	// touches a field a lock-free reader may be reading.
	setString := func(dst *string, v string) {
		if *dst != v {
			*dst = v
		}
	}
	setBool := func(dst *bool, v bool) {
		if *dst != v {
			*dst = v
		}
	}
	setFloat := func(dst *float64, v float64) {
		if *dst != v {
			*dst = v
		}
	}
	setInt := func(dst *int, v int) {
		if *dst != v {
			*dst = v
		}
	}

	if s := provSettings["synthetic"]; s != nil {
		applySecret(&cfg.SyntheticAPIKey, s, "api_key")
	}
	if s := provSettings["zai"]; s != nil {
		applySecret(&cfg.ZaiAPIKey, s, "api_key")
		if region, _ := s["region"].(string); region != "" {
			setString(&cfg.ZaiRegion, region)
			if region == "cn" {
				setString(&cfg.ZaiBaseURL, "https://open.bigmodel.cn/api")
			} else {
				setString(&cfg.ZaiBaseURL, "https://api.z.ai/api")
			}
		}
	}
	if s := provSettings["copilot"]; s != nil {
		applySecret(&cfg.CopilotToken, s, "token")
	}
	if s := provSettings["minimax"]; s != nil {
		applySecret(&cfg.MiniMaxAPIKey, s, "api_key")
		if region, _ := s["region"].(string); region != "" {
			setString(&cfg.MiniMaxRegion, region)
		}
	}
	if s := provSettings["openrouter"]; s != nil {
		applySecret(&cfg.OpenRouterAPIKey, s, "api_key")
	}
	if s := provSettings["moonshot"]; s != nil {
		applySecret(&cfg.MoonshotAPIKey, s, "api_key")
		switch s["region"] {
		case "cn":
			setString(&cfg.MoonshotBaseURL, "https://api.moonshot.cn")
		case "global":
			setString(&cfg.MoonshotBaseURL, "https://api.moonshot.ai")
		}
	}
	if s := provSettings["deepseek"]; s != nil {
		applySecret(&cfg.DeepSeekAPIKey, s, "api_key")
	}
	if s := provSettings["antigravity"]; s != nil {
		if url, _ := s["base_url"].(string); url != "" {
			setString(&cfg.AntigravityBaseURL, url)
			setBool(&cfg.AntigravityEnabled, true)
		}
		applySecret(&cfg.AntigravityCSRFToken, s, "csrf_token")
		if source, _ := s["source"].(string); source != "" {
			setString(&cfg.AntigravitySource, api.NormalizeAntigravitySource(source))
		}
	}
	// OpenCode (opencode-codex) feeds the Codex provider; the UI persists a
	// simple enabled flag, mirroring the OPENCODE_ENABLED env var.
	if s := provSettings["mistral"]; s != nil {
		if enabled, ok := s["enabled"].(string); ok {
			setBool(&cfg.MistralEnabled, enabled == "true")
			setBool(&cfg.MistralDisabled, !cfg.MistralEnabled)
		}
		if enabled, ok := s["enabled"].(bool); ok {
			setBool(&cfg.MistralDisabled, !enabled)
			setBool(&cfg.MistralEnabled, enabled)
		}
		if v, ok := s["auth_mode"].(string); ok {
			setString(&cfg.MistralAuthMode, v)
		}
		if v, ok := s["browser"].(string); ok {
			setString(&cfg.MistralBrowser, v)
		}
		if v, ok := s["browser_profile"].(string); ok {
			setString(&cfg.MistralBrowserProfile, v)
		}
		if v, ok := s["auth_cookie"].(string); ok && v != "" {
			setString(&cfg.MistralAuthCookie, v)
		} else if providerSettingIsCleared(s, "auth_cookie") {
			setString(&cfg.MistralAuthCookie, "")
		}
	}
	if s := provSettings["opencode"]; s != nil {
		if enabled, ok := s["enabled"].(bool); ok {
			setBool(&cfg.OpenCodeEnabled, enabled)
		}
		// A value is removed only when an explicit "<field>_cleared" marker is
		// stored. A legacy bare "" (written by older versions, which always sent
		// workspace_id) keeps the env/current value, so an upgrade cannot wipe a
		// workspace ID that lives in .env.
		if id, _ := s["workspace_id"].(string); id != "" {
			setString(&cfg.OpenCodeGoWorkspaceID, id)
		} else if providerSettingIsCleared(s, "workspace_id") {
			setString(&cfg.OpenCodeGoWorkspaceID, "")
		}
		if cookie, _ := s["auth_cookie"].(string); cookie != "" {
			setString(&cfg.OpenCodeGoAuthCookie, cookie)
		} else if providerSettingIsCleared(s, "auth_cookie") {
			setString(&cfg.OpenCodeGoAuthCookie, "")
		}
		// Usage-API mode: a console service-account key (preferred over the cookie).
		if key, _ := s["api_key"].(string); strings.TrimSpace(key) != "" {
			setString(&cfg.OpenCodeGoAPIKey, strings.TrimSpace(key))
		} else if providerSettingIsCleared(s, "api_key") {
			setString(&cfg.OpenCodeGoAPIKey, "")
		}
	}
	// Ollama Cloud: API key plus optional included-usage cap and reset day.
	if s := provSettings["ollama"]; s != nil {
		applySecret(&cfg.OllamaAPIKey, s, "api_key")
		if limit := parseSettingFloat(s["monthly_limit"]); limit > 0 {
			setFloat(&cfg.OllamaMonthlyLimit, limit)
		}
		if day := parseSettingInt(s["reset_day"]); day >= 1 && day <= 31 {
			setInt(&cfg.OllamaResetDay, day)
		}
	}
	// Muse coding plan: API key plus optional probe model override.
	if s := provSettings["muse"]; s != nil {
		if key, _ := s["api_key"].(string); key != "" {
			setString(&cfg.MuseAPIKey, key)
			// Saving a key through Settings is an explicit opt-in, so it grants
			// the consent that auto-detection deliberately does not.
			if !cfg.MuseDisabled {
				setBool(&cfg.MuseEnabled, true)
			}
		} else if providerSettingIsCleared(s, "api_key") {
			setString(&cfg.MuseAPIKey, "")
			setBool(&cfg.MuseEnabled, false)
		}
		if model, _ := s["model"].(string); strings.TrimSpace(model) != "" {
			setString(&cfg.MuseModel, strings.TrimSpace(model))
		}
		// Detection is cached for 60s, misses included. Without this a key
		// saved from Settings stays invisible to the provider list until the
		// cached miss expires.
		api.InvalidateMuseCredentialsCache()
	}
	if s := provSettings["zenmux"]; s != nil {
		applySecret(&cfg.ZenmuxManagementAPIKey, s, "api_key")
	}
	// Command Code: API key plus optional base URL override.
	if s := provSettings["commandcode"]; s != nil {
		if key, _ := s["api_key"].(string); strings.TrimSpace(key) != "" {
			setString(&cfg.CommandCodeAPIKey, strings.TrimSpace(key))
			if !cfg.CommandCodeDisabled {
				setBool(&cfg.CommandCodeEnabled, true)
			}
		} else if providerSettingIsCleared(s, "api_key") {
			setString(&cfg.CommandCodeAPIKey, "")
			setBool(&cfg.CommandCodeEnabled, false)
		}
		if base, _ := s["base_url"].(string); strings.TrimSpace(base) != "" {
			setString(&cfg.CommandCodeBaseURL, strings.TrimSpace(base))
		}
	}

	if logger != nil {
		logger.Debug("Applied provider_settings from DB")
	}
}

// parseSettingFloat reads a provider-setting value that may arrive as a JSON
// number (float64) or a numeric string. Returns 0 when it cannot be parsed.
func parseSettingFloat(v interface{}) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case json.Number:
		f, _ := n.Float64()
		return f
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil {
			return 0
		}
		return f
	}
	return 0
}

// parseSettingInt reads a provider-setting value that may arrive as a JSON
// number (float64) or a numeric string. Returns 0 when it cannot be parsed.
func parseSettingInt(v interface{}) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(n))
		if err != nil {
			return 0
		}
		return i
	}
	return 0
}

// applyProviderSettingClearFlags rewrites an incoming provider_settings payload
// so an explicit clear is unambiguous: a null value for any field, or a
// `clear_<field>: true` flag, becomes the empty string and the flag is dropped.
// It returns the set of explicitly cleared fields per provider. A blank string
// (what the UI sends for an empty plain text field) is NOT a clear - only null
// or the explicit flag is - so a blank workspace_id or browser_profile never
// wipes a stored or .env value.
func applyProviderSettingClearFlags(provSettings map[string]interface{}) map[string]map[string]bool {
	cleared := map[string]map[string]bool{}
	for provider, raw := range provSettings {
		m, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		for key, value := range m {
			if strings.HasPrefix(key, "clear_") {
				field := strings.TrimPrefix(key, "clear_")
				if isTruthy(value) {
					m[field] = ""
					if cleared[provider] == nil {
						cleared[provider] = map[string]bool{}
					}
					cleared[provider][field] = true
				}
				delete(m, key)
				continue
			}
			if value == nil {
				// A null value means clear, not "leave as is".
				m[key] = ""
				if cleared[provider] == nil {
					cleared[provider] = map[string]bool{}
				}
				cleared[provider][key] = true
			}
		}
	}
	return cleared
}

// isTruthy reads a JSON flag that may arrive as a bool or a string.
func isTruthy(v interface{}) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true" || t == "1"
	}
	return false
}

// providerSettingClearMarker is the stored key that records an intentional
// clear of a provider field, e.g. "workspace_id_cleared": true. A bare empty
// string is NOT a clear: older versions always persisted a blank workspace_id,
// so treating "" as a clear would wipe a value that comes from .env on upgrade.
func providerSettingClearMarker(field string) string {
	return field + "_cleared"
}

// providerSettingIsCleared reports whether a stored provider setting was
// intentionally cleared, i.e. it carries the "<field>_cleared" marker. A
// present-but-empty legacy value without the marker is not a clear.
func providerSettingIsCleared(m map[string]interface{}, field string) bool {
	return isTruthy(m[providerSettingClearMarker(field)])
}

// setProviderSettingClearMarker records or removes the explicit-clear marker
// for a field, so a later apply knows the empty value is intentional. Setting a
// non-empty value must remove the marker.
func setProviderSettingClearMarker(m map[string]interface{}, field string, cleared bool) {
	if cleared {
		m[providerSettingClearMarker(field)] = true
		return
	}
	delete(m, providerSettingClearMarker(field))
}

// cloneProviderSettings deep-copies a provider_settings map so the pre-merge
// snapshot used for change detection is not mutated by the merge.
func cloneProviderSettings(in map[string]interface{}) map[string]interface{} {
	if in == nil {
		return nil
	}
	data, err := json.Marshal(in)
	if err != nil {
		return nil
	}
	var out map[string]interface{}
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}
