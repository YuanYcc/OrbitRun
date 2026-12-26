import { API_BASE, authFetch } from '../api/http.js';
import { getSegmentStyle, processDataWithGaps } from '../charts/options.js';
import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { formatDuration, formatDurationMins, formatNumber } from '../format.js';
import { copilotChartColorMap, copilotQuotaIcons } from '../quotas/colors.js';
import { copilotDisplayNames, quotaWord, statusConfig } from '../quotas/labels.js';
import { State } from '../state.js';
import { formatResetTime, setResetTimeElement } from '../time/format.js';
import { getThemeColors } from '../ui/colors.js';
import { animateValue } from '../ui/counters.js';
import { showDetailModal } from '../ui/modal.js';

// ── Copilot Dynamic Card Rendering ──

export function renderCopilotQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;

  // Build cards for each quota
  renderMarkup(container, quotas.map((q, i) => {
    const icon = copilotQuotaIcons[q.name] || '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>';
    const displayName = escapeHTML(quotaWord(q.displayName || copilotDisplayNames[q.name] || q.name));
    const displayPct = q.cardPercent != null ? q.cardPercent : (q.usagePercent || 0);
    const usagePct = displayPct.toFixed(1);
    const cardLabel = escapeHTML(q.cardLabel || 'Usage');
    const status = q.status || 'healthy';
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const countdownId = `countdown-copilot-${escapeHTML(q.name)}`;
    const progressId = `progress-copilot-${escapeHTML(q.name)}`;
    const percentId = `percent-copilot-${escapeHTML(q.name)}`;
    const fractionId = `fraction-copilot-${escapeHTML(q.name)}`;
    const statusId = `status-copilot-${escapeHTML(q.name)}`;
    const resetId = `reset-copilot-${escapeHTML(q.name)}`;

    // Format the usage fraction (remaining / entitlement or ∞ for unlimited)
    let fractionText = '';
    if (q.unlimited) {
      fractionText = '∞ Unlimited';
    } else {
      const used = q.entitlement - q.remaining;
      fractionText = `${formatNumber(used)} / ${formatNumber(q.entitlement)}`;
    }

    return `<article class="quota-card copilot-card" data-quota="${escapeHTML(q.name)}" data-provider="copilot" role="button" tabindex="0" aria-label="View ${displayName} details" style="animation-delay: ${i * 60}ms">
      <header class="card-header">
        <h2 class="quota-title">
          <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
          ${displayName}
          ${q.unlimited ? '<span class="unlimited-badge">∞</span>' : ''}
        </h2>
        <span class="countdown" id="${countdownId}">${q.timeUntilResetSeconds > 0 ? escapeHTML(formatDuration(q.timeUntilResetSeconds)) : '--:--'}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="${percentId}">${q.unlimited ? '0' : usagePct}%</span>
        <span class="usage-fraction" id="${fractionId}">${fractionText}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${q.unlimited ? 0 : Math.round(displayPct)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="${progressId}" style="width: ${q.unlimited ? 0 : usagePct}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      <footer class="card-footer">
        <span class="status-badge" id="${statusId}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="${resetId}"${q.resetDate ? ` data-reset-at="${escapeHTML(q.resetDate)}"` : ''}>${q.resetDate ? escapeHTML(formatResetTime(q.resetDate)) : ''}</span>
      </footer>
    </article>`;
  }).join(''));

  // Re-attach modal click handlers for new cards
  container.querySelectorAll('.quota-card[role="button"]').forEach(card => {
    const handler = () => {
      const providerCol = card.closest('.provider-column');
      const providerOverride = providerCol ? providerCol.dataset.provider : 'copilot';
      openCopilotModal(card.dataset.quota, providerOverride);
    };
    card.addEventListener('click', handler);
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handler(); }
    });
  });
}

export function updateCopilotCard(quota) {
  const key = `copilot-${quota.name}`;
  const prev = State.currentQuotas[key];
  State.currentQuotas[key] = {
    percent: quota.usagePercent || 0,
    usage: quota.entitlement - quota.remaining,
    limit: quota.entitlement,
    remaining: quota.remaining,
    unlimited: quota.unlimited,
    status: quota.status || 'healthy',
    renewsAt: quota.resetDate,
    timeUntilReset: quota.timeUntilReset,
    timeUntilResetSeconds: quota.timeUntilResetSeconds || 0,
    name: quota.name,
    displayName: quota.displayName
  };

  const progressEl = document.getElementById(`progress-copilot-${quota.name}`);
  const percentEl = document.getElementById(`percent-copilot-${quota.name}`);
  const fractionEl = document.getElementById(`fraction-copilot-${quota.name}`);
  const statusEl = document.getElementById(`status-copilot-${quota.name}`);
  const resetEl = document.getElementById(`reset-copilot-${quota.name}`);
  const countdownEl = document.getElementById(`countdown-copilot-${quota.name}`);

  const rawPct = quota.cardPercent != null ? quota.cardPercent : (quota.usagePercent || 0);
  const usagePct = quota.unlimited ? 0 : rawPct.toFixed(1);
  const status = quota.status || 'healthy';

  if (progressEl) {
    progressEl.style.width = `${usagePct}%`;
    progressEl.setAttribute('data-status', status);
    const bar = progressEl.parentElement;
    if (bar) bar.setAttribute('aria-valuenow', quota.unlimited ? 0 : Math.round(rawPct));
  }
  if (percentEl) {
    const oldVal = prev ? prev.percent : 0;
    if (!quota.unlimited && Math.abs(oldVal - rawPct) > 0.2) {
      animateValue(percentEl, oldVal, rawPct, 400, v => `${v.toFixed(1)}%`);
    } else {
      percentEl.textContent = quota.unlimited ? '0%' : `${usagePct}%`;
    }
  }
  if (fractionEl) {
    if (quota.unlimited) {
      fractionEl.textContent = '∞ Unlimited';
    } else {
      const used = quota.entitlement - quota.remaining;
      fractionEl.textContent = `${formatNumber(used)} / ${formatNumber(quota.entitlement)}`;
    }
  }
  if (statusEl) {
    const config = statusConfig[status] || statusConfig.healthy;
    statusEl.setAttribute('data-status', status);
    renderStatus(statusEl, config.icon, config.label);
  }
  if (resetEl) setResetTimeElement(resetEl, quota.resetDate);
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

// Copilot quota detail modal
export function openCopilotModal(quotaName, providerOverride) {
  const key = `copilot-${quotaName}`;
  const data = State.currentQuotas[key];
  if (!data) return;

  const modal = document.getElementById('detail-modal');
  const titleEl = document.getElementById('modal-title');
  const bodyEl = document.getElementById('modal-body');
  if (!modal || !bodyEl) return;

  const displayName = data.displayName || copilotDisplayNames[quotaName] || quotaName;
  titleEl.textContent = displayName;

  const usagePct = data.unlimited ? 0 : (data.percent || 0).toFixed(1);
  const used = data.unlimited ? 0 : (data.limit - data.remaining);

  renderMarkup(bodyEl, `
    <div class="modal-stats-grid">
      <div class="modal-stat">
        <span class="modal-stat-label">Usage</span>
        <span class="modal-stat-value">${usagePct}%</span>
      </div>
      <div class="modal-stat">
        <span class="modal-stat-label">Used / Total</span>
        <span class="modal-stat-value">${data.unlimited ? '∞' : formatNumber(used) + ' / ' + formatNumber(data.limit)}</span>
      </div>
      <div class="modal-stat">
        <span class="modal-stat-label">Status</span>
        <span class="modal-stat-value" data-status="${escapeHTML(data.status)}">${escapeHTML((statusConfig[data.status] || statusConfig.healthy).label)}</span>
      </div>
      <div class="modal-stat">
        <span class="modal-stat-label">Resets In</span>
        <span class="modal-stat-value">${escapeHTML(data.timeUntilResetSeconds > 0 ? formatDuration(data.timeUntilResetSeconds) : '--')}</span>
      </div>
    </div>
    <div class="modal-chart-container">
      <canvas id="modal-chart" height="200"></canvas>
    </div>
    <h4 class="modal-section-title">Recent Cycles</h4>
    <table class="modal-cycles-table">
      <thead><tr><th>Cycle</th><th>Duration</th><th>Peak Used</th><th>Total Delta</th></tr></thead>
      <tbody id="modal-cycles-tbody"><tr><td colspan="4">Loading...</td></tr></tbody>
    </table>
  `);

  showDetailModal(modal);

  loadCopilotModalChart(quotaName);
  loadCopilotModalCycles(quotaName);
}

async function loadCopilotModalChart(quotaName) {
  const range = State.currentRange || '6h';
  const rangeKey = range.toLowerCase();
  const timeUnit = ['7d', '30d', '15d'].includes(rangeKey) ? 'day' : 'hour';
  try {
    const res = await authFetch(`${API_BASE}/api/history?range=${range}&provider=copilot`);
    if (!res.ok) return;
    const history = await res.json();
    if (!history || history.length === 0) return;

    // Extract data points for this quota
    const data = history.filter(h => {
      if (!h.quotas) return false;
      return h.quotas.some(q => q.name === quotaName);
    }).map(h => {
      const q = h.quotas.find(q => q.name === quotaName);
      return { capturedAt: h.capturedAt, usagePercent: q ? q.usagePercent : 0 };
    });

    if (data.length === 0) return;

    const canvas = document.getElementById('modal-chart');
    if (!canvas) return;
    const ctx = canvas.getContext('2d');

    // Clean up existing chart if any
    if (State.modalChart) {
      State.modalChart.destroy();
      State.modalChart = null;
    }

    const colors = getThemeColors();
    const rawData = data.map(d => ({ x: new Date(d.capturedAt), y: d.usagePercent }));
    const processed = processDataWithGaps(rawData, range);
    const maxVal = Math.max(...data.map(d => d.usagePercent), 10);
    const yMax = Math.min(Math.ceil(maxVal / 10) * 10 + 10, 110);

    State.modalChart = new Chart(ctx, {
      type: 'line',
      data: {
        datasets: [(() => { const c = copilotChartColorMap[quotaName] || { border: '#6e40c9', bg: 'rgba(110, 64, 201, 0.08)' }; return {
          label: copilotDisplayNames[quotaName] || quotaName,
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
  } catch (err) { reportDashboardError('loadCopilotModalChart', err); }
}

async function loadCopilotModalCycles(quotaName) {
  try {
    const res = await authFetch(`${API_BASE}/api/cycles?type=${quotaName}&provider=copilot`);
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
        <td>${formatNumber(cycle.peakUsed || 0)}</td>
        <td>${formatNumber(cycle.totalDelta || 0)}</td>
      </tr>`;
    }).join(''));
  } catch (err) { reportDashboardError('loadCopilotModalCycles', err); }
}
