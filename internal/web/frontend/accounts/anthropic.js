import { API_BASE, authFetch } from '../api/http.js';
import { reportDashboardError } from '../errors.js';
import { State, getCurrentProvider, isNonDefaultAnthropicAccount } from '../state.js';

// pickAnthropicAccount keeps a stored choice that still exists, else shows the
// login with the newest data: the one the user is working in.
export function pickAnthropicAccount(accounts, stored) {
  if (!Array.isArray(accounts) || accounts.length === 0) return null;
  const storedId = parseInt(stored, 10);
  if (!isNaN(storedId) && accounts.some(a => a.accountId === storedId)) return storedId;
  const newest = [...accounts].sort((a, b) =>
    String(b.lastSeenAt || '').localeCompare(String(a.lastSeenAt || '')))[0];
  return newest.accountId;
}

// loadAnthropicAccounts fetches the logins. The first load picks the account
// to show; a refresh (each auto-refresh tick) only adds logins first seen
// since, and never changes the selection under the user.
export async function loadAnthropicAccounts(refresh) {
  try {
    const res = await authFetch(`${API_BASE}/api/anthropic/accounts`);
    if (!res.ok) return;
    const data = await res.json();
    const accounts = Array.isArray(data.accounts) ? data.accounts : [];
    if (refresh) {
      const shape = list => list.map(a => `${a.accountId}:${a.label}`).join('|');
      if (shape(accounts) === shape(State.anthropicAccounts || [])) return;
      State.anthropicAccounts = accounts;
    } else {
      State.anthropicAccounts = accounts;
      let stored = null;
      try { stored = localStorage.getItem('onwatch-anthropic-account'); } catch (e) { stored = null; }
      State.anthropicAccount = pickAnthropicAccount(accounts, stored);
    }
    populateAnthropicAccountMenu();
  } catch (e) {
    reportDashboardError('loadAnthropicAccounts', e);
  }
}

export function populateAnthropicAccountMenu() {
  const dropdown = document.getElementById('anthropic-profile-dropdown');
  const menu = document.getElementById('anthropic-profile-menu');
  const label = document.getElementById('anthropic-profile-label');
  if (!dropdown || !menu) return;
  const accounts = State.anthropicAccounts || [];
  const show = getCurrentProvider() === 'anthropic' && accounts.length > 1;
  dropdown.style.display = show ? '' : 'none';
  if (!show) return;
  menu.textContent = '';
  for (const account of accounts) {
    const li = document.createElement('li');
    const active = account.accountId === State.anthropicAccount;
    li.className = 'codex-profile-item' + (active ? ' active' : '');
    li.dataset.accountId = account.accountId;
    li.setAttribute('role', 'option');
    li.setAttribute('aria-selected', active ? 'true' : 'false');
    li.tabIndex = -1;
    li.textContent = account.label || 'Claude account';
    if (account.isDefault) {
      li.title = 'System default login (~/.claude). OrbitRun refreshes this account\'s token; other Claude Code logins are read-only.';
    }
    const choose = () => {
      closeAnthropicAccountMenu(true);
      switchAnthropicAccount(account.accountId);
    };
    li.addEventListener('click', choose);
    li.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); choose(); }
    });
    menu.appendChild(li);
  }
  const current = accounts.find(a => a.accountId === State.anthropicAccount);
  if (label && current) label.textContent = current.label || 'Claude account';
  // Sessions are recorded for the System default login only.
  const sessionsEl = document.getElementById('sessions-section');
  if (sessionsEl) sessionsEl.hidden = isNonDefaultAnthropicAccount();
}

export function switchAnthropicAccount(accountId) {
  if (State.anthropicAccount === accountId) return;
  State.anthropicAccount = accountId;
  try { localStorage.setItem('onwatch-anthropic-account', String(accountId)); } catch (e) { reportDashboardError('switchAnthropicAccount', e); }
  // Session columns are the first account's quota names; another plan has
  // other quotas, so they are picked again from the next current payload.
  State.anthropicSessionQuotas = [];
  populateAnthropicAccountMenu();
  document.dispatchEvent(new Event('orbitrun:account-change'));
}

function closeAnthropicAccountMenu(returnFocus) {
  const trigger = document.getElementById('anthropic-profile-trigger');
  const menu = document.getElementById('anthropic-profile-menu');
  if (!menu || !menu.classList.contains('open')) return;
  menu.classList.remove('open');
  if (trigger) {
    trigger.setAttribute('aria-expanded', 'false');
    if (returnFocus) trigger.focus();
  }
}

export function initAnthropicAccountMenu() {
  const trigger = document.getElementById('anthropic-profile-trigger');
  const menu = document.getElementById('anthropic-profile-menu');
  if (!trigger || !menu) return;
  const items = () => Array.from(menu.querySelectorAll('[role="option"]'));
  trigger.addEventListener('click', (e) => {
    e.stopPropagation();
    const isOpen = menu.classList.toggle('open');
    trigger.setAttribute('aria-expanded', isOpen ? 'true' : 'false');
    if (isOpen) (menu.querySelector('[aria-selected="true"]') || items()[0])?.focus();
  });
  menu.addEventListener('keydown', (e) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp' && e.key !== 'Home' && e.key !== 'End') return;
    e.preventDefault();
    const list = items();
    if (list.length === 0) return;
    const idx = list.indexOf(document.activeElement);
    let next = 0;
    if (e.key === 'End') next = list.length - 1;
    else if (e.key === 'ArrowDown') next = idx < 0 ? 0 : (idx + 1) % list.length;
    else if (e.key === 'ArrowUp') next = idx < 0 ? list.length - 1 : (idx - 1 + list.length) % list.length;
    list[next].focus();
  });
  document.addEventListener('click', (e) => {
    if (!e.target.closest('#anthropic-profile-dropdown')) closeAnthropicAccountMenu();
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') closeAnthropicAccountMenu(menu.contains(document.activeElement));
  });
}
