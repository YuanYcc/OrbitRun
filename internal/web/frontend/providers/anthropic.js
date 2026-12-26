import { anthropicAccountParam } from '../accounts/params.js';
import { API_BASE, authFetch } from '../api/http.js';
import { getSegmentStyle, processDataWithGaps } from '../charts/options.js';
import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { formatDuration, formatDurationMins, formatNumber } from '../format.js';
import { anthropicChartColorMap, anthropicQuotaIcons, anthropicQuotaLabel } from '../quotas/anthropic.js';
import { freshnessLabel, quotaWord, statusConfig } from '../quotas/labels.js';
import { State } from '../state.js';
import { formatResetTime, setResetTimeElement } from '../time/format.js';
import { getThemeColors } from '../ui/colors.js';
import { animateValue } from '../ui/counters.js';
import { showDetailModal } from '../ui/modal.js';

export function renderAnthropicQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;

  // Build cards for each quota
  renderMarkup(container, quotas.map((q, i) => {
    const icon = anthropicQuotaIcons[q.name] || '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>';
    const displayName = escapeHTML(quotaWord(q.displayName || anthropicQuotaLabel(q.name)));
    const cardLabel = escapeHTML(quotaWord(q.cardLabel || 'Utilization'));
    const displayPct = q.cardPercent != null ? q.cardPercent : (q.utilization || 0);
    const utilPct = displayPct.toFixed(1);
    const status = q.status || 'healthy';
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const safeName = escapeHTML(q.name);
    const countdownId = `countdown-anth-${safeName}`;
    const progressId = `progress-anth-${safeName}`;
    const percentId = `percent-anth-${safeName}`;
    const statusId = `status-anth-${safeName}`;
    const resetId = `reset-anth-${safeName}`;

    return `<article class="quota-card anthropic-card${q.isStale ? ' stale-card' : ''}" data-quota="${safeName}" data-provider="anthropic" role="button" tabindex="0" aria-label="View ${displayName} details" style="animation-delay: ${i * 60}ms">
      <header class="card-header">
        <h2 class="quota-title">
          <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
          ${displayName}
        </h2>
        <span class="countdown" id="${countdownId}">${q.timeUntilResetSeconds > 0 ? escapeHTML(formatDuration(q.timeUntilResetSeconds)) : '--:--'}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="${percentId}">${utilPct}%</span>
        <span class="usage-fraction">${cardLabel}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(displayPct)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="${progressId}" style="width: ${utilPct}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      ${q.ageSeconds != null ? `<div class="card-freshness${q.isStale ? ' stale' : ''}">${escapeHTML(freshnessLabel(q))}</div>` : ''}
      <footer class="card-footer">
        <span class="status-badge" id="${statusId}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="${resetId}"${q.resetsAt ? ` data-reset-at="${escapeHTML(q.resetsAt)}"` : ''}>${q.resetsAt ? escapeHTML(formatResetTime(q.resetsAt)) : ''}</span>
      </footer>
    </article>`;
  }).join(''));

  // Re-attach modal click handlers for new cards
  container.querySelectorAll('.quota-card[role="button"]').forEach(card => {
    const handler = () => {
      const providerCol = card.closest('.provider-column');
      const providerOverride = providerCol ? providerCol.dataset.provider : 'anthropic';
      openAnthropicModal(card.dataset.quota, providerOverride);
    };
    card.addEventListener('click', handler);
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handler(); }
    });
  });
}

export function updateAnthropicCard(quota) {
  const key = `anth-${quota.name}`;
  const prev = State.currentQuotas[key];
  State.currentQuotas[key] = {
    percent: quota.utilization || 0,
    usage: quota.utilization || 0,
    limit: 100,
    status: quota.status || 'healthy',
    renewsAt: quota.resetsAt,
    timeUntilReset: quota.timeUntilReset,
    timeUntilResetSeconds: quota.timeUntilResetSeconds || 0,
    name: quota.name,
    displayName: quota.displayName,
    source: quota.source || '',
    ageSeconds: quota.ageSeconds || 0,
    isStale: quota.isStale || false
  };

  const progressEl = document.getElementById(`progress-anth-${quota.name}`);
  const percentEl = document.getElementById(`percent-anth-${quota.name}`);
  const statusEl = document.getElementById(`status-anth-${quota.name}`);
  const resetEl = document.getElementById(`reset-anth-${quota.name}`);
  const countdownEl = document.getElementById(`countdown-anth-${quota.name}`);

  const displayPct = quota.cardPercent != null ? quota.cardPercent : (quota.utilization || 0);
  const utilPct = displayPct.toFixed(1);
  const status = quota.status || 'healthy';

  if (progressEl) {
    progressEl.style.width = `${utilPct}%`;
    progressEl.setAttribute('data-status', status);
    const bar = progressEl.parentElement;
    if (bar) bar.setAttribute('aria-valuenow', Math.round(displayPct));
  }
  if (percentEl) {
    const oldVal = prev ? prev.percent : 0;
    if (Math.abs(oldVal - displayPct) > 0.2) {
      animateValue(percentEl, oldVal, displayPct, 400, v => `${v.toFixed(1)}%`);
    } else {
      percentEl.textContent = `${utilPct}%`;
    }
  }
  if (statusEl) {
    const config = statusConfig[status] || statusConfig.healthy;
    statusEl.setAttribute('data-status', status);
    renderStatus(statusEl, config.icon, config.label);
  }
  if (resetEl) setResetTimeElement(resetEl, quota.resetsAt);
  if (countdownEl) {
    if (quota.timeUntilResetSeconds > 0) {
      countdownEl.textContent = formatDuration(quota.timeUntilResetSeconds);
      countdownEl.classList.toggle('imminent', quota.timeUntilResetSeconds < 1800);
      countdownEl.style.display = '';
    } else {
      countdownEl.style.display = 'none';
    }
  }
}

// Anthropic quota detail modal
function openAnthropicModal(quotaName, providerOverride) {
  const key = `anth-${quotaName}`;
  const data = State.currentQuotas[key];
  if (!data) return;

  const modal = document.getElementById('detail-modal');
  const titleEl = document.getElementById('modal-title');
  const bodyEl = document.getElementById('modal-body');
  if (!modal || !bodyEl) return;

  const displayName = data.displayName || anthropicQuotaLabel(quotaName);
  titleEl.textContent = displayName;

  const statusCfg = statusConfig[data.status] || statusConfig.healthy;
  const timeLeft = data.timeUntilResetSeconds > 0 ? formatDuration(data.timeUntilResetSeconds) : 'N/A';
  const sourceKpi = data.source ? `
      <div class="modal-kpi">
        <div class="modal-kpi-value">${data.source === 'statusline' ? '\u{1F7E2} Live' : '\u{1F310} API'}</div>
        <div class="modal-kpi-label">Source${escapeHTML(data.ageSeconds ? ' \u00B7 ' + freshnessLabel({source: data.source, ageSeconds: data.ageSeconds}) : '')}</div>
      </div>` : '';

  renderMarkup(bodyEl, `
    <div class="modal-kpi-row">
      <div class="modal-kpi">
        <div class="modal-kpi-value">${data.percent.toFixed(1)}%</div>
        <div class="modal-kpi-label">Utilization</div>
      </div>
      <div class="modal-kpi">
        <div class="modal-kpi-value"><span class="status-badge" data-status="${escapeHTML(data.status)}"><svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>${escapeHTML(statusCfg.label)}</span></div>
        <div class="modal-kpi-label">Status</div>
      </div>
      <div class="modal-kpi">
        <div class="modal-kpi-value">${escapeHTML(timeLeft)}</div>
        <div class="modal-kpi-label">Until Reset</div>
      </div>
      ${sourceKpi}
    </div>
    <h3 class="modal-section-title">Usage History</h3>
    <div class="modal-chart-container">
      <canvas id="modal-chart"></canvas>
    </div>
    <h3 class="modal-section-title">Recent Cycles</h3>
    <div class="table-wrapper">
      <table class="data-table" id="modal-cycles-table">
        <thead><tr><th>Cycle</th><th>Duration</th><th>Peak %</th><th>Total %</th></tr></thead>
        <tbody id="modal-cycles-tbody"><tr><td colspan="4" class="empty-state">Loading...</td></tr></tbody>
      </table>
    </div>
  `);

  showDetailModal(modal);

  // Load chart and cycles for this Anthropic quota
  loadAnthropicModalChart(quotaName);
  loadAnthropicModalCycles(quotaName);
}

async function loadAnthropicModalChart(quotaName) {
  const ctx = document.getElementById('modal-chart');
  if (!ctx || typeof Chart === 'undefined') return;
  if (State.modalChart) { State.modalChart.destroy(); State.modalChart = null; }

  const range = State.currentRange || '6h';
  const rangeKey = range.toLowerCase();
  const timeUnit = ['7d', '30d', '15d'].includes(rangeKey) ? 'day' : 'hour';

  try {
    const res = await authFetch(`${API_BASE}/api/history?range=${range}&provider=anthropic${anthropicAccountParam()}`);
    if (!res.ok) return;
    const data = await res.json();
    if (!Array.isArray(data) || data.length === 0) return;

    const colors = getThemeColors();
    const rawData = data.map(d => ({ x: new Date(d.capturedAt), y: d[quotaName] || 0 }));
    const processed = processDataWithGaps(rawData, range);
    const maxVal = Math.max(...data.map(d => d[quotaName] || 0), 0);
    let yMax = maxVal <= 0 ? 10 : maxVal < 5 ? 10 : Math.min(Math.max(Math.ceil((maxVal * 1.2) / 5) * 5, 10), 100);

    State.modalChart = new Chart(ctx, {
      type: 'line',
      data: {
        datasets: [(() => { const c = anthropicChartColorMap[quotaName] || { border: '#D97706', bg: 'rgba(217, 119, 6, 0.08)' }; return {
          label: anthropicQuotaLabel(quotaName),
          data: processed.data,
          borderColor: c.border,
          backgroundColor: c.bg,
          fill: true,
          tension: 0.3,
          borderWidth: 2.5,
          pointRadius: processed.pointRadii,
          pointHoverRadius: 5,
          spanGaps: true,
          segment: getSegmentStyle(processed.gapSegments, c.border)
        }; })()]
      },
      options: {
        responsive: true, maintainAspectRatio: false,
        plugins: {
          legend: { display: false },
          tooltip: { backgroundColor: colors.surfaceContainer, titleColor: colors.onSurface, bodyColor: colors.text, borderColor: colors.outline, borderWidth: 1, callbacks: { label: c => `${c.parsed.y.toFixed(1)}%` } }
        },
        scales: {
          x: { type: 'time', time: { unit: timeUnit, displayFormats: { minute: 'HH:mm', hour: ['7d', '30d', '15d', '24h', '3d'].includes(rangeKey) ? 'MMM d, HH:mm' : 'HH:mm', day: 'MMM d' } }, grid: { color: colors.grid, drawBorder: false }, ticks: { color: colors.text, maxTicksLimit: 6, source: 'auto' } },
          y: { grid: { color: colors.grid, drawBorder: false }, ticks: { color: colors.text, callback: v => v + '%' }, min: 0, max: yMax }
        }
      }
    });
  } catch (err) { reportDashboardError('loadAnthropicModalChart', err); }
}

async function loadAnthropicModalCycles(quotaName) {
  try {
    const res = await authFetch(`${API_BASE}/api/cycles?type=${quotaName}&provider=anthropic${anthropicAccountParam()}`);
    if (!res.ok) return;
    const cycles = await res.json();
    const tbody = document.getElementById('modal-cycles-tbody');
    if (!tbody) return;
    const recent = cycles.slice(0, 5);
    if (recent.length === 0) {
      renderMarkup(tbody, '<tr><td colspan="4" class="empty-state">No cycles yet.</td></tr>');
      return;
    }
    renderMarkup(tbody, recent.map(cycle => {
      const start = new Date(cycle.cycleStart);
      const end = cycle.cycleEnd ? new Date(cycle.cycleEnd) : new Date();
      const durationMins = Math.round((end - start) / 60000);
      const isActive = !cycle.cycleEnd;
      return `<tr>
        <td>#${escapeHTML(cycle.id)}${isActive ? ' <span class="badge">Active</span>' : ''}</td>
        <td>${escapeHTML(formatDurationMins(durationMins))}</td>
        <td>${formatNumber(cycle.peakUtilization || 0)}%</td>
        <td>${formatNumber(cycle.totalDelta || 0)}%</td>
      </tr>`;
    }).join(''));
  } catch (err) { reportDashboardError('loadAnthropicModalCycles', err); }
}
