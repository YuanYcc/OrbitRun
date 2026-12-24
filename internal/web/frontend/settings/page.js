import { authFetch } from '../api/http.js';
import { reportDashboardError } from '../errors.js';
import {
  ensureTimezoneOption,
  populateTimezoneSelect,
  setVal,
  updateBrowserDefaultTimezoneText,
} from './fields.js';
import { populateMenubarProviderOrder } from './menubar.js';
import { addOverrideRow, setupOverrides } from './overrides.js';
import { setupSettingsPassword } from './password.js';
import { setupProviderReload, setupProviderSettingsModal } from './provider-save.js';
import { populateProviderToggles } from './providers.js';
import { setupPushNotifications } from './push.js';
import { setupSettingsSave } from './save.js';
import { setupSMTPTest } from './smtp.js';
import { populateDashboardTabOrder } from './tabs.js';
import { loadWebhookSettings, setupWebhookTest, syncWebhookConfigVisibility } from './webhook.js';
import { State } from '../state.js';
import { normalizeTz } from '../time/timezone.js';

// ═══════════════════════════════════════════
// SETTINGS PAGE
// ═══════════════════════════════════════════

export function isSettingsPage() {
  return window.location.pathname === '/settings';
}

export async function initSettingsPage() {
  setupSettingsTabs();
  // The password form does not depend on loaded settings. Wire it before the
  // awaits below, or a click during a slow load silently does nothing.
  setupSettingsPassword();
  await setupMenubarSettings();
  populateTimezoneSelect();
  await loadSettings();
  setupSettingsSave();
  setupProviderReload();
  setupProviderSettingsModal();
  setupSMTPTest();
  setupWebhookTest();
  setupPushNotifications();
  setupThresholdSliders();
  setupOverrides();
  // Signals that every settings control is wired (used by the e2e suite).
  document.querySelector('.settings-page')?.setAttribute('data-ready', 'true');
}

function activateSettingsTab(tabName) {
  const nextTab = document.querySelector(`.settings-tab[data-tab="${tabName}"]`);
  if (!nextTab || nextTab.hidden) return;
  nextTab.click();
}

function setupSettingsTabs() {
  const tabs = document.querySelectorAll(".settings-tab");
  if (location.hash === "#providers") queueMicrotask(() => activateSettingsTab("providers"));
  const panels = document.querySelectorAll(".settings-panel");
  tabs.forEach((tab) => {
    tab.addEventListener("click", () => {
      const target = tab.dataset.tab;
      tabs.forEach((t) => {
        t.classList.remove("active");
        t.setAttribute("aria-selected", "false");
      });
      panels.forEach((p) => {
        p.classList.remove("active");
        p.hidden = true;
      });
      tab.classList.add("active");
      tab.setAttribute("aria-selected", "true");
      const panel = document.getElementById("panel-" + target);
      if (panel) {
        panel.classList.add("active");
        panel.hidden = false;
      }
    });
  });
}

function setupThresholdSliders() {
  // Warning threshold
  const wSlider = document.getElementById('threshold-warning-slider');
  const wInput = document.getElementById('threshold-warning');
  if (wSlider && wInput) {
    wSlider.addEventListener('input', () => { wInput.value = wSlider.value; });
    wInput.addEventListener('input', () => { wSlider.value = wInput.value; });
  }
  // Critical threshold
  const cSlider = document.getElementById('threshold-critical-slider');
  const cInput = document.getElementById('threshold-critical');
  if (cSlider && cInput) {
    cSlider.addEventListener('input', () => { cInput.value = cSlider.value; });
    cInput.addEventListener('input', () => { cSlider.value = cInput.value; });
  }
}

async function loadCapabilities() {
  try {
    const resp = await authFetch('/api/capabilities');
    if (!resp.ok) return null;
    return await resp.json();
  } catch (e) {
    return null;
  }
}

async function setupMenubarSettings() {
  const tab = document.querySelector('.settings-tab[data-tab="menubar"]');
  const panel = document.getElementById('panel-menubar');
  const settingsShell = document.getElementById('menubar-settings-shell');
  const orderShell = document.getElementById('menubar-order-shell');
  const divider = document.getElementById('menubar-order-divider');
  if (!tab || !panel) return;

  const caps = await loadCapabilities();
  State.menubarCapabilities = caps;

  const isMac = caps && caps.platform === 'darwin';
  if (!isMac) {
    tab.hidden = true;
    panel.hidden = true;
    if (tab.classList.contains('active')) activateSettingsTab('general');
    return;
  }

  tab.hidden = false;
  const supported = !!caps.menubar_supported;
  if (settingsShell) settingsShell.hidden = !supported;
  if (orderShell) orderShell.hidden = !supported;
  if (divider) divider.hidden = !supported;
}

async function loadSettings() {
  try {
    const resp = await authFetch('/api/settings');
    if (!resp.ok) return;
    const data = await resp.json();

    // Timezone
    const tzSelect = document.getElementById('settings-timezone');
    if (tzSelect) {
      const savedTimezone = normalizeTz(data.timezone || '');
      ensureTimezoneOption(tzSelect, savedTimezone);
      tzSelect.value = savedTimezone;
      State.activeTimezone = savedTimezone;
      updateBrowserDefaultTimezoneText();
    }

    // Auto refresh OAuth tokens (default on)
    const autoRefresh = document.getElementById('settings-auto-refresh-tokens');
    if (autoRefresh) {
      autoRefresh.checked = data.auto_refresh_tokens !== false;
    }

    // SMTP
    if (data.smtp) {
      const s = data.smtp;
      setVal('smtp-host', s.host);
      setVal('smtp-port', s.port);
      if (s.protocol) {
        setVal('smtp-protocol', s.protocol);
      }
      setVal('smtp-username', s.username);
      setVal('smtp-from-address', s.from_address);
      setVal('smtp-from-name', s.from_name);
      setVal('smtp-to', s.to);
      if (s.password_set) {
        const pwdInput = document.getElementById('smtp-password');
        if (pwdInput) pwdInput.placeholder = '********** (saved)';
      }
    }

    // Notifications
    if (data.notifications) {
      const n = data.notifications;
      setVal('threshold-warning', n.warning_threshold);
      setVal('threshold-warning-slider', n.warning_threshold);
      setVal('threshold-critical', n.critical_threshold);
      setVal('threshold-critical-slider', n.critical_threshold);
      const warnCheck = document.getElementById('notify-warning');
      const critCheck = document.getElementById('notify-critical');
      const resetCheck = document.getElementById('notify-reset');
      if (warnCheck) warnCheck.checked = n.notify_warning !== false;
      if (critCheck) critCheck.checked = n.notify_critical !== false;
      if (resetCheck) resetCheck.checked = n.notify_reset !== false;
      const authErrorCheck = document.getElementById('notify-auth-error');
      if (authErrorCheck) authErrorCheck.checked = !!n.notify_auth_error;
      // Absent means the default (on) for the reset-credit expiry warning.
      const resetCreditCheck = document.getElementById('notify-reset-credit-expiry');
      if (resetCreditCheck) resetCreditCheck.checked = n.notify_reset_credit_expiry !== false;
      const repeatCheck = document.getElementById('notify-repeat');
      if (repeatCheck) repeatCheck.checked = !!n.notify_repeat;
      setVal('notify-cooldown', n.cooldown_minutes || 30);
      // Load channel preferences
      if (n.channels) {
        const emailToggle = document.getElementById('channel-email');
        const pushToggle = document.getElementById('channel-push');
        const webhookToggle = document.getElementById('channel-webhook');
        if (emailToggle) emailToggle.checked = n.channels.email !== false;
        if (pushToggle) pushToggle.checked = n.channels.push !== false;
        // Webhook defaults off: it only works once an endpoint is configured.
        if (webhookToggle) webhookToggle.checked = n.channels.webhook === true;
      }
      syncWebhookConfigVisibility();
      // Load overrides
      if (n.overrides && n.overrides.length > 0) {
        n.overrides.forEach(o => addOverrideRow(o.quota_key, o.provider, o.warning, o.critical, o.is_absolute, o.disable_reset, o.disable_warning, o.disable_critical));
      }
    }

    // Webhook settings
    loadWebhookSettings(data.webhook);

    // Provider settings - store in State for modal use
    State.providerSettings = data.provider_settings || {};
    State.providerEnvDefaults = data.provider_env_defaults || {};
    State.apiIntegrationsVisibility = data.api_integrations_visibility || { dashboard: true };

    // Global display mode (persisted under provider_settings.global.display_mode)
    const displayModeSelect = document.getElementById('settings-display-mode');
    if (displayModeSelect) {
      const globalSettings = State.providerSettings.global || {};
      displayModeSelect.value = (globalSettings.display_mode === 'available') ? 'available' : 'usage';
    }

    // Dashboard tab order + custom labels
    State.dashboardProvidersOrder = Array.isArray(data.dashboard_providers_order)
      ? data.dashboard_providers_order.slice()
      : [];
    State.dashboardProviderLabels = (data.dashboard_provider_labels && typeof data.dashboard_provider_labels === 'object')
      ? { ...data.dashboard_provider_labels }
      : {};

    // Provider visibility + dynamic provider status
    await populateProviderToggles(data.provider_visibility || {});
    await populateDashboardTabOrder();
    await populateMenubarSettings(data.menubar || {});
  } catch (e) {
    reportDashboardError('loadSettings', e);
  }
}

async function populateMenubarSettings(data) {
  const caps = State.menubarCapabilities || await loadCapabilities();
  State.menubarCapabilities = caps;
  if (!caps || caps.platform !== 'darwin') return;

  const settings = data || {};
  const shell = document.getElementById('menubar-settings-shell');
  if (shell && shell.hidden) return;

  const enabled = document.getElementById('menubar-enabled');
  const defaultView = document.getElementById('menubar-default-view');
  const refresh = document.getElementById('menubar-refresh');
  const warning = document.getElementById('menubar-warning');
  const critical = document.getElementById('menubar-critical');

  if (enabled) enabled.checked = settings.enabled !== false;
  if (defaultView && settings.default_view) {
    defaultView.value = settings.default_view === 'detailed' ? 'detailed' : 'standard';
  }
  if (refresh && settings.refresh_seconds) refresh.value = String(settings.refresh_seconds);
  if (warning && settings.warning_percent != null) warning.value = settings.warning_percent;
  if (critical && settings.critical_percent != null) critical.value = settings.critical_percent;

  State.menubarProviderOrder = Array.isArray(settings.providers_order) ? settings.providers_order.slice() : [];
  State.menubarVisibleProviders = Array.isArray(settings.visible_providers) ? settings.visible_providers.slice() : [];
  State.menubarStatusDisplay = settings.status_display && typeof settings.status_display === 'object'
    ? JSON.parse(JSON.stringify(settings.status_display))
    : { mode: 'multi_provider', selected_quotas: [] };
  await populateMenubarProviderOrder();
}
