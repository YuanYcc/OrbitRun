import { fetchHistory } from '../charts/history.js';
import { renderAllProvidersView } from '../combined/view.js';
import { reportDashboardError } from '../errors.js';
import { State, getCurrentProvider } from '../state.js';
import { getThemeColors } from './colors.js';

// ── Theme ──

export function initTheme() {
  const toggle = document.getElementById('theme-toggle');
  if (!toggle) return;
  toggle.addEventListener('click', () => {
    const current = document.documentElement.getAttribute('data-theme');
    const next = current === 'light' ? 'dark' : 'light';
    document.documentElement.setAttribute('data-theme', next);
    localStorage.setItem('onwatch-theme', next);
    updateChartTheme();
  });
}

function setLayoutDensity(mode) {
  const aliases = { default: 'normal' };
  const normalized = aliases[mode] || mode;
  const valid = new Set(['compact', 'normal', 'wide']);
  const next = valid.has(normalized) ? normalized : 'normal';

  if (document.body) {
    document.body.classList.remove('layout-compact', 'layout-normal', 'layout-default', 'layout-wide');
    document.body.classList.add(`layout-${next}`);
  }

  const toggle = document.getElementById('layout-toggle');
  if (toggle) {
    toggle.querySelectorAll('.layout-btn').forEach((btn) => {
      const active = btn.dataset.layout === next;
      btn.classList.toggle('active', active);
      btn.setAttribute('aria-pressed', active ? 'true' : 'false');
    });
  }

  // Keep settings select in sync (if on settings page)
  const settingsSelect = document.getElementById('settings-layout-density');
  if (settingsSelect && settingsSelect.value !== next) {
    settingsSelect.value = next;
  }

  try {
    localStorage.setItem('onwatch-layout', next);
  } catch (e) {
    reportDashboardError('setLayoutDensity', e);
  }

  requestAnimationFrame(() => {
    if (State.chart && typeof State.chart.resize === 'function') {
      State.chart.resize();
    }
    Object.values(State.providerCharts || {}).forEach((chart) => {
      if (chart && typeof chart.resize === 'function') {
        chart.resize();
      }
    });
  });
}

export function initLayoutToggle() {
  let saved = 'normal';
  try {
    const stored = localStorage.getItem('onwatch-layout');
    if (stored) saved = stored;
  } catch (e) {
    reportDashboardError('initLayoutToggle', e);
  }
  setLayoutDensity(saved);

  // Dashboard navbar toggle (if present)
  const toggle = document.getElementById('layout-toggle');
  if (toggle) {
    toggle.addEventListener('click', (e) => {
      const btn = e.target.closest('.layout-btn');
      if (!btn) return;
      setLayoutDensity(btn.dataset.layout);
    });
  }

  // Settings page select (if present)
  const settingsSelect = document.getElementById('settings-layout-density');
  if (settingsSelect) {
    settingsSelect.value = saved;
    settingsSelect.addEventListener('change', () => {
      setLayoutDensity(settingsSelect.value);
    });
  }
}

function updateChartTheme() {
  if (getCurrentProvider() === 'api-integrations') {
    fetchHistory(State.currentRange || '6h');
    return;
  }
  if (getCurrentProvider() === 'both') {
    // Re-render both-mode provider cards so Chart.js picks up updated theme tokens.
    if (State.allProvidersCurrent || State.allProvidersInsights || State.allProvidersHistory) {
      renderAllProvidersView();
    } else {
      fetchHistory();
    }
    return;
  }
  if (!State.chart) return;
  const colors = getThemeColors();
  const style = getComputedStyle(document.documentElement);

  // Update line colors for theme
  const chartColors = [
    style.getPropertyValue('--chart-subscription').trim() || '#0D9488',
    style.getPropertyValue('--chart-search').trim() || '#F59E0B',
    style.getPropertyValue('--chart-toolcalls').trim() || '#3B82F6'
  ];
  State.chart.data.datasets.forEach((ds, i) => {
    if (chartColors[i]) ds.borderColor = chartColors[i];
  });

  State.chart.options.scales.x.grid.color = colors.grid;
  State.chart.options.scales.x.ticks.color = colors.text;
  State.chart.options.scales.y.grid.color = colors.grid;
  State.chart.options.scales.y.ticks.color = colors.text;
  State.chart.options.scales.y.max = State.chartYMax;
  State.chart.options.plugins.legend.labels.color = colors.text;
  State.chart.options.plugins.tooltip.backgroundColor = colors.surfaceContainer;
  State.chart.options.plugins.tooltip.titleColor = colors.onSurface;
  State.chart.options.plugins.tooltip.bodyColor = colors.text;
  State.chart.options.plugins.tooltip.borderColor = colors.outline;
  State.chart.update('none');
}
