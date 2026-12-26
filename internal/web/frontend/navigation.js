import { fetchHistory } from './charts/history.js';
import { fetchCurrent } from './current.js';
import { fetchDeepInsights } from './insights/view.js';
import { saveDefaultProvider } from './preferences.js';
import { shouldShowCyclesTable, shouldShowOverviewTable, shouldShowSessionsTable } from './state.js';
import { fetchCycles } from './tables/cycles.js';
import { fetchCycleOverview } from './tables/overview.js';
import { fetchSessions } from './tables/sessions.js';
import { closeModal, openModal } from './ui/detail.js';

// ── Provider switcher ──
// All is a link in the header; every other provider is an option in a
// searchable panel. The options are links, so selection is plain navigation.
// Keyboard: the trigger opens the panel and focuses the search; Up/Down move
// the highlighted option, Enter opens it, Escape closes and returns focus.

function providerSwitcherVisibleOptions(list) {
  return [...list.querySelectorAll('.provider-tab[data-provider]')].filter(o => !o.hidden);
}

function setProviderSwitcherHighlight(search, list, option) {
  list.querySelectorAll('.provider-tab.highlighted').forEach(o => o.classList.remove('highlighted'));
  if (option) {
    option.classList.add('highlighted');
    search.setAttribute('aria-activedescendant', option.id);
    if (typeof option.scrollIntoView === 'function') option.scrollIntoView({ block: 'nearest' });
  } else {
    search.removeAttribute('aria-activedescendant');
  }
}

function filterProviderSwitcher(search, list, empty) {
  const query = search.value.trim().toLowerCase();
  let shown = 0;
  list.querySelectorAll('.provider-tab[data-provider]').forEach(option => {
    const text = `${option.textContent} ${option.dataset.provider}`.toLowerCase();
    const match = !query || text.includes(query);
    option.hidden = !match;
    if (match) shown += 1;
  });
  if (empty) empty.hidden = shown > 0;
  const visible = providerSwitcherVisibleOptions(list);
  const active = visible.find(o => o.classList.contains('active'));
  setProviderSwitcherHighlight(search, list, query ? visible[0] : (active || visible[0]));
}

export function setupProviderSelector() {
  const nav = document.getElementById('provider-nav');
  const trigger = document.getElementById('provider-switcher-trigger');
  const panel = document.getElementById('provider-switcher-panel');
  const search = document.getElementById('provider-switcher-search');
  const list = document.getElementById('provider-tabs');
  const empty = document.getElementById('provider-switcher-empty');
  if (!nav) return;

  // Remember the choice as the default page; the link does the navigation.
  nav.querySelectorAll('.provider-tab[data-provider]').forEach(link => {
    link.addEventListener('click', () => saveDefaultProvider(link.dataset.provider));
  });
  if (!trigger || !panel || !search || !list) return;

  const isOpen = () => !panel.hidden;
  const close = (returnFocus) => {
    if (!isOpen()) return;
    panel.hidden = true;
    trigger.setAttribute('aria-expanded', 'false');
    document.removeEventListener('pointerdown', onOutside, true);
    if (returnFocus) trigger.focus();
  };
  const open = () => {
    if (isOpen()) return;
    panel.hidden = false;
    trigger.setAttribute('aria-expanded', 'true');
    search.value = '';
    filterProviderSwitcher(search, list, empty);
    search.focus();
    document.addEventListener('pointerdown', onOutside, true);
  };
  function onOutside(e) {
    if (!panel.contains(e.target) && !trigger.contains(e.target)) close(false);
  }

  trigger.addEventListener('click', () => (isOpen() ? close(true) : open()));
  trigger.addEventListener('keydown', e => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); open(); }
  });
  search.addEventListener('input', () => filterProviderSwitcher(search, list, empty));
  search.addEventListener('keydown', e => {
    const visible = providerSwitcherVisibleOptions(list);
    const current = list.querySelector('.provider-tab.highlighted');
    const idx = visible.indexOf(current);
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (visible.length === 0) return;
      const step = e.key === 'ArrowDown' ? 1 : -1;
      const next = idx < 0 ? (step > 0 ? 0 : visible.length - 1) : (idx + step + visible.length) % visible.length;
      setProviderSwitcherHighlight(search, list, visible[next]);
    } else if (e.key === 'Home' || e.key === 'End') {
      if (visible.length === 0) return;
      e.preventDefault();
      setProviderSwitcherHighlight(search, list, e.key === 'Home' ? visible[0] : visible[visible.length - 1]);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (current && !current.hidden) current.click();
    }
  });
  panel.addEventListener('keydown', e => {
    if (e.key === 'Escape') { e.preventDefault(); close(true); }
  });
  panel.addEventListener('focusout', e => {
    if (e.relatedTarget && !panel.contains(e.relatedTarget) && e.relatedTarget !== trigger) close(false);
  });
}

export function setupHeaderActions() {
  // Scroll to top
  const scrollBtn = document.getElementById('scroll-top');
  if (scrollBtn) {
    scrollBtn.addEventListener('click', (e) => {
      e.preventDefault();
      window.scrollTo({ top: 0, behavior: 'smooth' });
    });
  }

  // Manual refresh
  const refreshBtn = document.getElementById('refresh-btn');
  if (refreshBtn) {
    refreshBtn.addEventListener('click', () => {
      refreshBtn.classList.add('spinning');
      const tasks = [fetchCurrent(), fetchDeepInsights(), fetchHistory()];
      if (shouldShowCyclesTable()) tasks.push(fetchCycles());
      if (shouldShowSessionsTable()) tasks.push(fetchSessions());
      if (shouldShowOverviewTable()) tasks.push(fetchCycleOverview());
      Promise.all(tasks).finally(() => {
        setTimeout(() => refreshBtn.classList.remove('spinning'), 600);
      });
    });
  }
}

export function setupCardModals() {
  document.querySelectorAll('.quota-card[role="button"]').forEach(card => {
    const handler = () => {
      // In "both" mode, detect which provider column the card belongs to
      const providerCol = card.closest('.provider-column');
      const providerOverride = providerCol ? providerCol.dataset.provider : null;
      openModal(card.dataset.quota, providerOverride);
    };
    card.addEventListener('click', handler);
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handler(); }
    });
  });

  // Modal close
  const closeBtn = document.getElementById('modal-close');
  if (closeBtn) closeBtn.addEventListener('click', closeModal);

  const overlay = document.getElementById('detail-modal');
  if (overlay) {
    overlay.addEventListener('click', (e) => {
      if (e.target === overlay) closeModal();
    });
  }

  // ESC to close
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') closeModal();
  });
}
