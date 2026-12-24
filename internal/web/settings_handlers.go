package web

import (
	"encoding/json"
	"net/http"

	"github.com/onllm-dev/onwatch/v2/internal/menubar"
)

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	tz := ""
	var hiddenInsights []string
	menubarSettings := menubar.DefaultSettings()
	if h.store != nil {
		val, err := h.store.GetSetting("timezone")
		if err != nil {
			h.logger.Error("failed to get timezone setting", "error", err)
		} else {
			tz = val
		}
		hiVal, err := h.store.GetSetting("hidden_insights")
		if err != nil {
			h.logger.Error("failed to get hidden_insights setting", "error", err)
		} else if hiVal != "" {
			if err := json.Unmarshal([]byte(hiVal), &hiddenInsights); err != nil {
				h.logger.Warn("Invalid hidden insights, using defaults")
				hiddenInsights = nil
			}
		}
		if settings, err := h.store.GetMenubarSettings(); err != nil {
			h.logger.Error("failed to get menubar settings", "error", err)
		} else if settings != nil {
			menubarSettings = settings
		}
	}
	if hiddenInsights == nil {
		hiddenInsights = []string{}
	}

	// OAuth auto-refresh: default true when unset
	autoRefreshTokens := true
	if h.store != nil {
		autoRefreshTokens = h.store.AutoRefreshTokensEnabled()
	}

	result := map[string]interface{}{
		"timezone":            tz,
		"hidden_insights":     hiddenInsights,
		"menubar":             menubarSettings,
		"auto_refresh_tokens": autoRefreshTokens,
	}

	// SMTP settings (never return the actual password)
	if h.store != nil {
		smtpJSON := h.optionalSetting("smtp")
		if smtpJSON != "" {
			var smtp map[string]interface{}
			if json.Unmarshal([]byte(smtpJSON), &smtp) == nil {
				// Mask the password - only indicate whether one is set
				if _, ok := smtp["password"]; ok {
					pwd, _ := smtp["password"].(string)
					smtp["password"] = ""
					smtp["password_set"] = pwd != ""
				}
				result["smtp"] = smtp
			}
		}

		// Notification settings
		notifJSON := h.optionalSetting("notifications")
		if notifJSON != "" {
			var notif map[string]interface{}
			if json.Unmarshal([]byte(notifJSON), &notif) == nil {
				result["notifications"] = notif
			}
		}

		// Webhook settings (never return the actual bearer token)
		webhookJSON := h.optionalSetting("webhook")
		if webhookJSON != "" {
			var wh map[string]interface{}
			if json.Unmarshal([]byte(webhookJSON), &wh) == nil {
				token, _ := wh["bearer_token"].(string)
				wh["bearer_token"] = ""
				wh["bearer_token_set"] = token != ""
				result["webhook"] = wh
			}
		}

		// Provider visibility settings
		visJSON := h.optionalSetting("provider_visibility")
		if visJSON != "" {
			var vis map[string]interface{}
			if json.Unmarshal([]byte(visJSON), &vis) == nil {
				result["provider_visibility"] = vis
			}
		}

		// Dashboard tab order + custom labels
		if order := h.loadDashboardProvidersOrder(); len(order) > 0 {
			result["dashboard_providers_order"] = order
		} else {
			result["dashboard_providers_order"] = []string{}
		}
		result["dashboard_provider_labels"] = h.loadDashboardProviderLabels()

		toolsVisJSON := h.optionalSetting("api_integrations_visibility")
		if toolsVisJSON != "" {
			var toolsVis map[string]bool
			if json.Unmarshal([]byte(toolsVisJSON), &toolsVis) == nil {
				result["api_integrations_visibility"] = toolsVis
			}
		}

		// .env values for provider toggles the dashboard can also set. A
		// toggle with nothing saved follows .env, so the settings dialog must
		// show the .env state, or saving any other field would switch it off.
		if h.config != nil {
			h.config.ReadLock()
			anthropicAutoStart := h.config.AnthropicAutoStart5h
			codexAutoStart5h, codexAutoStart7d := h.config.CodexAutoStart5h, h.config.CodexAutoStart7d
			h.config.ReadUnlock()
			result["provider_env_defaults"] = map[string]interface{}{
				"anthropic": map[string]string{"auto_start_5h": onOff(anthropicAutoStart)},
				"codex": map[string]string{
					"auto_start_5h": onOff(codexAutoStart5h),
					"auto_start_7d": onOff(codexAutoStart7d),
				},
			}
		}

		// Provider-specific settings (overrides .env)
		provJSON := h.optionalSetting("provider_settings")
		if provJSON != "" {
			var prov map[string]interface{}
			if json.Unmarshal([]byte(provJSON), &prov) == nil {
				// Strip sensitive fields (API keys, tokens) before sending to client
				stripProviderSecrets(prov)
				result["provider_settings"] = prov
			}
		}
	}

	respondJSON(w, http.StatusOK, result)
}

// onOff renders a boolean as the "on"/"off" values provider toggles use.
func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func (h *Handler) readSettingsForUpdate(w http.ResponseWriter, key string, dst any) bool {
	raw, err := h.store.GetSetting(key)
	if err == nil && raw != "" {
		err = json.Unmarshal([]byte(raw), dst)
	}
	if err != nil {
		// JSON errors can contain fragments of a secret.
		h.logger.Error("Cannot preserve existing settings", "setting", key)
		respondError(w, http.StatusInternalServerError, "failed to load existing settings")
		return false
	}
	return true
}

func (h *Handler) optionalSetting(key string) string {
	raw, err := h.store.GetSetting(key)
	if err != nil {
		h.logger.Warn("Cannot load optional setting", "setting", key)
		return ""
	}
	return raw
}

// encodeForStorage keeps unsupported values and encoding errors out of
// persistent settings. Neither the value nor the error may be safe to log.
func (h *Handler) encodeForStorage(w http.ResponseWriter, value any) ([]byte, bool) {
	data, err := json.Marshal(value)
	if err != nil {
		h.logger.Error("Cannot encode settings for storage")
		respondError(w, http.StatusInternalServerError, "failed to encode settings")
		return nil, false
	}
	return data, true
}
