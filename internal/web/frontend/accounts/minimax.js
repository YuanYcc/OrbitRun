import { API_BASE, authFetch } from '../api/http.js';
import { reportDashboardError } from '../errors.js';
import { State, getCurrentProvider } from '../state.js';

// ── MiniMax Account Persistence (multi-account) ──

export function loadMiniMaxAccount() {
  try {
    const stored = localStorage.getItem('onwatch-minimax-account');
    if (stored === 'all') {
      State.minimaxAccount = 'all';
    } else if (stored) {
      const parsed = parseInt(stored, 10);
      State.minimaxAccount = isNaN(parsed) ? null : parsed;
    }
  } catch (e) {
    State.minimaxAccount = null;
  }
}

export function saveMiniMaxAccount(account) {
  State.minimaxAccount = account;
  try {
    localStorage.setItem('onwatch-minimax-account', account);
  } catch (e) {
    reportDashboardError('saveMiniMaxAccount', e);
  }
}

export async function loadMiniMaxAccounts() {
  try {
    const res = await authFetch(`${API_BASE}/api/minimax/accounts`);
    if (!res.ok) return;
    const data = await res.json();
    if (data.accounts && data.accounts.length > 0) {
      const activeAccounts = data.accounts.filter(a => !a.deletedAt);
      State.minimaxAccounts = activeAccounts;
      applyDefaultMiniMaxSelection();
      populateMiniMaxAccountTabs();
      updateMiniMaxAccountTabsVisibility();
    }
  } catch (e) {
    reportDashboardError('loadMiniMaxAccounts', e);
  }
}

// Mirror of applyDefaultCodexSelection for MiniMax accounts.
function applyDefaultMiniMaxSelection() {
  let stored = null;
  try { stored = localStorage.getItem('onwatch-minimax-account'); } catch (e) { stored = null; }
  if (stored === 'all') { State.minimaxAccount = 'all'; return; }
  const storedId = stored != null ? parseInt(stored, 10) : NaN;
  if (!isNaN(storedId) && State.minimaxAccounts.find(a => a.id === storedId)) {
    State.minimaxAccount = storedId;
    return;
  }
  if (State.minimaxAccounts.length > 1) {
    State.minimaxAccount = 'all';
  } else if (State.minimaxAccounts.length === 1) {
    State.minimaxAccount = State.minimaxAccounts[0].id;
  }
}

function populateMiniMaxAccountTabs() {
  const dropdown = document.getElementById('minimax-profile-dropdown');
  const menu = document.getElementById('minimax-profile-menu');
  if (!dropdown || !menu) return;

  if (!State.minimaxAccounts || State.minimaxAccounts.length <= 1) {
    dropdown.style.display = 'none';
    return;
  }

  menu.textContent = '';

  const allItem = document.createElement('li');
  allItem.className = 'codex-profile-item' + (State.minimaxAccount === 'all' ? ' active' : '');
  allItem.dataset.accountId = 'all';
  allItem.textContent = 'All accounts';
  allItem.setAttribute('role', 'option');
  allItem.setAttribute('aria-selected', State.minimaxAccount === 'all' ? 'true' : 'false');
  allItem.addEventListener('click', () => {
    switchMiniMaxAccount('all');
    closeMiniMaxAccountDropdown();
  });
  menu.appendChild(allItem);

  for (const account of State.minimaxAccounts) {
    const li = document.createElement('li');
    li.className = 'codex-profile-item' + (account.id === State.minimaxAccount ? ' active' : '');
    li.dataset.accountId = account.id;
    li.textContent = account.name;
    li.setAttribute('role', 'option');
    li.setAttribute('aria-selected', account.id === State.minimaxAccount ? 'true' : 'false');
    li.addEventListener('click', () => {
      switchMiniMaxAccount(account.id);
      closeMiniMaxAccountDropdown();
    });
    menu.appendChild(li);
  }

  if (State.minimaxAccount !== 'all' && !State.minimaxAccounts.find(a => a.id === State.minimaxAccount)) {
    State.minimaxAccount = State.minimaxAccounts[0].id;
    saveMiniMaxAccount(State.minimaxAccount);
    updateMiniMaxAccountTabsActive();
  }

  updateMiniMaxAccountTabsActive();
}

export function switchMiniMaxAccount(accountId) {
  if (State.minimaxAccount === accountId) return;
  State.minimaxAccount = accountId;
  saveMiniMaxAccount(accountId);
  updateMiniMaxAccountTabsActive();
  document.dispatchEvent(new Event('orbitrun:account-change'));
}

function updateMiniMaxAccountTabsActive() {
  const label = document.getElementById('minimax-profile-label');
  const menu = document.getElementById('minimax-profile-menu');
  if (!menu) return;

  if (label) {
    if (State.minimaxAccount === 'all') {
      label.textContent = 'All accounts';
    } else {
      const active = State.minimaxAccounts && State.minimaxAccounts.find(a => a.id === State.minimaxAccount);
      if (active) label.textContent = active.name;
    }
  }

  menu.querySelectorAll('.codex-profile-item').forEach(item => {
    const isActive = item.dataset.accountId === 'all'
      ? State.minimaxAccount === 'all'
      : parseInt(item.dataset.accountId, 10) === State.minimaxAccount;
    item.classList.toggle('active', isActive);
    item.setAttribute('aria-selected', isActive ? 'true' : 'false');
  });
}

function closeMiniMaxAccountDropdown() {
  const trigger = document.getElementById('minimax-profile-trigger');
  const menu = document.getElementById('minimax-profile-menu');
  if (trigger) trigger.setAttribute('aria-expanded', 'false');
  if (menu) menu.classList.remove('open');
}

export function updateMiniMaxAccountTabsVisibility() {
  const dropdown = document.getElementById('minimax-profile-dropdown');
  if (!dropdown) return;

  const provider = getCurrentProvider();
  const show = provider === 'minimax' && State.minimaxAccounts && State.minimaxAccounts.length > 1;
  dropdown.style.display = show ? '' : 'none';
}

export function initMiniMaxAccountTabs() {
  const trigger = document.getElementById('minimax-profile-trigger');
  const menu = document.getElementById('minimax-profile-menu');
  if (!trigger || !menu) return;

  trigger.addEventListener('click', (e) => {
    e.stopPropagation();
    const isOpen = menu.classList.toggle('open');
    trigger.setAttribute('aria-expanded', isOpen ? 'true' : 'false');
  });

  document.addEventListener('click', (e) => {
    if (!e.target.closest('#minimax-profile-dropdown')) {
      closeMiniMaxAccountDropdown();
    }
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') closeMiniMaxAccountDropdown();
  });
}
