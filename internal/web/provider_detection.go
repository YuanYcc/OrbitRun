package web

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

// tryAutoDetect probes for local credentials and, on success, records them in
// the live config. Detection (keychain reads, the 2s Antigravity network probe)
// runs WITHOUT the config lock, so a slow probe never blocks a settings save or
// an agent factory; only the field assignments take the write lock.
func (h *Handler) tryAutoDetect(provider string) bool {
	if h.config == nil {
		return false
	}
	if h.autoDetectProvider(provider) {
		// Credentials discovered here can enable a provider, which changes the
		// menubar's card set.
		h.invalidateMenubarSnapshot()
		return true
	}
	return false
}

func (h *Handler) autoDetectProvider(provider string) bool {
	switch provider {
	case "mistral":
		// Enabling schedules discovery in the agent; never read browsers in HTTP handlers.
		if h.store == nil {
			return false
		}
		raw, err := h.store.GetSetting("provider_settings")
		if err != nil {
			return false
		}
		settings := map[string]map[string]interface{}{}
		if raw != "" && json.Unmarshal([]byte(raw), &settings) != nil {
			return false
		}
		if settings["mistral"] == nil {
			settings["mistral"] = map[string]interface{}{}
		}
		settings["mistral"]["enabled"] = true
		data, err := json.Marshal(settings)
		if err != nil || h.store.SetSetting("provider_settings", string(data)) != nil {
			return false
		}
		h.config.WithWrite(func() {
			h.config.MistralEnabled = true
			h.config.MistralDisabled = false
		})
		return true

	case "anthropic":
		token := strings.TrimSpace(api.DetectAnthropicToken(h.logger))
		if token == "" {
			return false
		}
		h.config.WithWrite(func() {
			h.config.AnthropicToken = token
			h.config.AnthropicAutoToken = true
		})
		return true
	case "codex":
		creds := api.DetectCodexCredentials(h.logger)
		if creds == nil || strings.TrimSpace(creds.AccessToken) == "" {
			return false
		}
		token := strings.TrimSpace(creds.AccessToken)
		isOpenCode := creds.Source == api.CredentialSourceOpenCode
		h.config.WithWrite(func() {
			h.config.CodexToken = token
			h.config.CodexAutoToken = true
			if isOpenCode {
				h.config.CodexAutoSource = "opencode"
				h.config.OpenCodeEnabled = true
			} else {
				h.config.CodexAutoSource = "codex"
			}
		})
		return true
	case "antigravity":
		conn := h.detectAntigravityConnection()
		if conn == nil {
			return false
		}
		h.config.WithWrite(func() {
			h.config.AntigravityEnabled = true
			if h.config.AntigravityBaseURL == "" {
				h.config.AntigravityBaseURL = conn.BaseURL
			}
			if h.config.AntigravityCSRFToken == "" {
				h.config.AntigravityCSRFToken = conn.CSRFToken
			}
		})
		return true
	case "gemini":
		token := strings.TrimSpace(api.DetectGeminiToken(h.logger))
		if token == "" {
			return false
		}
		h.config.WithWrite(func() {
			h.config.GeminiEnabled = true
			h.config.GeminiAutoToken = true
		})
		return true
	case "grok":
		creds := api.DetectGrokCredentials(h.logger)
		if creds == nil || strings.TrimSpace(creds.AccessToken) == "" {
			return false
		}
		token := strings.TrimSpace(creds.AccessToken)
		h.config.WithWrite(func() {
			if h.config.GrokToken == "" {
				h.config.GrokToken = token
				h.config.GrokAutoToken = true
			}
			h.config.GrokEnabled = true
		})
		return true
	case "kimi":
		creds := api.DetectKimiCredentials(h.logger)
		if creds == nil || (strings.TrimSpace(creds.AccessToken) == "" && strings.TrimSpace(creds.RefreshToken) == "") {
			return false
		}
		token := strings.TrimSpace(creds.AccessToken)
		h.config.WithWrite(func() {
			if h.config.KimiToken == "" && token != "" {
				h.config.KimiToken = token
				h.config.KimiAutoToken = true
			}
			h.config.KimiEnabled = true
		})
		return true
	}
	return false
}

func (h *Handler) detectAntigravityConnection() *api.AntigravityConnection {
	client := api.NewAntigravityClient(h.logger)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := client.Detect(ctx)
	if err != nil {
		return nil
	}
	return conn
}

func providerKeyBase(provider string) string {
	if strings.HasPrefix(provider, "codex:") {
		return "codex"
	}
	if strings.HasPrefix(provider, "minimax:") {
		return "minimax"
	}
	if strings.HasPrefix(provider, "alibaba:") {
		return "alibaba"
	}
	return provider
}
