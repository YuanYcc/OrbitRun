import { authFetch } from '../api/http.js';
import { invalidateSettingsData } from '../api/settings.js';
import { renderMarkup } from '../dom.js';
import { showSettingsFeedback } from './feedback.js';
import { ensureTimezoneOption, updateBrowserDefaultTimezoneText } from './fields.js';
import { syncDashboardTabOrderFromDOM } from './tabs.js';
import { collectWebhookSettings } from './webhook.js';
import { State } from '../state.js';
import { refreshTimezoneSensitiveText } from '../time/picker.js';
import { normalizeTz } from '../time/timezone.js';

function gatherSettings() {
  const settings = {};

  // SMTP
  const smtpHost = document.getElementById('smtp-host');
  if (smtpHost) {
    settings.smtp = {
      host: smtpHost.value.trim(),
      port: parseInt(document.getElementById('smtp-port')?.value) || 587,
      protocol: document.getElementById('smtp-protocol')?.value || 'auto',
      username: document.getElementById('smtp-username')?.value.trim() || '',
      password: document.getElementById('smtp-password')?.value || '',
      from_address: document.getElementById('smtp-from-address')?.value.trim() || '',
      from_name: document.getElementById('smtp-from-name')?.value.trim() || '',
      to: document.getElementById('smtp-to')?.value.trim() || '',
    };
  }

  // Notifications
  const warningInput = document.getElementById('threshold-warning');
  if (warningInput) {
    const overrides = [];
    document.querySelectorAll('.settings-override-row').forEach(row => {
      const quota = row.querySelector('.override-quota')?.value;
      const provider = row.querySelector('.override-provider')?.value;
      const w = parseFloat(row.querySelector('.override-warning')?.value);
      const c = parseFloat(row.querySelector('.override-critical')?.value);
      const isAbs = row.querySelector('.override-is-absolute')?.value === 'true';
      const disableWarning = !(row.querySelector('.override-enable-warning')?.checked ?? true);
      const disableCrit = !(row.querySelector('.override-enable-critical')?.checked ?? true);
      const disableReset = !(row.querySelector('.override-enable-reset')?.checked ?? true);
      if (quota && !isNaN(w) && !isNaN(c)) {
        overrides.push({ quota_key: quota, provider: provider || '', warning: w, critical: c, is_absolute: isAbs, disable_reset: disableReset, disable_warning: disableWarning, disable_critical: disableCrit });
      }
    });

    settings.notifications = {
      warning_threshold: parseFloat(warningInput.value) || 80,
      critical_threshold: parseFloat(document.getElementById('threshold-critical')?.value) || 95,
      notify_warning: document.getElementById('notify-warning')?.checked ?? true,
      notify_critical: document.getElementById('notify-critical')?.checked ?? true,
      notify_reset: document.getElementById('notify-reset')?.checked ?? true,
      notify_auth_error: document.getElementById('notify-auth-error')?.checked ?? false,
      notify_reset_credit_expiry: document.getElementById('notify-reset-credit-expiry')?.checked ?? true,
      notify_repeat: document.getElementById('notify-repeat')?.checked ?? false,
      cooldown_minutes: parseInt(document.getElementById('notify-cooldown')?.value) || 30,
      channels: {
        email: document.getElementById('channel-email')?.checked ?? true,
        push: document.getElementById('channel-push')?.checked ?? true,
        webhook: document.getElementById('channel-webhook')?.checked ?? false,
      },
      overrides: overrides,
    };
  }

  const webhook = collectWebhookSettings();
  if (webhook) settings.webhook = webhook;

  // Provider visibility
  const toggles = document.querySelectorAll('#provider-toggles input[type="checkbox"]');
  if (toggles.length > 0) {
    const vis = {};
    toggles.forEach(t => {
      const prov = t.dataset.provider;
      const role = t.dataset.role;
      if (prov === 'api-integrations' || role === 'api-integrations-dashboard') return;
      if (!vis[prov]) vis[prov] = {};
      vis[prov][role] = t.checked;
    });
    settings.provider_visibility = vis;
  }

  settings.api_integrations_visibility = {
    dashboard: State.apiIntegrationsVisibility?.dashboard !== false,
  };

  // Dashboard tab order + custom labels (from Settings → Providers list)
  syncDashboardTabOrderFromDOM();
  settings.dashboard_providers_order = Array.isArray(State.dashboardProvidersOrder)
    ? State.dashboardProvidersOrder.slice()
    : [];
  settings.dashboard_provider_labels = (State.dashboardProviderLabels && typeof State.dashboardProviderLabels === 'object')
    ? { ...State.dashboardProviderLabels }
    : {};

  // Timezone
  const tzSelect = document.getElementById('settings-timezone');
  if (tzSelect) {
    settings.timezone = normalizeTz(tzSelect.value);
  }

  // Auto refresh OAuth tokens (coding harness credentials)
  const autoRefresh = document.getElementById('settings-auto-refresh-tokens');
  if (autoRefresh) {
    settings.auto_refresh_tokens = !!autoRefresh.checked;
  }

  // Global display mode goes under provider_settings.global. Other provider
  // settings (API keys, tokens, etc.) are still saved via the per-provider
  // modal because the server strips sensitive keys from the GET response;
  // including them here would clobber them with empty strings on save. The
  // backend deep-merges provider_settings, so writing only `global` is safe.
  const displayModeSelect = document.getElementById('settings-display-mode');
  if (displayModeSelect && displayModeSelect.value) {
    settings.provider_settings = settings.provider_settings || {};
    settings.provider_settings.global = { display_mode: displayModeSelect.value };
  }

  // Per-provider settings (API keys, tokens, etc.) are saved via the provider
  // settings modal (saveProviderSettings), NOT through the general settings
  // save. Including them here would overwrite sensitive keys with empty
  // strings since the server strips them from GET responses for security.

  const menubarShell = document.getElementById('menubar-settings-shell');
  if (menubarShell && !menubarShell.hidden) {
    settings.menubar = {
      enabled: document.getElementById('menubar-enabled')?.checked ?? true,
      default_view: document.getElementById('menubar-default-view')?.value || 'standard',
      refresh_seconds: parseInt(document.getElementById('menubar-refresh')?.value, 10) || 60,
      warning_percent: parseInt(document.getElementById('menubar-warning')?.value, 10) || 70,
      critical_percent: parseInt(document.getElementById('menubar-critical')?.value, 10) || 90,
      providers_order: [...State.menubarProviderOrder],
      visible_providers: [...State.menubarVisibleProviders],
      status_display: State.menubarStatusDisplay ? JSON.parse(JSON.stringify(State.menubarStatusDisplay)) : { mode: 'multi_provider', selected_quotas: [] },
    };
  }

  return settings;
}

export function setupSettingsSave() {
  const saveBtn = document.getElementById('settings-save-btn');
  const feedback = document.getElementById('settings-feedback');
  if (!saveBtn) return;

  saveBtn.addEventListener('click', async () => {
    saveBtn.disabled = true;
    saveBtn.textContent = 'Saving...';
    if (feedback) { feedback.hidden = true; }

    let settings;
    try {
      settings = gatherSettings();
    } catch (e) {
      showSettingsFeedback(feedback, e.message || 'Invalid settings.', 'error');
      saveBtn.disabled = false;
      renderMarkup(saveBtn, '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg> Save Settings');
      return;
    }

    // Client-side validation
    if (settings.notifications) {
      if (settings.notifications.warning_threshold >= settings.notifications.critical_threshold) {
        showSettingsFeedback(feedback, 'Warning threshold must be less than critical threshold.', 'error');
        saveBtn.disabled = false;
        renderMarkup(saveBtn, '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg> Save Settings');
        return;
      }
    }
    if (settings.menubar) {
      if (settings.menubar.warning_percent >= settings.menubar.critical_percent) {
        showSettingsFeedback(feedback, 'Menubar warning threshold must be less than critical threshold.', 'error');
        saveBtn.disabled = false;
        renderMarkup(saveBtn, '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg> Save Settings');
        return;
      }
    }

    try {
      invalidateSettingsData();
      const resp = await authFetch('/api/settings', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(settings),
      });
      const data = await resp.json();
      if (!resp.ok) {
        showSettingsFeedback(feedback, data.error || 'Failed to save settings.', 'error');
      } else {
        if (Object.prototype.hasOwnProperty.call(data, 'timezone')) {
          State.activeTimezone = normalizeTz(data.timezone || '');
          const tzSelect = document.getElementById('settings-timezone');
          if (tzSelect) {
            ensureTimezoneOption(tzSelect, State.activeTimezone);
            tzSelect.value = State.activeTimezone;
          }
          updateBrowserDefaultTimezoneText();
          refreshTimezoneSensitiveText();
        }
        if (data.provider_visibility) State.providerVisibility = data.provider_visibility;
        if (data.api_integrations_visibility) State.apiIntegrationsVisibility = data.api_integrations_visibility;
        if (Array.isArray(data.dashboard_providers_order)) {
          State.dashboardProvidersOrder = data.dashboard_providers_order.slice();
        }
        if (data.dashboard_provider_labels && typeof data.dashboard_provider_labels === 'object') {
          State.dashboardProviderLabels = { ...data.dashboard_provider_labels };
        }
        showSettingsFeedback(feedback, 'Settings saved successfully. Reload the dashboard to apply tab order and names.', 'success');
      }
    } catch (e) {
      showSettingsFeedback(feedback, 'Network error. Please try again.', 'error');
    } finally {
      saveBtn.disabled = false;
      renderMarkup(saveBtn, '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg> Save Settings');
    }
  });
}
