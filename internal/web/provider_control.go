package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/config"
)

func (h *Handler) providerStatuses() []ProviderStatus {
	vis := h.providerVisibilityMap()
	catalog := providerCatalog()
	statuses := make([]ProviderStatus, 0, len(catalog))
	for _, p := range catalog {
		status := ProviderStatus{
			Key:              p.Key,
			Name:             p.Name,
			Description:      p.Description,
			AutoDetectable:   p.AutoDetectable,
			Configured:       h.isProviderConfigured(p.Key),
			PollingEnabled:   h.providerPollingEnabled(p.Key, vis),
			DashboardVisible: h.providerDashboardVisible(p.Key, vis),
		}
		if h.agentManager != nil {
			status.IsPolling = h.agentManager.IsRunning(p.Key)
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// ProvidersStatus returns status for all providers.
func (h *Handler) ProvidersStatus(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"providers": h.providerStatuses(),
	})
}

// ToggleProvider updates provider polling/dashboard settings and reconciles agent state.
func (h *Handler) ToggleProvider(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Provider  string `json:"provider"`
		Polling   *bool  `json:"polling,omitempty"`
		Dashboard *bool  `json:"dashboard,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request")
		return
	}

	baseProvider := strings.TrimSpace(strings.ToLower(providerKeyBase(req.Provider)))
	if baseProvider == "" {
		respondError(w, http.StatusBadRequest, "provider is required")
		return
	}

	valid := false
	for _, p := range providerCatalog() {
		if p.Key == baseProvider {
			valid = true
			break
		}
	}
	if !valid {
		respondError(w, http.StatusBadRequest, "unknown provider")
		return
	}

	h.platformMu.Lock()
	defer h.platformMu.Unlock()
	vis, err := h.readVisibility()
	if err != nil {
		respondError(w, 500, "cannot read platform settings")
		return
	}
	if vis[baseProvider]["trashed"] || (vis[baseProvider]["hidden"] && req.Dashboard != nil) {
		respondError(w, 409, "restore or show this provider in Platforms first")
		return
	}
	if req.Polling != nil && *req.Polling {
		if !h.isProviderConfigured(baseProvider) && !h.tryAutoDetect(baseProvider) {
			respondJSON(w, http.StatusOK, map[string]interface{}{
				"success":        false,
				"error":          "credentials_required",
				"message":        "Provider requires configuration. Add credentials to ~/.onwatch/.env",
				"autoDetectable": baseProvider == "anthropic" || baseProvider == "codex" || baseProvider == "antigravity",
			})
			return
		}
	}

	if err := h.setProviderVisibility(req.Provider, req.Polling, req.Dashboard); err != nil {
		h.logger.Error("failed to save provider visibility", "provider", req.Provider, "error", err)
		respondError(w, http.StatusInternalServerError, "failed to save provider settings")
		return
	}

	if h.agentManager != nil && req.Polling != nil && (baseProvider == req.Provider || h.providerPollingEnabled(baseProvider, vis)) {
		if *req.Polling {
			if err := h.agentManager.Start(baseProvider); err != nil {
				h.logger.Warn("failed to start provider agent", "provider", baseProvider, "error", err)
			}
		} else {
			h.agentManager.Stop(baseProvider)
		}
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"success":    true,
		"provider":   req.Provider,
		"isPolling":  h.agentManager != nil && h.agentManager.IsRunning(baseProvider),
		"configured": h.isProviderConfigured(baseProvider),
	})
}

// reconcileProviderAgents applies provider_settings from the DB to the live
// config and starts, stops or restarts the affected provider agents. It is
// called after a Settings save. Stopping a disabled or no-longer-configured
// provider always applies; a start or restart applies only to providers whose
// factory builds a fresh agent (opencode, mistral), so a rotated key takes
// effect immediately for them. Only providers named in changed are touched, so
// an unrelated save never disrupts a healthy agent.
func (h *Handler) reconcileProviderAgents(changed []string, restart map[string]bool) {
	if h.agentManager == nil || h.store == nil || h.config == nil {
		return
	}
	// Only providers whose settings actually changed are applied and reconciled.
	// A save that touches one provider must not rewrite another provider's
	// fields: handlers and the menubar read those fields without the config
	// lock, so a write there is a data race even when the value is unchanged.
	// The special "global" bucket carries display settings, not provider config.
	changedSet := make(map[string]bool, len(changed))
	for _, key := range changed {
		changedSet[key] = true
	}
	// Apply the settings under the config write lock, then release it before
	// touching agents: a factory build takes the read lock (Snapshot), and
	// nested locking would deadlock. The reconcile decisions below read the
	// config under their own read lock.
	var only map[string]bool
	if len(changed) > 0 {
		only = changedSet
	}
	h.config.WithWrite(func() {
		applyProviderSettingsLocked(h.store, h.config, h.logger, only)
	})
	if len(changed) == 0 {
		// No provider list: reconcile every provider (used by callers that do
		// not track which settings changed).
		vis := h.providerVisibilityMap()
		for _, p := range providerCatalog() {
			h.reconcileProviderAgent(p.Key, vis, true)
		}
		return
	}
	vis := h.providerVisibilityMap()
	for _, p := range providerCatalog() {
		if !changedSet[p.Key] {
			continue
		}
		h.reconcileProviderAgent(p.Key, vis, restart[p.Key])
	}
}

// reconcileProviderAgent starts, stops or restarts one provider's agent to
// match the current config and visibility. A stop (provider disabled or no
// longer configured) always applies. A start or restart only applies to
// providers whose factory builds a fresh agent and client (see
// providerRuntimeRestartable); every other provider keeps its startup-built
// shared instance, so an enable or key change takes effect on the next daemon
// restart, exactly as before this reconcile path existed.
func (h *Handler) reconcileProviderAgent(key string, vis map[string]map[string]bool, forceRestart bool) {
	polling := h.providerPollingEnabled(key, vis)
	configured := h.isProviderConfigured(key)
	running := h.agentManager.IsRunning(key)
	if !polling || !configured {
		if running {
			h.agentManager.Stop(key)
		}
		if polling && !configured {
			h.logger.Warn("provider enabled but not configured; skipping polling",
				"provider", key, "hint", "add its API key or credentials in Settings -> Providers")
		}
		return
	}
	if !providerRuntimeRestartable[key] {
		// A shared-instance provider: starting it now would run a second copy
		// of an agent whose client was built at startup (and never pick up the
		// new credential anyway), so leave it untouched.
		return
	}
	if running {
		if !forceRestart {
			return
		}
		// Restart so a changed key or credential is re-read. Stop waits for the
		// old Run to exit, so Start cannot overlap two agents for this key.
		h.agentManager.Stop(key)
	}
	if err := h.agentManager.Start(key); err != nil {
		h.logger.Warn("provider start failed after settings update", "provider", key, "error", err)
	}
}

// providerRestartFields are the provider_settings field names that only take
// effect when the agent is (re)built: credentials, enable flags and connection
// details. Any other field (display_mode, pace_mode, auto_start_*, thresholds)
// applies live, so a save that touches only those leaves a running agent alone.
var providerRestartFields = map[string]bool{
	"api_key":         true,
	"token":           true,
	"auth_cookie":     true,
	"csrf_token":      true,
	"workspace_id":    true,
	"base_url":        true,
	"enabled":         true,
	"profiles_dir":    true,
	"region":          true,
	"browser":         true,
	"browser_profile": true,
	"auth_mode":       true,
	"model":           true,
	"monthly_limit":   true,
	"reset_day":       true,
}

// providerRuntimeRestartable lists providers whose agent factory builds a fresh
// agent and client on every Start, so a runtime restart actually applies new
// credentials. Every other provider shares one instance built at startup; for
// them a restart would run two copies of the same agent and re-read nothing, so
// changes keep applying on the next daemon restart (as before).
var providerRuntimeRestartable = map[string]bool{
	"opencode": true,
	"mistral":  true,
	"zenmux":   true,
}

// providerSettingsNeedRestart reports which providers in a saved
// provider_settings payload changed a restart-requiring field to a different
// value. The UI sends every non-password field on every save, so presence of a
// field is not a change; only a value that differs from the stored one is. A
// display-only save, a no-op save, or a change to a provider that is not
// restarted at runtime returns no entries.
func providerSettingsNeedRestart(provSettings, stored map[string]interface{}, cleared map[string]map[string]bool) map[string]bool {
	restart := map[string]bool{}
	for provider, raw := range provSettings {
		if !providerRuntimeRestartable[provider] {
			continue
		}
		m, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		storedMap, _ := stored[provider].(map[string]interface{})
		for field, value := range m {
			if !providerRestartFields[field] {
				continue
			}
			if !providerSettingChanged(field, value, storedMap[field], cleared[provider][field]) {
				continue
			}
			restart[provider] = true
			break
		}
	}
	return restart
}

// providerSettingChanged reports whether an incoming restart-field value is a
// real change from the stored one. An empty incoming string is normally not a
// change: the settings merge and ApplyProviderSettingsFromDB treat an empty
// value as "keep the stored one" (the UI omits unchanged sensitive fields
// entirely). An explicit clear (null or a clear_ flag) is a change even though
// it arrives as an empty string.
func providerSettingChanged(field string, incoming, stored interface{}, explicitlyCleared bool) bool {
	if explicitlyCleared {
		return true
	}
	if incoming == nil {
		return false
	}
	if s, ok := incoming.(string); ok && strings.TrimSpace(s) == "" {
		return false
	}
	return !providerSettingValuesEqual(incoming, stored)
}

// providerSettingValuesEqual compares two setting values that may have arrived
// as different JSON types (for example a select's "true" string against a bool
// stored by another path). Numbers and bools are compared by their text form.
func providerSettingValuesEqual(a, b interface{}) bool {
	return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
}

// ReloadProviders reloads provider configuration from env and reconciles runtime polling.
func (h *Handler) ReloadProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if h.config == nil {
		respondError(w, http.StatusInternalServerError, "configuration not available")
		return
	}
	cfg, err := config.Load()
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to reload config")
		return
	}
	// Replace the live config under the write lock, so a factory snapshot or a
	// concurrent save cannot observe a half-applied config.
	h.config.WithWrite(func() {
		applyProviderConfig(h.config, cfg)
		// Apply provider_settings from DB (keys/regions set via UI override .env)
		if h.store != nil {
			applyProviderSettingsFromDBLocked(h.store, h.config, h.logger)
		}
	})
	h.invalidateMenubarSnapshot()

	if h.agentManager != nil {
		h.platformMu.Lock()
		defer h.platformMu.Unlock()
		vis := h.providerVisibilityMap()
		for _, p := range providerCatalog() {
			enabled := h.providerPollingEnabled(p.Key, vis)
			if enabled && h.isProviderConfigured(p.Key) {
				if err := h.agentManager.Start(p.Key); err != nil {
					h.logger.Warn("provider start skipped after reload", "provider", p.Key, "error", err)
				}
			} else {
				h.agentManager.Stop(p.Key)
			}
		}
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"success":   true,
		"providers": h.providerStatuses(),
	})
}

// Providers returns available providers configuration
func (h *Handler) Providers(w http.ResponseWriter, r *http.Request) {
	if h.config == nil {
		respondError(w, http.StatusInternalServerError, "configuration not available")
		return
	}

	providers := h.config.AvailableProviders()
	providers = h.filterDashboardProviders(providers)

	if h.config.HasMultipleProviders() {
		providers = append(providers, "both")
	}
	providers = orderDashboardProviders(providers, h.loadDashboardProvidersOrder())
	labels := h.loadDashboardProviderLabels()
	current := ""
	if len(providers) > 0 {
		current = providers[0]
	}

	// Check if a specific provider was requested
	if reqProvider := r.URL.Query().Get("provider"); reqProvider != "" {
		reqProvider = strings.ToLower(reqProvider)
		for _, p := range providers {
			if p == reqProvider {
				current = p
				break
			}
		}
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"providers":       providers,
		"provider_labels": providerTabLabelsMap(providers, labels),
		"current":         current,
	})
}
