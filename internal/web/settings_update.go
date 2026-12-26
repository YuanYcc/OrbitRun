package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/menubar"
	"github.com/onllm-dev/onwatch/v2/internal/notify"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// emailRegex validates email addresses.
var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// UpdateSettings updates settings from JSON body (partial updates supported).
func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	// Every settings write can reshape cached dashboard answers (hidden
	// insights are filtered server-side, timezone and toggles format them),
	// so drop them however this request ends.
	defer h.responses.invalidateAll()
	if r.Method != http.MethodPut {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Limit request body size to 64KB
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)

	var body map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		// Check if error is due to MaxBytesReader limit exceeded
		if err.Error() == "http: request body too large" {
			respondError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		respondError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	if h.store == nil {
		respondError(w, http.StatusInternalServerError, "store not available")
		return
	}

	result := map[string]interface{}{}

	if _, visibility := body["provider_visibility"]; visibility || body["provider_settings"] != nil {
		h.platformMu.Lock()
		defer h.platformMu.Unlock()
	}
	// Handle timezone
	if raw, ok := body["timezone"]; ok {
		var tz string
		if err := json.Unmarshal(raw, &tz); err != nil {
			respondError(w, http.StatusBadRequest, "invalid timezone value")
			return
		}
		if tz != "" {
			if _, err := time.LoadLocation(tz); err != nil {
				respondError(w, http.StatusBadRequest, fmt.Sprintf("invalid timezone: %s", tz))
				return
			}
		}
		if err := h.store.SetSetting("timezone", tz); err != nil {
			h.logger.Error("failed to save timezone setting", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save setting")
			return
		}
		result["timezone"] = tz
	}

	// Handle auto_refresh_tokens (OAuth refresh of coding-harness credentials)
	if raw, ok := body["auto_refresh_tokens"]; ok {
		var enabled bool
		if err := json.Unmarshal(raw, &enabled); err != nil {
			respondError(w, http.StatusBadRequest, "invalid auto_refresh_tokens value")
			return
		}
		val := "true"
		if !enabled {
			val = "false"
		}
		if err := h.store.SetSetting(store.SettingAutoRefreshTokens, val); err != nil {
			h.logger.Error("failed to save auto_refresh_tokens setting", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save setting")
			return
		}
		result["auto_refresh_tokens"] = enabled
	}

	// Handle hidden_insights
	if raw, ok := body["hidden_insights"]; ok {
		var keys []string
		if err := json.Unmarshal(raw, &keys); err != nil {
			respondError(w, http.StatusBadRequest, "invalid hidden_insights value")
			return
		}
		if keys == nil {
			keys = []string{}
		}
		hiddenJSON, encoded := h.encodeForStorage(w, keys)
		if !encoded {
			return
		}
		if err := h.store.SetSetting("hidden_insights", string(hiddenJSON)); err != nil {
			h.logger.Error("failed to save hidden_insights setting", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save setting")
			return
		}
		result["hidden_insights"] = keys
	}

	// Handle SMTP settings
	if raw, ok := body["smtp"]; ok {
		var smtp struct {
			Host        string `json:"host"`
			Port        int    `json:"port"`
			Protocol    string `json:"protocol"`
			Username    string `json:"username"`
			Password    string `json:"password"`
			FromAddress string `json:"from_address"`
			FromName    string `json:"from_name"`
			To          string `json:"to"`
		}
		if err := json.Unmarshal(raw, &smtp); err != nil {
			respondError(w, http.StatusBadRequest, "invalid smtp value")
			return
		}
		// Validate
		if smtp.Port < 0 || smtp.Port > 65535 {
			respondError(w, http.StatusBadRequest, "SMTP port must be between 1 and 65535")
			return
		}
		validProtocols := map[string]bool{"auto": true, "tls": true, "starttls": true, "none": true, "": true}
		if !validProtocols[smtp.Protocol] {
			respondError(w, http.StatusBadRequest, "SMTP protocol must be auto, tls, starttls, or none")
			return
		}
		if smtp.FromAddress != "" && !emailRegex.MatchString(smtp.FromAddress) {
			respondError(w, http.StatusBadRequest, "invalid from address")
			return
		}
		if smtp.To != "" {
			for _, addr := range strings.Split(smtp.To, ",") {
				addr = strings.TrimSpace(addr)
				if addr != "" && !emailRegex.MatchString(addr) {
					respondError(w, http.StatusBadRequest, fmt.Sprintf("invalid recipient address: %s", addr))
					return
				}
			}
		}

		// A blank password keeps the stored value byte for byte. The dashboard
		// never receives the password, so every save that does not retype it
		// arrives blank. The stored value is already ciphertext (bare
		// notify.Encrypt output, with no "enc:" prefix), so it must not be
		// encrypted again: each extra layer reached the mail server as the
		// password ("500 5.5.2 Line too long").
		if smtp.Password == "" {
			var existing map[string]interface{}
			if !h.readSettingsForUpdate(w, "smtp", &existing) {
				return
			}
			if pwd, ok := existing["password"].(string); ok {
				smtp.Password = pwd
			}
		} else {
			// A typed password is always plaintext: encrypt it exactly once.
			if h.sessions == nil {
				respondError(w, http.StatusServiceUnavailable, "cannot encrypt SMTP password before authentication is configured")
				return
			}
			encryptionKey := DeriveEncryptionKey(h.sessions.PasswordHash(), nil)
			encryptedPass, err := notify.Encrypt(smtp.Password, encryptionKey)
			if err != nil {
				h.logger.Error("failed to encrypt SMTP password", "error", err)
				respondError(w, http.StatusInternalServerError, "failed to encrypt SMTP password")
				return
			}
			smtp.Password = encryptedPass
		}

		smtpJSON, encoded := h.encodeForStorage(w, smtp)
		if !encoded {
			return
		}
		if err := h.store.SetSetting("smtp", string(smtpJSON)); err != nil {
			h.logger.Error("failed to save SMTP settings", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save SMTP settings")
			return
		}
		result["smtp"] = "saved"

		// Reconfigure SMTP mailer with new settings
		if h.notifier != nil {
			if err := h.notifier.ConfigureSMTP(); err != nil {
				h.logger.Error("failed to reconfigure SMTP after settings update", "error", err)
			}
		}
	}

	// Handle notification settings
	if raw, ok := body["notifications"]; ok {
		var notif struct {
			WarningThreshold        float64 `json:"warning_threshold"`
			CriticalThreshold       float64 `json:"critical_threshold"`
			NotifyWarning           bool    `json:"notify_warning"`
			NotifyCritical          bool    `json:"notify_critical"`
			NotifyReset             bool    `json:"notify_reset"`
			NotifyAuthError         bool    `json:"notify_auth_error"`
			NotifyResetCreditExpiry *bool   `json:"notify_reset_credit_expiry"`
			NotifyRepeat            bool    `json:"notify_repeat"`
			CooldownMinutes         int     `json:"cooldown_minutes"`
			// Channels is a pointer so an omitted value keeps the stored
			// selection instead of silently resetting every channel to off.
			Channels  *notify.NotificationChannels `json:"channels,omitempty"`
			Overrides []struct {
				QuotaKey       string  `json:"quota_key"`
				Provider       string  `json:"provider"`
				Warning        float64 `json:"warning"`
				Critical       float64 `json:"critical"`
				IsAbsolute     bool    `json:"is_absolute"`
				DisableReset   bool    `json:"disable_reset"`
				DisableWarning bool    `json:"disable_warning"`
				DisableCrit    bool    `json:"disable_critical"`
			} `json:"overrides"`
		}
		if err := json.Unmarshal(raw, &notif); err != nil {
			respondError(w, http.StatusBadRequest, "invalid notifications value")
			return
		}
		// Validate thresholds
		if notif.WarningThreshold < 0 || notif.WarningThreshold > 100 {
			respondError(w, http.StatusBadRequest, "warning threshold must be between 0 and 100")
			return
		}
		if notif.CriticalThreshold < 0 || notif.CriticalThreshold > 100 {
			respondError(w, http.StatusBadRequest, "critical threshold must be between 0 and 100")
			return
		}
		if notif.WarningThreshold >= notif.CriticalThreshold {
			respondError(w, http.StatusBadRequest, "warning threshold must be less than critical threshold")
			return
		}
		if notif.CooldownMinutes < 1 {
			notif.CooldownMinutes = 1
		}
		// Validate per-quota overrides
		for _, o := range notif.Overrides {
			if o.IsAbsolute {
				if o.Warning < 0 || o.Critical < 0 {
					respondError(w, http.StatusBadRequest, "absolute threshold values must be >= 0")
					return
				}
			} else {
				if o.Warning < 0 || o.Warning > 100 || o.Critical < 0 || o.Critical > 100 {
					respondError(w, http.StatusBadRequest, "percentage threshold values must be between 0 and 100")
					return
				}
			}
		}

		// Preserve the stored channel selection and the reset-credit toggle
		// when the client omits them. The reset-credit warning defaults on when
		// it has never been saved.
		if notif.Channels == nil || notif.NotifyResetCreditExpiry == nil {
			var existing struct {
				Channels                *notify.NotificationChannels `json:"channels"`
				NotifyResetCreditExpiry *bool                        `json:"notify_reset_credit_expiry"`
			}
			if !h.readSettingsForUpdate(w, "notifications", &existing) {
				return
			}
			if notif.Channels == nil {
				notif.Channels = existing.Channels
			}
			if notif.NotifyResetCreditExpiry == nil {
				notif.NotifyResetCreditExpiry = existing.NotifyResetCreditExpiry
			}
		}

		notifJSON, encoded := h.encodeForStorage(w, notif)
		if !encoded {
			return
		}
		if err := h.store.SetSetting("notifications", string(notifJSON)); err != nil {
			h.logger.Error("failed to save notification settings", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save notification settings")
			return
		}
		result["notifications"] = "saved"

		// Reload notifier if available
		if h.notifier != nil {
			if err := h.notifier.Reload(); err != nil {
				h.logger.Error("failed to reload notifier after notification update", "error", err)
			}
		}
	}

	// Handle webhook settings. The stored blob is notify.WebhookConfig, the same
	// shape the engine reloads, so there is a single definition to keep in sync.
	if raw, ok := body["webhook"]; ok {
		var wh notify.WebhookConfig
		if err := json.Unmarshal(raw, &wh); err != nil {
			respondError(w, http.StatusBadRequest, "invalid webhook value")
			return
		}

		// An empty URL disables the channel; anything else must be a usable endpoint.
		wh.URL = strings.TrimSpace(wh.URL)
		if wh.URL != "" {
			if err := notify.ValidateWebhookURL(wh.URL); err != nil {
				respondError(w, http.StatusBadRequest, err.Error())
				return
			}
		}

		if err := validateWebhookHeaders(wh.Headers); err != nil {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}

		if wh.TimeoutSeconds < 0 || wh.TimeoutSeconds > maxWebhookTimeoutSeconds {
			respondError(w, http.StatusBadRequest, fmt.Sprintf("webhook timeout must be between 0 and %d seconds (0 uses the default)", maxWebhookTimeoutSeconds))
			return
		}
		if wh.Retries < 0 || wh.Retries > maxWebhookRetries {
			respondError(w, http.StatusBadRequest, fmt.Sprintf("webhook retries must be between 0 and %d", maxWebhookRetries))
			return
		}

		// A blank token keeps the stored one: the UI never echoes it back.
		if wh.BearerToken == "" {
			var existing map[string]interface{}
			if !h.readSettingsForUpdate(w, "webhook", &existing) {
				return
			}
			if token, ok := existing["bearer_token"].(string); ok {
				wh.BearerToken = token
			}
		}

		// Encrypt the token at rest, keyed off the admin password hash.
		if wh.BearerToken != "" && !notify.IsEncryptedValue(wh.BearerToken) {
			if h.sessions == nil {
				respondError(w, http.StatusServiceUnavailable, "cannot encrypt webhook token before authentication is configured")
				return
			}
			encryptionKey := DeriveEncryptionKey(h.sessions.PasswordHash(), nil)
			encrypted, err := notify.EncryptForStorage(wh.BearerToken, encryptionKey)
			if err != nil {
				h.logger.Error("failed to encrypt webhook bearer token", "error", err)
				respondError(w, http.StatusInternalServerError, "failed to encrypt webhook token")
				return
			}
			wh.BearerToken = encrypted
		}

		webhookJSON, encoded := h.encodeForStorage(w, wh)
		if !encoded {
			return
		}
		if err := h.store.SetSetting("webhook", string(webhookJSON)); err != nil {
			h.logger.Error("failed to save webhook settings", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save webhook settings")
			return
		}
		result["webhook"] = "saved"

		// Reconfigure the live sender with the new settings
		if h.notifier != nil {
			if err := h.notifier.ConfigureWebhook(); err != nil {
				h.logger.Error("failed to reconfigure webhook after settings update", "error", err)
			}
		}
	}

	// Handle provider visibility
	if raw, ok := body["provider_visibility"]; ok {
		var vis map[string]map[string]bool
		if err := json.Unmarshal(raw, &vis); err != nil {
			respondError(w, http.StatusBadRequest, "invalid provider_visibility value")
			return
		}
		current, err := h.readVisibility()
		if err != nil {
			respondError(w, 500, "cannot read platform settings")
			return
		}
		mergeVisibility(current, vis)
		vis = current
		if err := h.saveProviderVisibility(vis); err != nil {
			h.logger.Error("failed to save provider visibility settings", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save provider visibility settings")
			return
		}
		if h.agentManager != nil {
			for _, p := range providerCatalog() {
				enabled := h.providerPollingEnabled(p.Key, vis)
				if enabled && h.isProviderConfigured(p.Key) {
					if err := h.agentManager.Start(p.Key); err != nil {
						h.logger.Warn("provider start skipped after settings update", "provider", p.Key, "error", err)
					}
				} else {
					h.agentManager.Stop(p.Key)
				}
			}
		}
		result["provider_visibility"] = vis
	}

	// Dashboard tab order (Settings → Providers drag-and-drop)
	if raw, ok := body["dashboard_providers_order"]; ok {
		var order []string
		if err := json.Unmarshal(raw, &order); err != nil {
			respondError(w, http.StatusBadRequest, "invalid dashboard_providers_order value")
			return
		}
		if err := h.saveDashboardProvidersOrder(order); err != nil {
			h.logger.Error("failed to save dashboard provider order", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save dashboard provider order")
			return
		}
		result["dashboard_providers_order"] = h.loadDashboardProvidersOrder()
	}

	// Custom dashboard tab labels
	if raw, ok := body["dashboard_provider_labels"]; ok {
		var labels map[string]string
		if err := json.Unmarshal(raw, &labels); err != nil {
			respondError(w, http.StatusBadRequest, "invalid dashboard_provider_labels value")
			return
		}
		if err := h.saveDashboardProviderLabels(labels); err != nil {
			h.logger.Error("failed to save dashboard provider labels", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save dashboard provider labels")
			return
		}
		result["dashboard_provider_labels"] = h.loadDashboardProviderLabels()
	}

	if raw, ok := body["api_integrations_visibility"]; ok {
		var vis map[string]bool
		if err := json.Unmarshal(raw, &vis); err != nil {
			respondError(w, http.StatusBadRequest, "invalid api_integrations_visibility value")
			return
		}
		if vis == nil {
			vis = map[string]bool{}
		}
		normalized := map[string]bool{
			"dashboard": true,
		}
		if dashboard, exists := vis["dashboard"]; exists {
			normalized["dashboard"] = dashboard
		}
		if err := h.saveAPIIntegrationsVisibility(normalized); err != nil {
			h.logger.Error("failed to save API integrations visibility settings", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save API integrations visibility settings")
			return
		}
		result["api_integrations_visibility"] = normalized
	}

	// Handle menubar settings
	if raw, ok := body["menubar"]; ok {
		var settings menubar.Settings
		if err := json.Unmarshal(raw, &settings); err != nil {
			respondError(w, http.StatusBadRequest, "invalid menubar value")
			return
		}
		normalized := settings.Normalize()
		normalized.DefaultView = normalizeMenubarView(string(normalized.DefaultView), menubar.ViewStandard)
		if err := h.saveMenubarSettings(normalized); err != nil {
			h.logger.Error("failed to save menubar settings", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save menubar settings")
			return
		}
		h.triggerMenubarRefresh()
		result["menubar"] = normalized
	}

	// Handle provider-specific settings
	if raw, ok := body["provider_settings"]; ok {
		var provSettings map[string]interface{}
		if err := json.Unmarshal(raw, &provSettings); err != nil {
			respondError(w, http.StatusBadRequest, "invalid provider_settings value")
			return
		}
		// Never merge into a partially decoded map. A failed read could
		// otherwise turn an unrelated UI edit into a credential deletion.
		existing := make(map[string]interface{})
		if !h.readSettingsForUpdate(w, "provider_settings", &existing) {
			return
		}
		if existing == nil {
			existing = make(map[string]interface{})
		}
		if len(provSettings) == 0 {
			stripProviderSecrets(existing)
			result["provider_settings"] = existing
			respondJSON(w, http.StatusOK, result)
			return
		}
		// Snapshot the stored settings before merging so change detection can
		// compare each incoming value against what was there. The UI sends
		// every non-password field on every save, so presence alone is not a
		// change; only a different value requires a restart.
		storedSettings := cloneProviderSettings(existing)
		if p, ok := provSettings["moonshot"].(map[string]interface{}); ok {
			if region, _ := p["region"].(string); region != "" {
				if region != "cn" && region != "global" {
					respondError(w, http.StatusBadRequest, "invalid Kimi API region")
					return
				}
				old, _ := storedSettings["moonshot"].(map[string]interface{})
				if old["region"] != region {
					key, _ := p["api_key"].(string)
					if strings.TrimSpace(key) == "" {
						respondError(w, http.StatusBadRequest, "Changing the Kimi API region requires a new API key for that region.")
						return
					}
				}
			}
		}
		clearedFields := applyProviderSettingClearFlags(provSettings)
		for k, v := range provSettings {
			newMap, newOK := v.(map[string]interface{})
			existingMap, existOK := existing[k].(map[string]interface{})
			if newOK && existOK {
				// Merge fields: new values override, missing keys preserved. A
				// blank value that was not explicitly cleared is "unchanged" -
				// the UI always sends plain text fields, so a blank
				// workspace_id/browser_profile must not wipe a stored or .env
				// value. Only an explicit clear writes "" and records a
				// "<field>_cleared" marker so apply knows the empty value is
				// intentional (and a legacy bare "" is not).
				for fk, fv := range newMap {
					if s, ok := fv.(string); ok && s == "" {
						if !clearedFields[k][fk] {
							continue
						}
						setProviderSettingClearMarker(existingMap, fk, true)
						existingMap[fk] = fv
						continue
					}
					setProviderSettingClearMarker(existingMap, fk, false)
					existingMap[fk] = fv
				}
				existing[k] = existingMap
			} else {
				// A provider not yet stored: record clear markers so a cleared
				// field is not mistaken for a legacy blank value on apply.
				if newOK {
					for fk := range clearedFields[k] {
						setProviderSettingClearMarker(newMap, fk, true)
					}
				}
				existing[k] = v
			}
		}
		// Sanitize known enum fields before persisting
		sanitizeProviderSettings(existing)
		merged, encoded := h.encodeForStorage(w, existing)
		if !encoded {
			return
		}
		if err := h.store.SetSetting("provider_settings", string(merged)); err != nil {
			h.logger.Error("failed to save provider settings", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save provider settings")
			return
		}
		updatedProviders := make([]string, 0, len(provSettings))
		for name := range provSettings {
			updatedProviders = append(updatedProviders, name)
		}
		sort.Strings(updatedProviders)
		h.logger.Info("Provider settings updated", "providers", updatedProviders)
		// Keys and enable flags just saved must reach the runtime without a
		// daemon restart: re-apply them to the live config and start, stop or
		// restart the affected provider agents. Only providers whose factory
		// builds a fresh agent (opencode, mistral) are restarted at runtime,
		// and only when a restart-requiring field actually changed value - the
		// UI resends every field, so a no-op or display-only save must not
		// disrupt a healthy agent (nor re-run Mistral's browser cookie import).
		h.reconcileProviderAgents(updatedProviders, providerSettingsNeedRestart(provSettings, storedSettings, clearedFields))
		// Invalidate only after the live config reflects the save. A build
		// that starts in between would otherwise carry the new generation but
		// read the old provider/credential state, and cache it for the whole
		// freshness window.
		h.invalidateMenubarSnapshot()
		// Strip sensitive fields before returning to client
		stripProviderSecrets(existing)
		result["provider_settings"] = existing
	}

	respondJSON(w, http.StatusOK, result)
}
