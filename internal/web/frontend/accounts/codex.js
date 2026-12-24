import { API_BASE, authFetch } from '../api/http.js';
import { reportDashboardError } from '../errors.js';
import { State, getCurrentProvider } from '../state.js';

// ── Codex Profile Persistence (multi-account beta) ──

export function loadCodexAccount() {
  try {
    const stored = localStorage.getItem('onwatch-codex-account');
    if (stored === 'all') {
      State.codexAccount = 'all';
    } else if (stored) {
      const parsed = parseInt(stored, 10);
      State.codexAccount = isNaN(parsed) ? 1 : parsed;
    }
  } catch (e) {
    State.codexAccount = 1;
  }
}

export function saveCodexAccount(account) {
  State.codexAccount = account;
  try {
    localStorage.setItem('onwatch-codex-account', account);
  } catch (e) {
    reportDashboardError('saveCodexAccount', e);
  }
}

export async function loadCodexProfiles() {
  try {
    const res = await authFetch(`${API_BASE}/api/codex/profiles`);
    if (!res.ok) return;
    const data = await res.json();
    if (data.profiles && data.profiles.length > 0) {
      // Filter out deleted profiles and "default" profile for dashboard tabs
      const activeProfiles = data.profiles.filter(p => !p.deletedAt);
      const customProfiles = activeProfiles.filter(p => p.name !== 'default');
      if (customProfiles.length > 0) {
        State.codexProfiles = customProfiles;
      } else if (activeProfiles.length > 0) {
        State.codexProfiles = activeProfiles;
      } else {
        // All profiles deleted - no tabs needed
        State.codexProfiles = [];
      }
      applyDefaultCodexSelection();
      populateCodexProfileTabs();
      updateCodexProfileTabsVisibility();
    }
  } catch (e) {
    reportDashboardError('loadCodexProfiles', e);
  }
}

// Pick the default Codex selection on first load: honor a stored preference
// ('all' or a specific account id); otherwise default to the aggregate "All
// accounts" overview when more than one account exists.
function applyDefaultCodexSelection() {
  let stored = null;
  try { stored = localStorage.getItem('onwatch-codex-account'); } catch (e) { stored = null; }
  if (stored === 'all') { State.codexAccount = 'all'; return; }
  const storedId = stored != null ? parseInt(stored, 10) : NaN;
  if (!isNaN(storedId) && State.codexProfiles.find(p => p.id === storedId)) {
    State.codexAccount = storedId;
    return;
  }
  if (State.codexProfiles.length > 1) {
    State.codexAccount = 'all';
  } else if (State.codexProfiles.length === 1) {
    State.codexAccount = State.codexProfiles[0].id;
  }
}

function populateCodexProfileTabs() {
  const dropdown = document.getElementById('codex-profile-dropdown');
  const menu = document.getElementById('codex-profile-menu');
  if (!dropdown || !menu) return;

  // Only show dropdown if there are multiple profiles
  if (State.codexProfiles.length <= 1) {
    dropdown.style.display = 'none';
    return;
  }

  menu.textContent = '';

  // "All accounts" aggregate option always sits at the top for multi-account.
  const allItem = document.createElement('li');
  allItem.className = 'codex-profile-item' + (State.codexAccount === 'all' ? ' active' : '');
  allItem.dataset.accountId = 'all';
  allItem.textContent = 'All accounts';
  allItem.setAttribute('role', 'option');
  allItem.setAttribute('aria-selected', State.codexAccount === 'all' ? 'true' : 'false');
  allItem.addEventListener('click', () => {
    switchCodexProfile('all');
    closeCodexProfileDropdown();
  });
  menu.appendChild(allItem);

  for (const profile of State.codexProfiles) {
    const li = document.createElement('li');
    li.className = 'codex-profile-item' + (profile.id === State.codexAccount ? ' active' : '');
    li.dataset.accountId = profile.id;
    li.textContent = profile.name;
    li.setAttribute('role', 'option');
    li.setAttribute('aria-selected', profile.id === State.codexAccount ? 'true' : 'false');
    li.addEventListener('click', () => {
      switchCodexProfile(profile.id);
      closeCodexProfileDropdown();
    });
    menu.appendChild(li);
  }

  // If current selection is neither 'all' nor a known profile, reset to first profile
  if (State.codexAccount !== 'all' && !State.codexProfiles.find(p => p.id === State.codexAccount)) {
    State.codexAccount = State.codexProfiles[0].id;
    saveCodexAccount(State.codexAccount);
    updateProfileTabsActive();
  }

  updateProfileTabsActive();
}

export function switchCodexProfile(accountId) {
  if (State.codexAccount === accountId) return;
  State.codexAccount = accountId;
  saveCodexAccount(accountId);
  updateProfileTabsActive();
  document.dispatchEvent(new Event('orbitrun:account-change'));
}

function updateProfileTabsActive() {
  const label = document.getElementById('codex-profile-label');
  const menu = document.getElementById('codex-profile-menu');
  if (!menu) return;

  if (label) {
    if (State.codexAccount === 'all') {
      label.textContent = 'All accounts';
    } else {
      const activeProfile = State.codexProfiles.find(p => p.id === State.codexAccount);
      if (activeProfile) label.textContent = activeProfile.name;
    }
  }

  menu.querySelectorAll('.codex-profile-item').forEach(item => {
    const isActive = item.dataset.accountId === 'all'
      ? State.codexAccount === 'all'
      : parseInt(item.dataset.accountId, 10) === State.codexAccount;
    item.classList.toggle('active', isActive);
    item.setAttribute('aria-selected', isActive ? 'true' : 'false');
  });
}

function closeCodexProfileDropdown() {
  const trigger = document.getElementById('codex-profile-trigger');
  const menu = document.getElementById('codex-profile-menu');
  if (trigger) trigger.setAttribute('aria-expanded', 'false');
  if (menu) menu.classList.remove('open');
}

// Show/hide profile dropdown based on current provider and profile count
export function updateCodexProfileTabsVisibility() {
  const dropdown = document.getElementById('codex-profile-dropdown');
  if (!dropdown) return;

  const provider = getCurrentProvider();
  const show = provider === 'codex' && State.codexProfiles.length > 1;
  dropdown.style.display = show ? '' : 'none';
}

export function initCodexProfileTabs() {
  // Set up dropdown toggle behavior
  const trigger = document.getElementById('codex-profile-trigger');
  const menu = document.getElementById('codex-profile-menu');
  if (!trigger || !menu) return;

  trigger.addEventListener('click', (e) => {
    e.stopPropagation();
    const isOpen = menu.classList.toggle('open');
    trigger.setAttribute('aria-expanded', isOpen ? 'true' : 'false');
  });

  // Close on outside click
  document.addEventListener('click', (e) => {
    if (!e.target.closest('.codex-profile-dropdown')) {
      closeCodexProfileDropdown();
    }
  });

  // Close on Escape
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') closeCodexProfileDropdown();
  });
}
