import { fetchHistory } from './charts/history.js';
import { escapeHTML, renderMarkup } from './dom.js';
import { reportDashboardError } from './errors.js';
import { renderAPIIntegrationsChart } from './integrations/chart.js';
import { normalizeAPIIntegrationsMetric, saveAPIIntegrationsMetric } from './integrations/preferences.js';
import { State } from './state.js';
import { fetchCycles, renderCyclesTable } from './tables/cycles.js';

// ── Event Setup ──

export function setupRangeSelector() {
  const buttons = document.querySelectorAll('.range-btn');
  buttons.forEach(btn => {
    btn.addEventListener('click', () => {
      buttons.forEach(b => b.classList.remove('active'));
      btn.classList.add('active');
      fetchHistory(btn.dataset.range);
    });
  });
}

export function setupAPIIntegrationsMetricSelector() {
  const select = document.getElementById('api-integrations-metric-select');
  if (!select) return;
  const metric = normalizeAPIIntegrationsMetric(State.apiIntegrationsSelectedMetric);
  State.apiIntegrationsSelectedMetric = metric;
  if (![...select.options].some((option) => option.value === metric)) {
    select.value = 'tokenPerCall';
  } else {
    select.value = metric;
  }
  select.addEventListener('change', () => {
    State.apiIntegrationsSelectedMetric = normalizeAPIIntegrationsMetric(select.value);
    saveAPIIntegrationsMetric(State.apiIntegrationsSelectedMetric);
    renderAPIIntegrationsChart(State.currentRange || '6h');
  });
}

export function setupCycleFilters() {
  // Range pills
  const rangePills = document.getElementById('cycle-range-pills');
  if (rangePills) {
    rangePills.addEventListener('click', (e) => {
      const pill = e.target.closest('.filter-pill');
      if (!pill) return;
      rangePills.querySelectorAll('.filter-pill').forEach(p => p.classList.remove('active'));
      pill.classList.add('active');
      State.cyclesRange = parseInt(pill.dataset.range, 10);
      State.cyclesPage = 1;
      fetchCycles(); // Re-fetch with new range
    });
  }

  // Grouping window pills - dynamic based on poll interval
  const bucketPills = document.getElementById('cycles-bucket-pills');
  if (bucketPills) {
    const appEl = document.querySelector('.app[data-poll-interval]');
    const pollSec = parseInt(appEl?.dataset.pollInterval || '300', 10);
    const pollMin = Math.max(1, Math.round(pollSec / 60));
    const multipliers = [1, 3, 6, 12];
    const buckets = multipliers.map(m => m * pollMin);
    // Set default bucket to 1x poll interval
    State.cyclesBucket = buckets[0];
    renderMarkup(bucketPills, buckets.map((mins, i) => {
      const label = mins >= 60 ? `${mins / 60}h` : `${mins}m`;
      return `<button class="filter-pill${i === 0 ? ' active' : ''}" data-bucket-minutes="${escapeHTML(mins)}">${label}</button>`;
    }).join(''));

    bucketPills.addEventListener('click', (e) => {
      const pill = e.target.closest('.filter-pill');
      if (!pill) return;
      bucketPills.querySelectorAll('.filter-pill').forEach(p => p.classList.remove('active'));
      pill.classList.add('active');
      const mins = parseInt(pill.dataset.bucketMinutes, 10);
      State.cyclesBucket = Number.isFinite(mins) && mins > 0 ? mins : 1;
      State.cyclesPage = 1;
      renderCyclesTable();
    });
  }
}

export function initCollapsibleSections() {
  const storageKey = 'onwatch-collapsed-sections';
  let stored = {};
  try {
    const raw = localStorage.getItem(storageKey);
    if (raw) stored = JSON.parse(raw);
  } catch (e) {
    stored = {};
  }

  const sections = document.querySelectorAll('.section-collapsible');
  sections.forEach((section) => {
    const sectionID = section.id;
    if (!sectionID) return;
    const toggle = section.querySelector(`.section-toggle[data-section-id="${sectionID}"]`);
    if (!toggle) return;

    const text = toggle.querySelector('.section-toggle-text');
    const applyCollapsedState = (collapsed) => {
      section.classList.toggle('section-collapsed', collapsed);
      toggle.setAttribute('aria-expanded', collapsed ? 'false' : 'true');
      if (text) text.textContent = collapsed ? 'Expand' : 'Collapse';
    };

    applyCollapsedState(Boolean(stored[sectionID]));

    toggle.addEventListener('click', () => {
      const collapsed = !section.classList.contains('section-collapsed');
      applyCollapsedState(collapsed);
      stored[sectionID] = collapsed;
      try {
        localStorage.setItem(storageKey, JSON.stringify(stored));
      } catch (e) {
        reportDashboardError('initCollapsibleSections', e);
      }
    });
  });
}

export function setupPasswordToggle() {
  const toggle = document.querySelector('.toggle-password');
  const input = document.getElementById('password');
  if (toggle && input) {
    toggle.addEventListener('click', () => {
      const isVisible = input.type === 'text';
      input.type = isVisible ? 'password' : 'text';
      toggle.classList.toggle('showing', !isVisible);
    });
  }
}
