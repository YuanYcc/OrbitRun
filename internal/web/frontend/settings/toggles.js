import { API_BASE, authFetch } from '../api/http.js';
import { invalidateSettingsData } from '../api/settings.js';
import { renderAllProvidersView } from '../combined/view.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { uiString } from '../i18n.js';
import { getAPIIntegrationsStatusMeta, ingestLabel } from '../integrations/health.js';
import { providerSettingsConfig } from './catalog.js';
import { showSettingsFeedback } from './feedback.js';
import { openProviderSettingsModal } from './provider-dialog.js';
import { populateDashboardTabOrder, syncDashboardTabOrderFromDOM } from './tabs.js';
import { State, getCurrentProvider } from '../state.js';

function providerStatusBadge(configured, autoDetectable, isPolling) {
  if (!configured) {
    return autoDetectable ? '<span class="badge" data-i18n="settings.provider.autodetect">' + escapeHTML(uiString("settings.provider.autodetect","Auto-detect")) + '</span>' : '<span class="badge" data-i18n="settings.provider.unconfigured">' + escapeHTML(uiString("settings.provider.unconfigured","Not configured")) + '</span>';
  }
  if (isPolling) {
    return '<span class="badge" data-i18n="settings.provider.polling">' + escapeHTML(uiString("settings.provider.polling","Polling")) + '</span>';
  }
  return '<span class="badge" data-i18n="ingest.idle">' + escapeHTML(uiString("ingest.idle","Idle")) + '</span>';
}

function updateProviderVisibilityState(provider, role, enabled) {
  if (!State.providerVisibility || typeof State.providerVisibility !== 'object') {
    State.providerVisibility = {};
  }
  if (!State.providerVisibility[provider] || typeof State.providerVisibility[provider] !== 'object') {
    State.providerVisibility[provider] = {};
  }
  State.providerVisibility[provider][role] = enabled;
}

export function createProviderToggleRow({ key, name, desc, vis, configured, autoDetectable, isPolling, isDeleted }) {
  const row = document.createElement("div");
  row.className = "settings-toggle-row settings-toggle-row-dual";
  const badge = isDeleted ? '<span class="status-badge deleted" style="background:var(--md-error,#b3261e);color:#fff;padding:2px 8px;border-radius:12px;font-size:0.7rem;margin-left:8px">Deleted</span>' : providerStatusBadge(configured, autoDetectable, isPolling);
  const telemetryDisabled = isDeleted ? 'disabled title="Telemetry unavailable - profile deleted"' : "";
  const isSubProfile = key.includes(":");
  const baseKey = isSubProfile ? key.split(":")[0] : key;
  const hasSettings = !isSubProfile && providerSettingsConfig[baseKey] != null;
  const gearHTML = hasSettings ? `
    <button class="provider-settings-btn" data-provider-key="${escapeHTML(baseKey)}" title="Configure ${escapeHTML(name)}" aria-label="Configure ${escapeHTML(name)}">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <circle cx="12" cy="12" r="3"/>
        <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>
      </svg>
    </button>` : '<div class="settings-toggle-gear-slot" aria-hidden="true"></div>';
  renderMarkup(row, `
  <div class="settings-toggle-info">
    <div class="settings-toggle-label">${escapeHTML(name)} ${badge}</div>
    <div class="settings-toggle-sublabel">${/usage tracking$/i.test(desc || "") ? escapeHTML(uiString("settings.provider.usage", "{name} usage tracking").replace("{name}", name)) : escapeHTML(desc || "")}</div>
  </div>
  <div class="settings-toggle-group">
    <div class="settings-toggle-item">
      <div class="settings-toggle-item-label" data-i18n="settings.provider.telemetry">${escapeHTML(uiString("settings.provider.telemetry","Telemetry"))}</div>
      <label class="settings-toggle" title="${isDeleted ? "Telemetry unavailable - profile deleted" : "Track usage data in background"}">
        <input type="checkbox" data-provider="${escapeHTML(key)}" data-role="polling" ${vis.polling !== false && !isDeleted ? "checked" : ""} ${telemetryDisabled}>
        <span class="settings-toggle-track"></span>
      </label>
    </div>
    <div class="settings-toggle-item">
      <div class="settings-toggle-item-label" data-i18n="settings.provider.dashboard">${escapeHTML(uiString("settings.provider.dashboard","Dashboard"))}</div>
      <label class="settings-toggle" title="${isDeleted ? "Show historical data" : "Show as individual tab"}">
        <input type="checkbox" data-provider="${escapeHTML(key)}" data-role="dashboard" ${vis.dashboard !== false ? "checked" : ""}>
        <span class="settings-toggle-track"></span>
      </label>
    </div>
    ${gearHTML}
  </div>
`);
  const lifecycle = State.providerVisibility?.[baseKey];
  if (lifecycle?.trashed || lifecycle?.hidden) {
    row.querySelector('.settings-toggle-sublabel').textContent = uiString('platform.locked','Restore this platform first.');
    row.querySelectorAll('input[data-role]').forEach(el => {
      if (lifecycle.trashed || el.dataset.role === 'dashboard') el.disabled = true;
    });
  }
  row.querySelectorAll('input[type="checkbox"]').forEach((cb) => {
    cb.addEventListener("change", async (event) => {
      const input = event.target;
      const provider = input.dataset.provider;
      const role = input.dataset.role;
      const enabled = input.checked;
      const feedback = document.getElementById("settings-feedback");
      input.disabled = true;
      try {
        const payload = { provider };
        payload[role] = enabled;
        const res = await authFetch(`${API_BASE}/api/providers/toggle`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload)
        });
        const data = await res.json();
        if (!res.ok || data.success === false) {
          input.checked = !enabled;
          const msg = data && data.message ? data.message : "Failed to update provider.";
          showSettingsFeedback(feedback, `${name}: ${msg}`, "error");
          return;
        }
        updateProviderVisibilityState(provider, role, enabled);
        if (provider.startsWith("codex:")) {
          updateProviderVisibilityState("codex", role, enabled);
        }
        showSettingsFeedback(feedback, `${name} ${role} ${enabled ? "enabled" : "disabled"}.`, "success");
        if (role === "dashboard") {
          syncDashboardTabOrderFromDOM();
          await populateDashboardTabOrder();
        }
        if (getCurrentProvider() === "both" && role === "polling") {
          renderAllProvidersView();
        }
      } catch (e) {
        input.checked = !enabled;
        showSettingsFeedback(document.getElementById("settings-feedback"), `${name}: Network error.`, "error");
      } finally {
        input.disabled = false;
      }
    });
  });
  const gearBtn = row.querySelector(".provider-settings-btn");
  if (gearBtn) {
    gearBtn.addEventListener("click", async (e) => {
      e.stopPropagation();
      await openProviderSettingsModal(gearBtn.dataset.providerKey);
    });
  }
  return row;
}

export function createAPIIntegrationsToggleRow(visibility, health) {
  const row = document.createElement("div");
  row.className = "settings-toggle-row settings-toggle-row-dual";
  const statusMeta = getAPIIntegrationsStatusMeta(health);
  renderMarkup(row, `
  <div class="settings-toggle-info">
    <div class="settings-toggle-label"><span data-i18n="workspace.api">${escapeHTML(uiString("workspace.api","API Integrations"))}</span> <span class="badge">${statusMeta.label}</span></div>
    <div class="settings-toggle-sublabel" data-i18n="ingest.descSettings">${ingestLabel("descSettings","Import usage from local JSONL files written by your integrations.")}</div>
  </div>
  <div class="settings-toggle-group">
    <div class="settings-toggle-item" aria-hidden="true"></div>
    <div class="settings-toggle-item">
      <div class="settings-toggle-item-label" data-i18n="settings.provider.dashboard">${escapeHTML(uiString("settings.provider.dashboard","Dashboard"))}</div>
      <label class="settings-toggle" title="Show as a dedicated dashboard tab">
        <input type="checkbox" data-provider="api-integrations" data-role="api-integrations-dashboard" ${visibility?.dashboard ?? true ? "checked" : ""}>
        <span class="settings-toggle-track"></span>
      </label>
    </div>
    <div class="settings-toggle-gear-slot" aria-hidden="true"></div>
  </div>
`);
  row.querySelector('input[type="checkbox"]')?.addEventListener("change", async (event) => {
    const input = event.target;
    const enabled = input.checked;
    const feedback = document.getElementById("settings-feedback");
    input.disabled = true;
    try {
      invalidateSettingsData();
      const res = await authFetch(`${API_BASE}/api/settings`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ api_integrations_visibility: { dashboard: enabled } })
      });
      const data = await res.json();
      if (!res.ok) {
        input.checked = !enabled;
        showSettingsFeedback(feedback, data.error || "Failed to update API Integrations visibility.", "error");
        return;
      }
      State.apiIntegrationsVisibility = data.api_integrations_visibility || { dashboard: enabled };
      syncDashboardTabOrderFromDOM();
      await populateDashboardTabOrder();
      showSettingsFeedback(feedback, `API Integrations dashboard ${enabled ? "enabled" : "disabled"}.`, "success");
    } catch (e) {
      input.checked = !enabled;
      showSettingsFeedback(feedback, "API Integrations visibility update failed.", "error");
    } finally {
      input.disabled = false;
    }
  });
  return row;
}
