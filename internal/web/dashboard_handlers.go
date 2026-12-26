package web

import (
	"net/http"
	"strings"
	"time"
)

// SettingsPage renders the settings page.
func (h *Handler) SettingsPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]interface{}{
		"Title":        "Settings",
		"Version":      h.version,
		"BasePath":     h.getBasePath(),
		"Experimental": h.experimental(),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	data["DesktopUI"], data["DesktopLanguage"] = h.desktopUI, h.desktopLanguage()
	data["DesktopAppearance"] = h.desktopAppearance()
	h.firstPaint(data, r)
	if err := h.settingsTmpl.ExecuteTemplate(w, "layout.html", data); err != nil {
		h.logger.Error("failed to render settings template", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

// Dashboard renders the main dashboard page
func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	providers := []string{}
	currentProvider := ""
	providerLabels := map[string]string{}
	hasTools := false
	toolsVisible := false
	if h.config != nil {
		providers = h.buildDashboardProviderTabs()
		providerLabels = providerTabLabelsMap(providers, h.loadDashboardProviderLabels())
		hasTools = h.config.APIIntegrationsEnabled
		toolsVisible = hasTools && h.apiIntegrationsDashboardVisible()
		if len(providers) > 0 {
			currentProvider = providers[0]
		}
		// Allow overriding via query param
		if reqProvider := r.URL.Query().Get("provider"); reqProvider != "" {
			reqProvider = strings.ToLower(reqProvider)
			for _, p := range providers {
				if p == reqProvider {
					currentProvider = reqProvider
					break
				}
			}
		}
	}

	hasVisibleProvider := func(name string) bool {
		for _, p := range providers {
			if p == name {
				return true
			}
		}
		return false
	}

	hasSynthetic := hasVisibleProvider("synthetic")
	hasZai := hasVisibleProvider("zai")
	hasAnthropic := hasVisibleProvider("anthropic")
	hasCopilot := hasVisibleProvider("copilot")
	hasCodex := hasVisibleProvider("codex")
	hasAntigravity := hasVisibleProvider("antigravity")
	hasMiniMax := hasVisibleProvider("minimax")
	hasAlibaba := hasVisibleProvider("alibaba")
	hasToolsVisible := hasVisibleProvider("api-integrations")
	data := map[string]interface{}{
		"Title":           "Dashboard",
		"PlatformView":    h.platformView(h.providerVisibilityMap()),
		"Providers":       providers,
		"ProviderLabels":  providerLabels,
		"CurrentProvider": currentProvider,
		"RequestedAPI":    strings.EqualFold(r.URL.Query().Get("provider"), "api-integrations"),
		"Version":         h.version,
		"HasSynthetic":    hasSynthetic,
		"HasZai":          hasZai,
		"HasAnthropic":    hasAnthropic,
		"HasCopilot":      hasCopilot,
		"HasCodex":        hasCodex,
		"HasAntigravity":  hasAntigravity,
		"HasMiniMax":      hasMiniMax,
		"HasAlibaba":      hasAlibaba,
		"HasTools":        hasToolsVisible,
		"ToolsVisible":    toolsVisible,
		"PollIntervalSec": h.getPollIntervalSec(),
		"BasePath":        h.getBasePath(),
		"Experimental":    h.experimental(),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	data["DesktopUI"], data["DesktopLanguage"] = h.desktopUI, h.desktopLanguage()
	data["DesktopAppearance"] = h.desktopAppearance()
	h.firstPaint(data, r)
	h.emimapDashboard(data)
	if err := h.dashboardTmpl.ExecuteTemplate(w, "layout.html", data); err != nil {
		h.logger.Error("failed to render dashboard template", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

// Metrics serves the Prometheus /metrics endpoint. It delegates to the shared
// promhttp handler after refreshing values from the store; the promhttp
// handler owns Content-Type negotiation and error reporting.
func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	h.metrics.Handler(h.store, h.config.PollInterval).ServeHTTP(w, r)
}

// CheckUpdate checks for available updates (GET /api/update/check).
func (h *Handler) CheckUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if h.updater == nil {
		respondError(w, http.StatusServiceUnavailable, "updater not configured")
		return
	}
	info, err := h.updater.Check()
	if err != nil {
		h.logger.Error("update check failed", "error", err)
		respondError(w, http.StatusInternalServerError, "update check failed")
		return
	}
	respondJSON(w, http.StatusOK, info)
}

// ApplyUpdate downloads and applies an update (POST /api/update/apply).
func (h *Handler) ApplyUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if h.updater == nil {
		respondError(w, http.StatusServiceUnavailable, "updater not configured")
		return
	}
	if err := h.updater.Apply(); err != nil {
		h.logger.Error("update apply failed", "error", err)
		// Return generic error message to prevent information leakage
		respondError(w, http.StatusInternalServerError, "update failed")
		return
	}
	respondJSON(w, http.StatusOK, map[string]string{"status": "updated"})

	// Schedule restart after response is flushed
	go func() {
		time.Sleep(1 * time.Second)
		if err := h.updater.Restart(); err != nil {
			h.logger.Error("restart after update failed", "error", err)
		}
	}()
}
