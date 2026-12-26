import { API_BASE, authFetch } from '../api/http.js';
import { getSettingsData, invalidateSettingsData } from '../api/settings.js';
import { renderMarkup } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { syncCodexAutoStartBadges } from '../providers/codex.js';
import { providerSettingsConfig } from './catalog.js';
import { showSettingsFeedback } from './feedback.js';
import { closeProviderSettingsModal } from './provider-dialog.js';
import { populateProviderToggles } from './providers.js';
import { populateDashboardTabOrder } from './tabs.js';
import { State } from '../state.js';

async function saveProviderSettings() {
  const modal = document.getElementById('provider-settings-modal');
  if (!modal || modal.hidden) return;

  const providerKey = modal.dataset.providerKey;
  const config = providerSettingsConfig[providerKey];
  if (!config || config.fields.length === 0) { closeProviderSettingsModal(); return; }

  // Snapshot current values so we can tell which fields actually changed and
  // whether any changed field requires a daemon restart (fields flagged
  // noRestart apply live).
  const baseline = (State.providerSettings && State.providerSettings[providerKey]) || {};

  const feedbackEl = document.getElementById('provider-settings-feedback');
  const saveBtn = document.getElementById('provider-settings-save');
  if (saveBtn) { saveBtn.disabled = true; saveBtn.textContent = 'Saving...'; }

  // Gather values from the modal form
  const provData = {};
  config.fields.forEach(f => {
    const el = document.getElementById(`ps-${providerKey}-${f.id}`);
    if (!el) return;

    if (f.type === 'password' && f.sensitive) {
      const clearBox = document.getElementById(`ps-${providerKey}-${f.id}-clear`);
      if (clearBox && clearBox.checked) {
        // Explicit clear: the backend removes the stored credential.
        provData[`clear_${f.id}`] = true;
      } else if (el.value) {
        // Only include if user typed a new value; blank means keep.
        provData[f.id] = el.value;
      }
    } else if (f.type === 'number') {
      provData[f.id] = parseInt(el.value, 10) || f.default || 0;
    } else {
      provData[f.id] = el.value.trim();
    }
  });

  // A toggle that follows .env and still shows the .env value is left out,
  // so it keeps following .env. Saving it would pin today's .env value and
  // ignore a later .env change.
  const envDefaults = (State.providerEnvDefaults && State.providerEnvDefaults[providerKey]) || {};
  Object.keys(envDefaults).forEach(id => {
    const unsaved = baseline[id] === undefined || baseline[id] === '';
    if (unsaved && provData[id] === envDefaults[id]) delete provData[id];
  });

  try {
    const payload = { provider_settings: { [providerKey]: provData } };
    invalidateSettingsData();
    const res = await authFetch(`${API_BASE}/api/settings`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (!res.ok) {
      const errData = await res.json().catch(() => ({}));
      throw new Error(errData.error || 'Save failed');
    }
    const data = await res.json();
    // Determine restart requirement from the fields the user actually changed.
    let anyChange = false;
    let restartNeeded = false;
    config.fields.forEach(f => {
      if (provData[`clear_${f.id}`] === true) {
        // An explicit clear always removes a credential.
        anyChange = true;
        if (!f.noRestart) restartNeeded = true;
        return;
      }
      if (!(f.id in provData)) return;
      const changed = (f.type === 'password' && f.sensitive)
        ? true // sensitive fields are only present when newly typed
        : String(provData[f.id]) !== String(baseline[f.id] === undefined ? ((modal._effectiveDefaults || {})[f.id] ?? f.default ?? '') : baseline[f.id]);
      if (!changed) return;
      anyChange = true;
      if (!f.noRestart) restartNeeded = true;
    });
    // Update local state with returned settings
    if (data.provider_settings) {
      State.providerSettings = data.provider_settings;
    } else {
      // Merge locally
      if (!State.providerSettings) State.providerSettings = {};
      State.providerSettings[providerKey] = provData;
    }
    // OpenCode and Mistral build a fresh agent on restart, so a credential or
    // enable change applies without a daemon restart. Every other provider
    // keeps its startup-built agent, so those changes need one.
    if (restartNeeded && (providerKey === 'opencode' || providerKey === 'mistral')) restartNeeded = false;
    const savedMsg = !anyChange
      ? 'Settings saved.'
      : (restartNeeded
        ? 'Settings saved. Restart daemon to apply changes.'
        : 'Settings saved. Changes apply automatically - no restart needed.');
    // Reflect live-applied changes (e.g. Codex auto-start badges) immediately.
    if (providerKey === 'codex') syncCodexAutoStartBadges();
    showSettingsFeedback(feedbackEl, savedMsg, 'success');
    setTimeout(closeProviderSettingsModal, 1200);
  } catch (e) {
    showSettingsFeedback(feedbackEl, e.message || 'Failed to save settings.', 'error');
  } finally {
    if (saveBtn) { saveBtn.disabled = false; renderMarkup(saveBtn, '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg> Save'); }
  }
}

export function setupProviderSettingsModal() {
  const modal = document.getElementById('provider-settings-modal');
  if (!modal) return;

  const closeBtn = document.getElementById('provider-settings-close');
  const cancelBtn = document.getElementById('provider-settings-cancel');
  const saveBtn = document.getElementById('provider-settings-save');

  if (closeBtn) closeBtn.addEventListener('click', closeProviderSettingsModal);
  if (cancelBtn) cancelBtn.addEventListener('click', closeProviderSettingsModal);
  if (saveBtn) saveBtn.addEventListener('click', saveProviderSettings);

  // Close on overlay click
  modal.addEventListener('click', (e) => {
    if (e.target === modal) closeProviderSettingsModal();
  });

  // Close on Escape
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !modal.hidden) closeProviderSettingsModal();
  });
}

export function setupProviderReload() {
  const section = document.getElementById('panel-providers');
  const fields = document.getElementById('provider-toggles');
  if (!section || !fields) return;
  if (document.getElementById('providers-reload-btn')) return;

  const wrap = document.createElement('div');
  wrap.className = 'settings-actions';
  renderMarkup(wrap, `
    <button class="settings-test-btn" id="providers-reload-btn" type="button">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M23 4v6h-6"/><path d="M1 20v-6h6"/><path d="M3.51 9a9 9 0 0 1 14.13-3.36L23 10"/><path d="M20.49 15a9 9 0 0 1-14.13 3.36L1 14"/></svg>
      Reload Providers From .env
    </button>
    <span class="settings-test-result" id="providers-reload-result"></span>
  `);
  section.querySelector('.settings-section')?.appendChild(wrap);

  const btn = document.getElementById('providers-reload-btn');
  const result = document.getElementById('providers-reload-result');
  if (!btn) return;

  btn.addEventListener('click', async () => {
    btn.disabled = true;
    btn.textContent = 'Reloading...';
    if (result) {
      result.textContent = '';
      result.className = 'settings-test-result';
    }
    try {
      const res = await authFetch(`${API_BASE}/api/providers/reload`, { method: 'POST' });
      const data = await res.json();
      if (!res.ok || !data.success) {
        if (result) {
          result.textContent = (data && data.error) || 'Reload failed.';
          result.className = 'settings-test-result error';
        }
      } else {
        await populateProviderToggles(State.providerVisibility || {});
        await populateDashboardTabOrder();
        // The reload can change .env toggle defaults (auto-start), which the
        // provider dialogs compare against when saving; fetch them again.
        invalidateSettingsData();
        try {
          const fresh = await getSettingsData();
          if (fresh) State.providerEnvDefaults = fresh.provider_env_defaults || {};
        } catch (_) { reportDashboardError('setupProviderReload', _); }
        if (result) {
          result.textContent = 'Provider configuration reloaded.';
          result.className = 'settings-test-result success';
        }
      }
    } catch (e) {
      if (result) {
        result.textContent = 'Network error.';
        result.className = 'settings-test-result error';
      }
    } finally {
      btn.disabled = false;
      renderMarkup(btn, '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M23 4v6h-6"/><path d="M1 20v-6h6"/><path d="M3.51 9a9 9 0 0 1 14.13-3.36L23 10"/><path d="M20.49 15a9 9 0 0 1-14.13 3.36L1 14"/></svg> Reload Providers From .env');
    }
  });
}
