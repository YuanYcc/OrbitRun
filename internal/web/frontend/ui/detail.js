import { alibabaAccountParam, codexAccountParam, minimaxAccountParam } from '../accounts/params.js';
import { API_BASE, authFetch } from '../api/http.js';
import { getSegmentStyle, processDataWithGaps } from '../charts/options.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { formatDuration, formatNumber } from '../format.js';
import { quotaNames, statusConfig, zaiQuotaLabel } from '../quotas/labels.js';
import { State, getCurrentProvider } from '../state.js';
import { getThemeColors } from './colors.js';
import { hideDetailModal, showDetailModal } from './modal.js';

// ── KPI Card Modal ──

export function openModal(quotaType, providerOverride) {
  const modal = document.getElementById('detail-modal');
  const titleEl = document.getElementById('modal-title');
  const bodyEl = document.getElementById('modal-body');
  if (!modal || !bodyEl) return;

  // In "both" mode with a specific provider override, resolve the correct state key
  const currentProv = getCurrentProvider();
  const effectiveProvider = (currentProv === 'both' && providerOverride) ? providerOverride : currentProv;

  let quotaKey = quotaType;
  if (currentProv === 'both' && providerOverride === 'synthetic' && quotaType === 'toolCalls') {
    quotaKey = 'toolCalls_syn';
  } else if (currentProv === 'both' && providerOverride === 'zai' && quotaType === 'toolCalls') {
    quotaKey = 'toolCalls_zai';
  }

  const data = State.currentQuotas[quotaKey];
  if (!data) return;

  const zaiQuotaNames = {
    tokensLimit: zaiQuotaLabel('tokensLimit', 'Tokens Limit'),
    timeLimit: zaiQuotaLabel('timeLimit', 'Time Limit'),
    toolCalls: 'Tool Calls',
  };
  const names = effectiveProvider === 'zai' ? zaiQuotaNames : quotaNames;
  titleEl.textContent = names[quotaType] || quotaType;

  const statusCfg = statusConfig[data.status] || statusConfig.healthy;
  const timeLeft = formatDuration(data.timeUntilResetSeconds);
  const pctUsed = data.percent.toFixed(1);
  const remaining = data.limit - data.usage;

  renderMarkup(bodyEl, `
    <div class="modal-kpi-row">
      <div class="modal-kpi">
        <div class="modal-kpi-value">${pctUsed}%</div>
        <div class="modal-kpi-label">Usage</div>
      </div>
      <div class="modal-kpi">
        <div class="modal-kpi-value">${formatNumber(data.usage)}</div>
        <div class="modal-kpi-label">Used</div>
      </div>
      <div class="modal-kpi">
        <div class="modal-kpi-value">${formatNumber(remaining)}</div>
        <div class="modal-kpi-label">Remaining</div>
      </div>
      <div class="modal-kpi">
        <div class="modal-kpi-value">${escapeHTML(timeLeft)}</div>
        <div class="modal-kpi-label">Until Reset</div>
      </div>
    </div>
    <h3 class="modal-section-title">Usage History</h3>
    <div class="modal-chart-container">
      <canvas id="modal-chart"></canvas>
    </div>
    ${data.insight ? `<h3 class="modal-section-title">Insight</h3><div class="modal-insight">${escapeHTML(data.insight)}</div>` : ''}
    <h3 class="modal-section-title">Recent Cycles</h3>
    <div class="table-wrapper">
      <table class="data-table" id="modal-cycles-table">
        <thead><tr><th>Cycle</th><th>Duration</th><th>Peak</th><th>Total</th><th>Rate</th></tr></thead>
        <tbody id="modal-cycles-tbody"><tr><td colspan="5" class="empty-state">Loading...</td></tr></tbody>
      </table>
    </div>
  `);

  showDetailModal(modal);

  // Fetch modal-specific data (use effectiveProvider to avoid "both" API responses)
  loadModalChart(quotaType, effectiveProvider);
  loadModalCycles(quotaType, effectiveProvider);
}

async function loadModalChart(quotaType, effectiveProvider) {
  const ctx = document.getElementById('modal-chart');
  if (!ctx || typeof Chart === 'undefined') return;

  // Destroy previous modal chart
  if (State.modalChart) {
    State.modalChart.destroy();
    State.modalChart = null;
  }

  const range = State.currentRange || '6h';
  const rangeKey = range.toLowerCase();
  const timeUnit = ['7d', '30d', '15d'].includes(rangeKey) ? 'day' : 'hour';

  const provider = effectiveProvider || getCurrentProvider();
  try {
    const res = await authFetch(`${API_BASE}/api/history?range=${range}&provider=${provider}`);
    if (!res.ok) return;
    const data = await res.json();
    if (!Array.isArray(data) || data.length === 0) return;
    const historyRows = data;
    let datasetKey;
    if (provider === 'zai') {
      datasetKey = quotaType === 'tokensLimit' ? 'tokensPercent' : quotaType === 'toolCalls' ? 'toolCallsPercent' : 'timePercent';
    } else {
      datasetKey = quotaType === 'subscription' ? 'subscriptionPercent' : quotaType === 'search' ? 'searchPercent' : 'toolCallsPercent';
    }
    const style = getComputedStyle(document.documentElement);
    const colorMap = { subscription: style.getPropertyValue('--chart-subscription').trim() || '#0D9488', search: style.getPropertyValue('--chart-search').trim() || '#F59E0B', toolCalls: style.getPropertyValue('--chart-toolcalls').trim() || '#3B82F6', tokensLimit: style.getPropertyValue('--chart-subscription').trim() || '#0D9488', timeLimit: style.getPropertyValue('--chart-search').trim() || '#F59E0B' };
    const bgMap = { subscription: 'rgba(13,148,136,0.08)', search: 'rgba(245,158,11,0.08)', toolCalls: 'rgba(59,130,246,0.08)', tokensLimit: 'rgba(13,148,136,0.08)', timeLimit: 'rgba(245,158,11,0.08)' };

    const colors = getThemeColors();
    const rawData = historyRows.map(d => ({ x: new Date(d.capturedAt), y: d[datasetKey] }));
    const processed = processDataWithGaps(rawData, range);
    const maxVal = Math.max(...historyRows.map(d => d[datasetKey]), 0);

    // Dynamic Y-axis: if max is 0 or very low, show up to 10%
    // Otherwise add 20% padding, rounded to nearest 5
    let yMax;
    if (maxVal <= 0) {
      yMax = 10;
    } else if (maxVal < 5) {
      yMax = 10;
    } else {
      yMax = Math.min(Math.max(Math.ceil((maxVal * 1.2) / 5) * 5, 10), 100);
    }

    State.modalChart = new Chart(ctx, {
      type: 'line',
      data: {
        datasets: [{
          label: (provider === 'zai'
            ? { tokensLimit: zaiQuotaLabel('tokensLimit', 'Tokens Limit'), timeLimit: zaiQuotaLabel('timeLimit', 'Time Limit'), toolCalls: 'Tool Calls' }
            : quotaNames)[quotaType] || quotaType,
          data: processed.data,
          borderColor: colorMap[quotaType] || '#3B82F6',
          backgroundColor: bgMap[quotaType] || 'rgba(59,130,246,0.08)',
          fill: true,
          tension: 0.3,
          borderWidth: 2.5,
          pointRadius: processed.pointRadii,
          pointHoverRadius: 5,
          spanGaps: true,
          segment: getSegmentStyle(processed.gapSegments, colorMap[quotaType] || '#3B82F6')
        }]
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        plugins: {
          legend: { display: false },
          tooltip: {
            backgroundColor: colors.surfaceContainer,
            titleColor: colors.onSurface,
            bodyColor: colors.text,
            borderColor: colors.outline,
            borderWidth: 1,
            callbacks: { label: c => `${c.parsed.y.toFixed(1)}%` }
          }
        },
        scales: {
          x: { type: 'time', time: { unit: timeUnit, displayFormats: { minute: 'HH:mm', hour: ['7d', '30d', '15d', '24h', '3d'].includes(rangeKey) ? 'MMM d, HH:mm' : 'HH:mm', day: 'MMM d' } }, grid: { color: colors.grid, drawBorder: false }, ticks: { color: colors.text, maxTicksLimit: 6, source: 'auto' } },
          y: { grid: { color: colors.grid, drawBorder: false }, ticks: { color: colors.text, callback: v => v + '%' }, min: 0, max: yMax }
        }
      }
    });
  } catch (err) {
    reportDashboardError('loadModalChart', err);
  }
}

function showCycleMessage(tbody, message) {
  const row = document.createElement('tr');
  const cell = document.createElement('td');
  cell.colSpan = 5;
  cell.className = 'empty-state';
  cell.textContent = message;
  row.append(cell);
  tbody.replaceChildren(row);
}

function modalCycleRow(cycle, now) {
  const row = document.createElement('tr');
  const cell = value => {
    const td = document.createElement('td');
    td.textContent = value;
    row.append(td);
    return td;
  };
  const id = cell(`#${cycle.id}`);
  const active = !cycle.cycleEnd;
  if (active) {
    const badge = document.createElement('span');
    badge.className = 'badge';
    badge.textContent = 'Active';
    id.append(' ', badge);
  }

  const end = active ? now : Date.parse(cycle.cycleEnd);
  const seconds = (end - Date.parse(cycle.cycleStart)) / 1000;
  const delta = Number(cycle.totalDelta);
  const peak = Number(cycle.peakRequests);
  cell(seconds >= 0 ? formatDuration(seconds) : '-');
  cell(Number.isFinite(peak) ? formatNumber(peak) : '-');
  cell(Number.isFinite(delta) ? formatNumber(delta) : '-');
  cell(seconds > 0 && Number.isFinite(delta) ? formatNumber(delta * 3600 / seconds) + '/hr' : '-');
  return row;
}

async function loadModalCycles(quotaType, effectiveProvider) {
  // Keep this request bound to its original modal if another card opens first.
  const tbody = document.getElementById('modal-cycles-tbody');
  if (!tbody) return;
  const provider = effectiveProvider || getCurrentProvider();
  let apiType;
  if (provider === 'zai') {
    apiType = quotaType === 'tokensLimit' ? 'tokens' : 'time';
  } else {
    apiType = quotaType === 'toolCalls' ? 'toolcall' : quotaType;
  }
  try {
    const accountParam = provider === 'codex' ? codexAccountParam() : provider === 'minimax' ? minimaxAccountParam() : provider === 'alibaba' ? alibabaAccountParam() : '';
    const res = await authFetch(`${API_BASE}/api/cycles?type=${apiType}&provider=${provider}${accountParam}`);
    if (!res.ok) throw new Error('Cycle request failed');
    const cycles = await res.json();
    if (!Array.isArray(cycles)) throw new TypeError('Expected cycle list');
    if (!cycles.length) {
      showCycleMessage(tbody, 'No cycles yet.');
      return;
    }
    const now = Date.now();
    tbody.replaceChildren(...cycles.slice(0, 5).map(cycle => modalCycleRow(cycle, now)));
  } catch (err) {
    showCycleMessage(tbody, 'Could not load cycles.');
    reportDashboardError('loadModalCycles', err);
  }
}

export function closeModal() {
  const modal = document.getElementById('detail-modal');
  if (!modal || modal.hidden) return;
  hideDetailModal(modal);
  // Destroy modal chart to free memory
  if (State.modalChart) {
    State.modalChart.destroy();
    State.modalChart = null;
  }
}
