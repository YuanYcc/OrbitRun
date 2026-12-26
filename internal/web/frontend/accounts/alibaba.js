import { API_BASE, authFetch } from '../api/http.js';
import { reportDashboardError } from '../errors.js';
import { State, getCurrentProvider } from '../state.js';

// ── Alibaba Account Persistence (multi-account) ──

export function loadAlibabaAccount() {
  try {
    const stored = localStorage.getItem('onwatch-alibaba-account');
    if (stored === 'all') {
      State.alibabaAccount = 'all';
    } else if (stored) {
      const parsed = parseInt(stored, 10);
      State.alibabaAccount = isNaN(parsed) ? null : parsed;
    }
  } catch (e) {
    State.alibabaAccount = null;
  }
}

export function saveAlibabaAccount(account) {
  State.alibabaAccount = account;
  try {
    localStorage.setItem('onwatch-alibaba-account', account);
  } catch (e) {
    reportDashboardError('saveAlibabaAccount', e);
  }
}

export async function loadAlibabaAccounts() {
  try {
    const res = await authFetch(`${API_BASE}/api/alibaba/accounts`);
    if (!res.ok) return;
    const data = await res.json();
    if (data.accounts && data.accounts.length > 0) {
      let activeAccounts = data.accounts.filter(a => !a.deletedAt);
      // The seeded empty "default" account is only a placeholder; hide it as
      // soon as another account has cookies.
      const withCookies = activeAccounts.filter(a => a.hasCookies);
      if (withCookies.length > 0) activeAccounts = withCookies;
      State.alibabaAccounts = activeAccounts;
      applyDefaultAlibabaSelection();
      populateAlibabaAccountTabs();
      updateAlibabaAccountTabsVisibility();
    }
  } catch (e) {
    reportDashboardError('loadAlibabaAccounts', e);
  }
}

// Mirror of applyDefaultCodexSelection for Alibaba accounts.
function applyDefaultAlibabaSelection() {
  let stored = null;
  try { stored = localStorage.getItem('onwatch-alibaba-account'); } catch (e) { stored = null; }
  if (stored === 'all') { State.alibabaAccount = 'all'; return; }
  const storedId = stored != null ? parseInt(stored, 10) : NaN;
  if (!isNaN(storedId) && State.alibabaAccounts.find(a => a.id === storedId)) {
    State.alibabaAccount = storedId;
    return;
  }
  if (State.alibabaAccounts.length > 1) {
    State.alibabaAccount = 'all';
  } else if (State.alibabaAccounts.length === 1) {
    State.alibabaAccount = State.alibabaAccounts[0].id;
  }
}

function populateAlibabaAccountTabs() {
  const dropdown = document.getElementById('alibaba-profile-dropdown');
  const menu = document.getElementById('alibaba-profile-menu');
  if (!dropdown || !menu) return;

  if (!State.alibabaAccounts || State.alibabaAccounts.length <= 1) {
    dropdown.style.display = 'none';
    return;
  }

  menu.textContent = '';

  const allItem = document.createElement('li');
  allItem.className = 'codex-profile-item' + (State.alibabaAccount === 'all' ? ' active' : '');
  allItem.dataset.accountId = 'all';
  allItem.textContent = 'All accounts';
  allItem.setAttribute('role', 'option');
  allItem.setAttribute('aria-selected', State.alibabaAccount === 'all' ? 'true' : 'false');
  allItem.addEventListener('click', () => {
    switchAlibabaAccount('all');
    closeAlibabaAccountDropdown();
  });
  menu.appendChild(allItem);

  for (const account of State.alibabaAccounts) {
    const li = document.createElement('li');
    li.className = 'codex-profile-item' + (account.id === State.alibabaAccount ? ' active' : '');
    li.dataset.accountId = account.id;
    li.textContent = account.name;
    li.setAttribute('role', 'option');
    li.setAttribute('aria-selected', account.id === State.alibabaAccount ? 'true' : 'false');
    li.addEventListener('click', () => {
      switchAlibabaAccount(account.id);
      closeAlibabaAccountDropdown();
    });
    menu.appendChild(li);
  }

  if (State.alibabaAccount !== 'all' && !State.alibabaAccounts.find(a => a.id === State.alibabaAccount)) {
    State.alibabaAccount = State.alibabaAccounts[0].id;
    saveAlibabaAccount(State.alibabaAccount);
    updateAlibabaAccountTabsActive();
  }

  updateAlibabaAccountTabsActive();
}

export function switchAlibabaAccount(accountId) {
  if (State.alibabaAccount === accountId) return;
  State.alibabaAccount = accountId;
  saveAlibabaAccount(accountId);
  updateAlibabaAccountTabsActive();
  document.dispatchEvent(new Event('orbitrun:account-change'));
}

function updateAlibabaAccountTabsActive() {
  const label = document.getElementById('alibaba-profile-label');
  const menu = document.getElementById('alibaba-profile-menu');
  if (!menu) return;

  if (label) {
    if (State.alibabaAccount === 'all') {
      label.textContent = 'All accounts';
    } else {
      const active = State.alibabaAccounts && State.alibabaAccounts.find(a => a.id === State.alibabaAccount);
      if (active) label.textContent = active.name;
    }
  }

  menu.querySelectorAll('.codex-profile-item').forEach(item => {
    const isActive = item.dataset.accountId === 'all'
      ? State.alibabaAccount === 'all'
      : parseInt(item.dataset.accountId, 10) === State.alibabaAccount;
    item.classList.toggle('active', isActive);
    item.setAttribute('aria-selected', isActive ? 'true' : 'false');
  });
}

function closeAlibabaAccountDropdown() {
  const trigger = document.getElementById('alibaba-profile-trigger');
  const menu = document.getElementById('alibaba-profile-menu');
  if (trigger) trigger.setAttribute('aria-expanded', 'false');
  if (menu) menu.classList.remove('open');
}

export function updateAlibabaAccountTabsVisibility() {
  const dropdown = document.getElementById('alibaba-profile-dropdown');
  if (!dropdown) return;

  const provider = getCurrentProvider();
  const show = provider === 'alibaba' && State.alibabaAccounts && State.alibabaAccounts.length > 1;
  dropdown.style.display = show ? '' : 'none';
}

export function initAlibabaAccountTabs() {
  const trigger = document.getElementById('alibaba-profile-trigger');
  const menu = document.getElementById('alibaba-profile-menu');
  if (!trigger || !menu) return;

  trigger.addEventListener('click', (e) => {
    e.stopPropagation();
    const isOpen = menu.classList.toggle('open');
    trigger.setAttribute('aria-expanded', isOpen ? 'true' : 'false');
  });

  document.addEventListener('click', (e) => {
    if (!e.target.closest('#alibaba-profile-dropdown')) {
      closeAlibabaAccountDropdown();
    }
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') closeAlibabaAccountDropdown();
  });
}
