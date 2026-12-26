import { API_BASE, authFetch } from '../api/http.js';
import { crosshairPlugin } from './chart.js';
import { legendLabelOptions } from './options.js';
import {
  historyBodyError,
  markHistoryFailureStale,
  recordChartRendered,
  warnHistoryFailure,
} from './status.js';
import { reportDashboardError } from '../errors.js';
import { alibabaDisplayNames, alibabaQuotaOrder } from '../quotas/alibaba.js';
import { codexDisplayNames, filterCodexQuotasForPlan } from '../quotas/codex.js';
import { State, isAccountsOverviewMode } from '../state.js';
import { getThemeColors } from '../ui/colors.js';

// The accounts to combine for the overview tables/chart: prefer the loaded
// usage payload, fall back to the dropdown account lists.
export function overviewAccounts(provider) {
  if (State.accountsOverview && State.accountsOverview.provider === provider && State.accountsOverview.accounts.length) {
    return State.accountsOverview.accounts.map(a => ({ id: a.accountId || a.id, name: a.accountName || a.name }));
  }
  if (provider === 'minimax') return (State.minimaxAccounts || []).map(a => ({ id: a.id, name: a.name }));
  if (provider === 'alibaba') return (State.alibabaAccounts || []).map(a => ({ id: a.id, name: a.name }));
  return (State.codexProfiles || []).map(p => ({ id: p.id, name: p.name }));
}

// Distinct colors for account lines on the multi-account chart.
function multiAccountPalette() {
  // A fixed set of visually distinct colors. (Deliberately not derived from the
  // chart CSS tokens + fallback, which overlapped and produced repeated colors.)
  return ['#0D9488', '#F59E0B', '#3B82F6', '#A855F7', '#EF4444', '#10B981', '#EC4899', '#6366F1', '#F97316', '#06B6D4'];
}

// Build the selectable graph windows (e.g. 5-Hour / Weekly) and a per-window
// extractor that pulls one numeric value per history entry for an account.
function buildOverviewWindows(provider, accounts) {
  if (provider === 'minimax') {
    const hasWeekly = accounts.some(a => (a.quotas || []).some(q => q.isWeekly || /^weekly_/.test(q.name || '')));
    const maxOver = (entry, match) => {
      let max = null;
      for (const k of Object.keys(entry)) {
        if (k === 'capturedAt' || !match(k)) continue;
        const v = entry[k];
        if (typeof v === 'number' && (max == null || v > max)) max = v;
      }
      return max;
    };
    const windows = [{ key: '5h', label: '5h Limit', extract: (d) => maxOver(d, k => !k.startsWith('Wkly ')) }];
    if (hasWeekly) windows.push({ key: 'weekly', label: 'Weekly Limit', extract: (d) => maxOver(d, k => k.startsWith('Wkly ')) });
    return windows;
  }
  if (provider === 'alibaba') {
    // Fixed windows; history entries are flat rows keyed by quota name.
    return alibabaQuotaOrder.map((key) => ({
      key,
      label: alibabaDisplayNames[key] || key,
      extract: (d) => (typeof d[key] === 'number' ? d[key] : null),
    }));
  }
  // Codex: one window per distinct quota name across accounts. History entries
  // are keyed by the same normalized quota name.
  const seen = new Map();
  for (const a of accounts) {
    for (const q of filterCodexQuotasForPlan(a.quotas || [], a.planType)) {
      if (!seen.has(q.name)) seen.set(q.name, q.displayName || codexDisplayNames[q.name] || q.name);
    }
  }
  return [...seen.entries()].map(([key, label]) => ({ key, label, extract: (d) => (typeof d[key] === 'number' ? d[key] : null) }));
}

// Dash patterns to distinguish quota windows of the same account on one chart.
const overviewWindowDashes = [[], [6, 4], [2, 3], [8, 3, 2, 3]];

// Draw a single chart with one line per (account × quota window), Anthropic-style
// - every account's 5-Hour and Weekly limits are shown together, no toggle.
export async function renderMultiAccountChart(provider, range, requestSeq) {
  const overview = State.accountsOverview && State.accountsOverview.provider === provider
    ? State.accountsOverview : null;
  let accounts = overview ? overview.accounts : [];
  // The cards fetch (fetchAccountsOverview) and this chart run concurrently in
  // refreshAll, so the account list may not be cached yet on first load.
  if (accounts.length === 0) {
    const endpoint = provider === 'minimax'
      ? `${API_BASE}/api/minimax/accounts/usage`
      : (provider === 'alibaba'
        ? `${API_BASE}/api/alibaba/accounts/usage`
        : `${API_BASE}/api/codex/accounts/usage`);
    try {
      const res = await authFetch(endpoint);
      if (res.ok) {
        const d = await res.json();
        accounts = Array.isArray(d.accounts) ? d.accounts : [];
        if (accounts.length) State.accountsOverview = { provider, accounts };
      }
    } catch (e) { reportDashboardError('renderMultiAccountChart', e); }
  }
  const windows = buildOverviewWindows(provider, accounts);
  if (windows.length === 0 || accounts.length === 0) return;

  const histories = await Promise.all(accounts.map(async (acc) => {
    const accId = acc.accountId || acc.id;
    try {
      const res = await authFetch(`${API_BASE}/api/history?range=${range}&provider=${provider}&account=${encodeURIComponent(accId)}`);
      if (!res.ok) return { acc, error: `HTTP ${res.status}`, status: res.status };
      const data = await res.json();
      const bodyError = historyBodyError(provider, data);
      if (bodyError) return { acc, error: bodyError, status: res.status };
      return { acc, data: Array.isArray(data) ? data : [] };
    } catch (e) {
      return { acc, error: e && e.message ? e.message : String(e), status: 0 };
    }
  }));

  if (State.historyRequestSeq !== requestSeq) return;
  if (!isAccountsOverviewMode(provider)) return;

  const failed = histories.find(h => h.error);
  if (failed) {
    warnHistoryFailure(provider, range, failed.error, failed.status);
    markHistoryFailureStale(provider, range, requestSeq, null);
    return;
  }

  const ctx = document.getElementById('usage-chart');
  if (!ctx || typeof Chart === 'undefined') return;
  if (State.chart) { State.chart.destroy(); State.chart = null; }
  Chart.register(crosshairPlugin);

  const colors = getThemeColors();
  const palette = multiAccountPalette();
  // One line per (account, window). Each line gets a distinct color so
  // same-account lines are easy to tell apart; dash style still hints the window.
  const datasets = [];
  let colorIdx = 0;
  histories.forEach((h) => {
    const accName = h.acc.accountName || h.acc.name || `Account ${h.acc.accountId || h.acc.id}`;
    windows.forEach((win, w) => {
      const points = h.data
        .map(d => ({ x: new Date(d.capturedAt), y: win.extract(d) }))
        .filter(p => p.y != null);
      if (points.length === 0) return; // account doesn't have this window
      const color = palette[colorIdx++ % palette.length];
      datasets.push({
        label: windows.length > 1 ? `${accName} · ${win.label}` : accName,
        data: points,
        borderColor: color,
        backgroundColor: 'transparent',
        borderDash: overviewWindowDashes[w % overviewWindowDashes.length],
        fill: false,
        tension: 0.4,
        borderWidth: 2,
        pointRadius: 0,
        pointHoverRadius: 4,
      });
    });
  });

  const rangeKey = String(range).toLowerCase();
  const timeUnit = ['7d', '30d', '15d'].includes(rangeKey) ? 'day' : 'hour';

  State.chart = new Chart(ctx, {
    type: 'line',
    data: { datasets },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      interaction: { mode: 'index', intersect: false },
      plugins: {
        legend: { labels: legendLabelOptions(colors) },
        tooltip: {
          mode: 'index', intersect: false,
          backgroundColor: colors.surfaceContainer || '#1E1E1E',
          titleColor: colors.onSurface || '#E6E1E5',
          bodyColor: colors.text || '#CAC4D0',
          borderColor: colors.outline || '#938F99',
          borderWidth: 1, padding: 12, usePointStyle: true,
          callbacks: {
            label: (c) => c.parsed.y == null ? null : `${c.dataset.label}: ${c.parsed.y.toFixed(1)}%`,
          },
        },
      },
      scales: {
        x: {
          type: 'time',
          time: { unit: timeUnit, displayFormats: { minute: 'HH:mm', hour: 'HH:mm', day: 'MMM d' } },
          grid: { color: colors.grid, drawBorder: false },
          ticks: { color: colors.text, maxTicksLimit: 6, source: 'auto' },
        },
        y: {
          min: 0, max: 100,
          grid: { color: colors.grid, drawBorder: false },
          ticks: { color: colors.text, callback: (v) => `${v}%` },
        },
      },
    },
  });
  recordChartRendered(provider, range);
}
