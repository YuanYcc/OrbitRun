import { API_BASE, authFetch } from '../api/http.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { mistralIntroHTML } from '../providers/mistral.js';
import { isProviderConfigured, providerSettingsConfig } from './catalog.js';
import { State } from '../state.js';
import { hideDetailModal, showDetailModal } from '../ui/modal.js';

export async function openProviderSettingsModal(providerKey) {
  const config = providerSettingsConfig[providerKey];
  if (!config) return;

  const modal = document.getElementById('provider-settings-modal');
  const titleEl = document.getElementById('provider-settings-title');
  const bodyEl = document.getElementById('provider-settings-body');
  const feedbackEl = document.getElementById('provider-settings-feedback');
  if (!modal || !bodyEl) return;

  titleEl.textContent = config.title + ' Settings';
  if (feedbackEl) { feedbackEl.hidden = true; feedbackEl.textContent = ''; }

  const saved = (State.providerSettings && State.providerSettings[providerKey]) || {};

  // A field shows its default when nothing is saved. Mistral's on/off switch
  // must show the real state instead: Mistral can be switched on from .env,
  // and showing "Disabled" there would switch it off on the next save.
  const effectiveDefaults = {};
  if (providerKey === 'mistral' && saved.enabled === undefined) {
    effectiveDefaults.enabled = (await isProviderConfigured('mistral')) ? 'true' : 'false';
  }
  // A toggle that can also be set in .env (ANTHROPIC_AUTO_START_5H) shows the
  // .env state until the dashboard saves its own value.
  const envDefaults = (State.providerEnvDefaults && State.providerEnvDefaults[providerKey]) || {};
  Object.keys(envDefaults).forEach(id => {
    if (saved[id] === undefined || saved[id] === '') effectiveDefaults[id] = envDefaults[id];
  });
  modal._effectiveDefaults = effectiveDefaults;

  // Build fields HTML (shared for non-Codex providers)
  let buildFieldsHTML = () => {
    if (config.fields.length === 0) {
      return `<p style="color:var(--text-secondary);font-size:var(--text-label);margin:0">${escapeHTML(config.desc)}</p>`;
    }
    let html = `<p style="color:var(--text-secondary);font-size:var(--text-label);margin:0 0 20px">${escapeHTML(config.desc)}</p>`;
    html += '<div class="settings-fields">';
    config.fields.forEach(f => {
      html += '<div class="settings-field">';
      html += `<label for="ps-${escapeHTML(providerKey)}-${escapeHTML(f.id)}">${escapeHTML(f.label)}</label>`;

      if (f.type === 'select') {
        html += `<select id="ps-${escapeHTML(providerKey)}-${escapeHTML(f.id)}" class="settings-input">`;
        f.options.forEach(o => {
          const sel = (saved[f.id] || effectiveDefaults[f.id] || f.default) === o.value ? ' selected' : '';
          html += `<option value="${escapeHTML(o.value)}"${sel}>${escapeHTML(o.text)}</option>`;
        });
        html += '</select>';
      } else if (f.type === 'number') {
        const val = saved[f.id] != null ? saved[f.id] : f.default;
        html += `<input type="number" id="ps-${escapeHTML(providerKey)}-${escapeHTML(f.id)}" class="settings-input" min="${escapeHTML(f.min || '')}" max="${escapeHTML(f.max || '')}" value="${escapeHTML(val)}" />`;
      } else if (f.type === 'password') {
        const isSet = saved[f.id + '_set'] === true;
        const placeholder = isSet ? 'Key is configured - leave blank to keep' : (f.placeholder || '');
        html += `<input type="password" id="ps-${escapeHTML(providerKey)}-${escapeHTML(f.id)}" class="settings-input" placeholder="${escapeHTML(placeholder)}" autocomplete="off" />`;
        if (isSet) {
          // A blank password means "keep". Clearing is a distinct action, sent
          // as clear_<field> so the backend removes the stored credential and
          // stops the agent.
          html += `<label class="settings-clear-field"><input type="checkbox" id="ps-${escapeHTML(providerKey)}-${escapeHTML(f.id)}-clear" data-clear-field="${escapeHTML(f.id)}" /> Clear saved value</label>`;
        }
      } else {
        const val = saved[f.id] || '';
        html += `<input type="text" id="ps-${escapeHTML(providerKey)}-${escapeHTML(f.id)}" class="settings-input" value="${escapeHTML(val)}" placeholder="${escapeHTML(f.placeholder || '')}" />`;
      }

      if (f.hint) {
        html += `<span class="settings-field-hint">${escapeHTML(f.hint)}</span>`;
      }
      html += '</div>';
    });
    html += '</div>';
    return html;
  };

  // For Codex, include profile management section
  if (providerKey === 'codex') {
    let profilesHTML = '<div class="codex-modal-profiles"><h4 style="margin:0 0 12px;font-size:var(--text-label);color:var(--text-secondary)">Saved Profiles</h4>';
    profilesHTML += '<div id="codex-profiles-list">Loading...</div>';
    profilesHTML += '</div>';

    // Build the full body with profiles section first, then settings fields
    renderMarkup(bodyEl, profilesHTML + buildFieldsHTML());

    // Fetch and render profiles
    const profilesList = document.getElementById('codex-profiles-list');
    try {
      const res = await authFetch(`${API_BASE}/api/codex/profiles`);
      if (res.ok) {
        const data = await res.json();
        // The API keeps soft-deleted accounts (with deletedAt) so history stays
        // attributable; they have no profile file left to refresh or delete.
        const profiles = (Array.isArray(data.profiles) ? data.profiles : []).filter(profile => !profile.deletedAt);
        if (profiles.length === 0) {
          renderMarkup(profilesList, '<p style="color:var(--text-secondary);font-size:var(--text-label);margin:0">No profiles saved. Save your first profile using the CLI: <code>onwatch codex profile save &lt;name&gt;</code></p>');
        } else {
          let html = '';
          profiles.forEach(profile => {
            html += `<div class="codex-profile-item" style="display:flex;align-items:center;justify-content:space-between;padding:8px 0;border-bottom:1px solid var(--border-light)">`;
            html += `<div>`;
            html += `<div style="font-weight:500">${escapeHTML(profile.name)}</div>`;
            html += `<div style="font-size:var(--text-caption);color:var(--text-secondary)">Active</div>`;
            html += `</div>`;
            html += `<div style="display:flex;gap:8px">`;
            html += `<button class="codex-profile-action-btn" data-action="refresh" data-name="${escapeHTML(profile.name)}" title="Refresh from current auth.json" style="padding:4px 8px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer">Refresh</button>`;
            html += `<button class="codex-profile-action-btn" data-action="delete" data-name="${escapeHTML(profile.name)}" title="Delete profile" style="padding:4px 8px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer;color:var(--md-error,#b3261e)">Delete</button>`;
            html += `</div></div>`;
          });
          renderMarkup(profilesList, html);

          // Attach event handlers to profile action buttons
          profilesList.querySelectorAll('.codex-profile-action-btn').forEach(btn => {
            btn.addEventListener('click', async (e) => {
              const action = btn.dataset.action;
              const name = btn.dataset.name;
              btn.disabled = true;
              btn.textContent = '...';
              try {
                const url = action === 'refresh'
                  ? `${API_BASE}/api/codex/profiles?refresh=${encodeURIComponent(name)}`
                  : `${API_BASE}/api/codex/profiles?name=${encodeURIComponent(name)}`;
                const res = await authFetch(url, {
                  method: action === 'refresh' ? 'POST' : 'DELETE',
                });
                if (res.ok) {
                  // Refresh the profiles list
                  await openProviderSettingsModal('codex');
                } else {
                  const errData = await res.json().catch(() => ({}));
                  alert(`${action === 'refresh' ? 'Refresh' : 'Delete'} failed: ${errData.error || res.statusText}`);
                  btn.disabled = false;
                  btn.textContent = action === 'refresh' ? 'Refresh' : 'Delete';
                }
              } catch (err) {
                alert(`${action === 'refresh' ? 'Refresh' : 'Delete'} failed: ${err.message}`);
                btn.disabled = false;
                btn.textContent = action === 'refresh' ? 'Refresh' : 'Delete';
              }
            });
          });
        }
      } else {
        renderMarkup(profilesList, '<p style="color:var(--text-secondary);font-size:var(--text-label)">Failed to load profiles</p>');
      }
    } catch (e) {
      renderMarkup(profilesList, '<p style="color:var(--text-secondary);font-size:var(--text-label)">Failed to load profiles</p>');
    }
  } else if (providerKey === 'minimax') {
    // MiniMax: account management UI (fully UI-driven, unlike Codex file-based profiles)
    let accountsHTML = '<div class="minimax-modal-accounts">';
    accountsHTML += '<p style="color:var(--text-secondary);font-size:var(--text-label);margin:0 0 16px">' + escapeHTML(config.desc) + '</p>';
    accountsHTML += '<div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:12px">';
    accountsHTML += '<h4 style="margin:0;font-size:var(--text-label);color:var(--text-secondary)">Accounts</h4>';
    accountsHTML += '<button id="minimax-add-account-btn" style="padding:4px 12px;font-size:var(--text-caption);background:var(--md-primary,#6750a4);color:#fff;border:none;border-radius:4px;cursor:pointer">+ Add Account</button>';
    accountsHTML += '</div>';
    accountsHTML += '<div id="minimax-accounts-list">Loading...</div>';
    accountsHTML += '<div id="minimax-add-form" hidden style="margin-top:12px;padding:12px;border:1px solid var(--border);border-radius:8px;background:var(--surface-inset)">';
    accountsHTML += '<div class="settings-fields">';
    accountsHTML += '<div class="settings-field"><label for="minimax-new-name">Account Name</label><input type="text" id="minimax-new-name" class="settings-input" placeholder="e.g. work, personal" /></div>';
    accountsHTML += '<div class="settings-field"><label for="minimax-new-key">API Key</label><input type="password" id="minimax-new-key" class="settings-input" placeholder="MiniMax API key" autocomplete="off" /></div>';
    accountsHTML += '<div class="settings-field"><label for="minimax-new-region">Region</label><select id="minimax-new-region" class="settings-input"><option value="global">Global</option><option value="cn">China</option></select></div>';
    accountsHTML += '</div>';
    accountsHTML += '<div style="display:flex;gap:8px;margin-top:8px">';
    accountsHTML += '<button id="minimax-save-new-btn" style="padding:4px 12px;font-size:var(--text-caption);background:var(--md-primary,#6750a4);color:#fff;border:none;border-radius:4px;cursor:pointer">Save</button>';
    accountsHTML += '<button id="minimax-cancel-new-btn" style="padding:4px 12px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer">Cancel</button>';
    accountsHTML += '</div></div>';
    accountsHTML += '</div>';

    renderMarkup(bodyEl, accountsHTML);

    // Wire add button
    const addBtn = document.getElementById('minimax-add-account-btn');
    const addForm = document.getElementById('minimax-add-form');
    if (addBtn && addForm) {
      addBtn.addEventListener('click', () => { addForm.hidden = false; addBtn.hidden = true; });
      document.getElementById('minimax-cancel-new-btn')?.addEventListener('click', () => { addForm.hidden = true; addBtn.hidden = false; });
      document.getElementById('minimax-save-new-btn')?.addEventListener('click', async () => {
        const name = document.getElementById('minimax-new-name')?.value?.trim();
        const apiKey = document.getElementById('minimax-new-key')?.value?.trim();
        const region = document.getElementById('minimax-new-region')?.value || 'global';
        if (!name) { alert('Account name is required'); return; }
        try {
          const res = await authFetch(`${API_BASE}/api/minimax/accounts`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ name, api_key: apiKey, region }),
          });
          if (res.ok) {
            await openProviderSettingsModal('minimax');
          } else {
            const err = await res.json().catch(() => ({}));
            alert('Failed to create account: ' + (err.error || res.statusText));
          }
        } catch (e) { alert('Failed to create account: ' + e.message); }
      });
    }

    // Fetch and render accounts
    const accountsList = document.getElementById('minimax-accounts-list');
    try {
      const res = await authFetch(`${API_BASE}/api/minimax/accounts`);
      if (res.ok) {
        const data = await res.json();
        const accounts = Array.isArray(data.accounts) ? data.accounts : [];
        if (accounts.length === 0) {
          renderMarkup(accountsList, '<p style="color:var(--text-secondary);font-size:var(--text-label);margin:0">No accounts configured. Add your first MiniMax account above.</p>');
        } else {
          let html = '';
          accounts.forEach(account => {
            const isDeleted = !!account.deletedAt;
            const regionLabel = account.region === 'cn' ? 'China' : 'Global';
            html += `<div class="minimax-account-item" style="display:flex;align-items:center;justify-content:space-between;padding:10px 0;border-bottom:1px solid var(--border-light)">`;
            html += `<div style="flex:1">`;
            html += `<div style="font-weight:500">${escapeHTML(account.name)}</div>`;
            html += `<div style="font-size:var(--text-caption);color:var(--text-secondary)">${isDeleted ? 'Deleted' : regionLabel + ' - ' + (account.hasKey ? 'Key configured' : 'No key set')}</div>`;
            html += `</div>`;
            html += `<div style="display:flex;gap:8px;align-items:center">`;
            if (!isDeleted) {
              html += `<button class="minimax-acct-btn" data-action="edit" data-id="${escapeHTML(account.id)}" data-name="${escapeHTML(account.name)}" data-region="${escapeHTML(account.region || 'global')}" data-has-key="${escapeHTML(account.hasKey)}" title="Edit account" style="padding:4px 8px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer">Edit</button>`;
              html += `<button class="minimax-acct-btn" data-action="delete" data-id="${escapeHTML(account.id)}" data-name="${escapeHTML(account.name)}" title="Delete account" style="padding:4px 8px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer;color:var(--md-error,#b3261e)">Delete</button>`;
            } else {
              html += `<button class="minimax-acct-btn" data-action="restore" data-id="${escapeHTML(account.id)}" data-name="${escapeHTML(account.name)}" title="Restore account" style="padding:4px 8px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer;color:var(--accent-teal,#0d9488)">Restore</button>`;
            }
            html += `</div></div>`;
          });
          renderMarkup(accountsList, html);

          // Wire action buttons
          accountsList.querySelectorAll('.minimax-acct-btn').forEach(btn => {
            btn.addEventListener('click', async () => {
              const action = btn.dataset.action;
              const id = btn.dataset.id;
              if (action === 'delete') {
                if (!confirm(`Delete account "${btn.dataset.name}"? Historical data will be preserved.`)) return;
                btn.disabled = true; btn.textContent = '...';
                try {
                  const res = await authFetch(`${API_BASE}/api/minimax/accounts?id=${id}`, { method: 'DELETE' });
                  if (res.ok) { await openProviderSettingsModal('minimax'); }
                  else { const e = await res.json().catch(() => ({})); alert('Delete failed: ' + (e.error || res.statusText)); btn.disabled = false; btn.textContent = 'Delete'; }
                } catch (e) { alert('Delete failed: ' + e.message); btn.disabled = false; btn.textContent = 'Delete'; }
              } else if (action === 'restore') {
                btn.disabled = true; btn.textContent = '...';
                try {
                  const res = await authFetch(`${API_BASE}/api/minimax/accounts?id=${id}`, {
                    method: 'PUT',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ restore: true }),
                  });
                  if (res.ok) { await openProviderSettingsModal('minimax'); }
                  else { const e = await res.json().catch(() => ({})); alert('Restore failed: ' + (e.error || res.statusText)); btn.disabled = false; btn.textContent = 'Restore'; }
                } catch (e) { alert('Restore failed: ' + e.message); btn.disabled = false; btn.textContent = 'Restore'; }
              } else if (action === 'edit') {
                // Show inline edit form
                const item = btn.closest('.minimax-account-item');
                if (!item) return;
                const currentName = btn.dataset.name;
                const currentRegion = btn.dataset.region;
                const hasKey = btn.dataset.hasKey === 'true';
                renderMarkup(item, `<div style="width:100%">
                  <div class="settings-fields" style="gap:8px">
                    <div class="settings-field" style="margin-bottom:4px"><label style="font-size:var(--text-caption)">Name</label><input type="text" class="settings-input minimax-edit-name" value="${escapeHTML(currentName)}" /></div>
                    <div class="settings-field" style="margin-bottom:4px"><label style="font-size:var(--text-caption)">API Key</label><input type="password" class="settings-input minimax-edit-key" placeholder="${hasKey ? 'Key configured - leave blank to keep' : 'Enter API key'}" autocomplete="off" /></div>
                    <div class="settings-field" style="margin-bottom:4px"><label style="font-size:var(--text-caption)">Region</label><select class="settings-input minimax-edit-region"><option value="global"${currentRegion !== 'cn' ? ' selected' : ''}>Global</option><option value="cn"${currentRegion === 'cn' ? ' selected' : ''}>China</option></select></div>
                  </div>
                  <div style="display:flex;gap:8px;margin-top:8px">
                    <button class="minimax-edit-save" data-id="${escapeHTML(id)}" style="padding:4px 12px;font-size:var(--text-caption);background:var(--md-primary,#6750a4);color:#fff;border:none;border-radius:4px;cursor:pointer">Save</button>
                    <button class="minimax-edit-cancel" style="padding:4px 12px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer">Cancel</button>
                  </div>
                </div>`);
                item.querySelector('.minimax-edit-cancel')?.addEventListener('click', () => openProviderSettingsModal('minimax'));
                item.querySelector('.minimax-edit-save')?.addEventListener('click', async (e) => {
                  const saveBtn = e.target;
                  const newName = item.querySelector('.minimax-edit-name')?.value?.trim();
                  const newKey = item.querySelector('.minimax-edit-key')?.value?.trim();
                  const newRegion = item.querySelector('.minimax-edit-region')?.value;
                  const body = {};
                  if (newName && newName !== currentName) body.name = newName;
                  if (newKey) body.api_key = newKey;
                  if (newRegion && newRegion !== currentRegion) body.region = newRegion;
                  if (Object.keys(body).length === 0) { await openProviderSettingsModal('minimax'); return; }
                  saveBtn.disabled = true; saveBtn.textContent = '...';
                  try {
                    const res = await authFetch(`${API_BASE}/api/minimax/accounts?id=${id}`, {
                      method: 'PUT',
                      headers: { 'Content-Type': 'application/json' },
                      body: JSON.stringify(body),
                    });
                    if (res.ok) { await openProviderSettingsModal('minimax'); }
                    else { const err = await res.json().catch(() => ({})); alert('Update failed: ' + (err.error || res.statusText)); saveBtn.disabled = false; saveBtn.textContent = 'Save'; }
                  } catch (e) { alert('Update failed: ' + e.message); saveBtn.disabled = false; saveBtn.textContent = 'Save'; }
                });
              }
            });
          });
        }
      } else {
        renderMarkup(accountsList, '<p style="color:var(--text-secondary);font-size:var(--text-label)">Failed to load accounts</p>');
      }
    } catch (e) {
      renderMarkup(accountsList, '<p style="color:var(--text-secondary);font-size:var(--text-label)">Failed to load accounts</p>');
    }
  } else if (providerKey === 'alibaba') {
    // Alibaba: account management UI (cookies-based, fully UI-driven)
    let accountsHTML = '<div class="alibaba-modal-accounts">';
    accountsHTML += '<p style="color:var(--text-secondary);font-size:var(--text-label);margin:0 0 16px">' + escapeHTML(config.desc) + '</p>';
    accountsHTML += '<div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:12px">';
    accountsHTML += '<h4 style="margin:0;font-size:var(--text-label);color:var(--text-secondary)">Accounts</h4>';
    accountsHTML += '<button id="alibaba-add-account-btn" style="padding:4px 12px;font-size:var(--text-caption);background:var(--md-primary,#6750a4);color:#fff;border:none;border-radius:4px;cursor:pointer">+ Add Account</button>';
    accountsHTML += '</div>';
    accountsHTML += '<div id="alibaba-accounts-list">Loading...</div>';
    accountsHTML += '<div id="alibaba-add-form" hidden style="margin-top:12px;padding:12px;border:1px solid var(--border);border-radius:8px;background:var(--surface-inset)">';
    accountsHTML += '<div class="settings-fields">';
    accountsHTML += '<div class="settings-field"><label for="alibaba-new-name">Account Name</label><input type="text" id="alibaba-new-name" class="settings-input" placeholder="e.g. work, personal" /></div>';
    accountsHTML += '<div class="settings-field"><label for="alibaba-new-key">Session Cookies</label><textarea id="alibaba-new-key" class="settings-input" rows="4" placeholder="login_aliyunid_ticket=... (alone is enough), or a full Cookie header or Netscape cookies.txt export" autocomplete="off" spellcheck="false"></textarea></div>';
    accountsHTML += '<div class="settings-field"><label for="alibaba-new-region">Region</label><input type="text" id="alibaba-new-region" class="settings-input" value="ap-southeast-1" placeholder="ap-southeast-1" autocomplete="off" /></div>';
    accountsHTML += '</div>';
    accountsHTML += '<div style="display:flex;gap:8px;margin-top:8px">';
    accountsHTML += '<button id="alibaba-save-new-btn" style="padding:4px 12px;font-size:var(--text-caption);background:var(--md-primary,#6750a4);color:#fff;border:none;border-radius:4px;cursor:pointer">Save</button>';
    accountsHTML += '<button id="alibaba-cancel-new-btn" style="padding:4px 12px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer">Cancel</button>';
    accountsHTML += '</div></div>';
    accountsHTML += '</div>';

    renderMarkup(bodyEl, accountsHTML);

    // Wire add button
    const addBtn = document.getElementById('alibaba-add-account-btn');
    const addForm = document.getElementById('alibaba-add-form');
    if (addBtn && addForm) {
      addBtn.addEventListener('click', () => { addForm.hidden = false; addBtn.hidden = true; });
      document.getElementById('alibaba-cancel-new-btn')?.addEventListener('click', () => { addForm.hidden = true; addBtn.hidden = false; });
      document.getElementById('alibaba-save-new-btn')?.addEventListener('click', async () => {
        const name = document.getElementById('alibaba-new-name')?.value?.trim();
        const apiKey = document.getElementById('alibaba-new-key')?.value?.trim();
        const region = document.getElementById('alibaba-new-region')?.value?.trim() || 'ap-southeast-1';
        if (!name) { alert('Account name is required'); return; }
        try {
          const res = await authFetch(`${API_BASE}/api/alibaba/accounts`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ name, cookies: apiKey, region }),
          });
          if (res.ok) {
            await openProviderSettingsModal('alibaba');
          } else {
            const err = await res.json().catch(() => ({}));
            alert('Failed to create account: ' + (err.error || res.statusText));
          }
        } catch (e) { alert('Failed to create account: ' + e.message); }
      });
    }

    // Fetch and render accounts
    const accountsList = document.getElementById('alibaba-accounts-list');
    try {
      const res = await authFetch(`${API_BASE}/api/alibaba/accounts`);
      if (res.ok) {
        const data = await res.json();
        const accounts = Array.isArray(data.accounts) ? data.accounts : [];
        if (accounts.length === 0) {
          renderMarkup(accountsList, '<p style="color:var(--text-secondary);font-size:var(--text-label);margin:0">No accounts configured. Add your first Alibaba account above.</p>');
        } else {
          let html = '';
          accounts.forEach(account => {
            const isDeleted = !!account.deletedAt;
            const regionLabel = account.region || 'ap-southeast-1';
            html += `<div class="alibaba-account-item" style="display:flex;align-items:center;justify-content:space-between;padding:10px 0;border-bottom:1px solid var(--border-light)">`;
            html += `<div style="flex:1">`;
            html += `<div style="font-weight:500">${escapeHTML(account.name)}</div>`;
            html += `<div style="font-size:var(--text-caption);color:var(--text-secondary)">${isDeleted ? 'Deleted' : escapeHTML(regionLabel) + ' - ' + (account.hasCookies ? 'Cookies configured' : 'No cookies set')}</div>`;
            html += `</div>`;
            html += `<div style="display:flex;gap:8px;align-items:center">`;
            if (!isDeleted) {
              html += `<button class="alibaba-acct-btn" data-action="edit" data-id="${escapeHTML(account.id)}" data-name="${escapeHTML(account.name)}" data-region="${escapeHTML(account.region || 'ap-southeast-1')}" data-has-key="${escapeHTML(account.hasCookies)}" title="Edit account" style="padding:4px 8px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer">Edit</button>`;
              html += `<button class="alibaba-acct-btn" data-action="delete" data-id="${escapeHTML(account.id)}" data-name="${escapeHTML(account.name)}" title="Delete account" style="padding:4px 8px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer;color:var(--md-error,#b3261e)">Delete</button>`;
            } else {
              html += `<button class="alibaba-acct-btn" data-action="restore" data-id="${escapeHTML(account.id)}" data-name="${escapeHTML(account.name)}" title="Restore account" style="padding:4px 8px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer;color:var(--accent-teal,#0d9488)">Restore</button>`;
            }
            html += `</div></div>`;
          });
          renderMarkup(accountsList, html);

          // Wire action buttons
          accountsList.querySelectorAll('.alibaba-acct-btn').forEach(btn => {
            btn.addEventListener('click', async () => {
              const action = btn.dataset.action;
              const id = btn.dataset.id;
              if (action === 'delete') {
                if (!confirm(`Delete account "${btn.dataset.name}"? Historical data will be preserved.`)) return;
                btn.disabled = true; btn.textContent = '...';
                try {
                  const res = await authFetch(`${API_BASE}/api/alibaba/accounts?id=${id}`, { method: 'DELETE' });
                  if (res.ok) { await openProviderSettingsModal('alibaba'); }
                  else { const e = await res.json().catch(() => ({})); alert('Delete failed: ' + (e.error || res.statusText)); btn.disabled = false; btn.textContent = 'Delete'; }
                } catch (e) { alert('Delete failed: ' + e.message); btn.disabled = false; btn.textContent = 'Delete'; }
              } else if (action === 'restore') {
                btn.disabled = true; btn.textContent = '...';
                try {
                  const res = await authFetch(`${API_BASE}/api/alibaba/accounts?id=${id}`, {
                    method: 'PUT',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ restore: true }),
                  });
                  if (res.ok) { await openProviderSettingsModal('alibaba'); }
                  else { const e = await res.json().catch(() => ({})); alert('Restore failed: ' + (e.error || res.statusText)); btn.disabled = false; btn.textContent = 'Restore'; }
                } catch (e) { alert('Restore failed: ' + e.message); btn.disabled = false; btn.textContent = 'Restore'; }
              } else if (action === 'edit') {
                // Show inline edit form
                const item = btn.closest('.alibaba-account-item');
                if (!item) return;
                const currentName = btn.dataset.name;
                const currentRegion = btn.dataset.region;
                const hasKey = btn.dataset.hasKey === 'true';
                renderMarkup(item, `<div style="width:100%">
                  <div class="settings-fields" style="gap:8px">
                    <div class="settings-field" style="margin-bottom:4px"><label style="font-size:var(--text-caption)">Name</label><input type="text" class="settings-input alibaba-edit-name" value="${escapeHTML(currentName)}" /></div>
                    <div class="settings-field" style="margin-bottom:4px"><label style="font-size:var(--text-caption)">Session Cookies</label><textarea class="settings-input alibaba-edit-key" rows="4" placeholder="${hasKey ? 'Cookies configured - leave blank to keep' : 'Paste cookies'}" autocomplete="off" spellcheck="false"></textarea></div>
                    <div class="settings-field" style="margin-bottom:4px"><label style="font-size:var(--text-caption)">Region</label><input type="text" class="settings-input alibaba-edit-region" value="${escapeHTML(currentRegion)}" autocomplete="off" /></div>
                  </div>
                  <div style="display:flex;gap:8px;margin-top:8px">
                    <button class="alibaba-edit-save" data-id="${escapeHTML(id)}" style="padding:4px 12px;font-size:var(--text-caption);background:var(--md-primary,#6750a4);color:#fff;border:none;border-radius:4px;cursor:pointer">Save</button>
                    <button class="alibaba-edit-cancel" style="padding:4px 12px;font-size:var(--text-caption);background:var(--surface-inset);border:1px solid var(--border);border-radius:4px;cursor:pointer">Cancel</button>
                  </div>
                </div>`);
                item.querySelector('.alibaba-edit-cancel')?.addEventListener('click', () => openProviderSettingsModal('alibaba'));
                item.querySelector('.alibaba-edit-save')?.addEventListener('click', async (e) => {
                  const saveBtn = e.target;
                  const newName = item.querySelector('.alibaba-edit-name')?.value?.trim();
                  const newKey = item.querySelector('.alibaba-edit-key')?.value?.trim();
                  const newRegion = item.querySelector('.alibaba-edit-region')?.value?.trim();
                  const body = {};
                  if (newName && newName !== currentName) body.name = newName;
                  if (newKey) body.cookies = newKey;
                  if (newRegion && newRegion !== currentRegion) body.region = newRegion;
                  if (Object.keys(body).length === 0) { await openProviderSettingsModal('alibaba'); return; }
                  saveBtn.disabled = true; saveBtn.textContent = '...';
                  try {
                    const res = await authFetch(`${API_BASE}/api/alibaba/accounts?id=${id}`, {
                      method: 'PUT',
                      headers: { 'Content-Type': 'application/json' },
                      body: JSON.stringify(body),
                    });
                    if (res.ok) { await openProviderSettingsModal('alibaba'); }
                    else { const err = await res.json().catch(() => ({})); alert('Update failed: ' + (err.error || res.statusText)); saveBtn.disabled = false; saveBtn.textContent = 'Save'; }
                  } catch (e) { alert('Update failed: ' + e.message); saveBtn.disabled = false; saveBtn.textContent = 'Save'; }
                });
              }
            });
          });
        }
      } else {
        renderMarkup(accountsList, '<p style="color:var(--text-secondary);font-size:var(--text-label)">Failed to load accounts</p>');
      }
    } catch (e) {
      renderMarkup(accountsList, '<p style="color:var(--text-secondary);font-size:var(--text-label)">Failed to load accounts</p>');
    }
  } else {
    const intro = providerKey === 'mistral' ? `<div class="provider-intro provider-intro-settings">${mistralIntroHTML('settings')}</div>` : '';
    renderMarkup(bodyEl, intro + buildFieldsHTML());
  }

  // Store which provider is being edited
  modal.dataset.providerKey = providerKey;
  showDetailModal(modal);
}

export function closeProviderSettingsModal() {
  hideDetailModal(document.getElementById('provider-settings-modal'));
}
