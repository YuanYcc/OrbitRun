import { API_BASE, authFetch } from '../api/http.js';
import { renderPercentModalChart } from '../charts/percent.js';
import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { formatDuration, formatDurationMins, formatNumber } from '../format.js';
import { geminiDisplayNames, statusConfig } from '../quotas/labels.js';
import { State } from '../state.js';
import { formatResetTime, setResetTimeElement } from '../time/format.js';
import { animateValue } from '../ui/counters.js';
import { showDetailModal } from '../ui/modal.js';

// ── Antigravity Dynamic Card Rendering ──

// Antigravity model icons by model ID pattern
const antigravityQuotaIcons = {
  'claude': '<path d="M12 2L2 7l10 5 10-5-10-5zM2 17l10 5 10-5M2 12l10 5 10-5"/>',
  'gemini': '<polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/>',
  'gpt': '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>',
  'default': '<path d="M12 2L2 7l10 5 10-5-10-5zM2 17l10 5 10-5M2 12l10 5 10-5"/>'
};

function getAntigravityIcon(modelId) {
  const lower = (modelId || '').toLowerCase();
  if (lower.includes('claude')) return antigravityQuotaIcons['claude'];
  if (lower.includes('gpt')) return antigravityQuotaIcons['gpt'];
  if (lower.includes('gemini')) return antigravityQuotaIcons['gemini'];
  return antigravityQuotaIcons['default'];
}

export function updateAntigravitySourceBadge(source) {
  const badge = document.getElementById('antigravity-source-badge');
  if (!badge) return;
  const labels = { cli: 'agy CLI', ide: 'IDE' };
  const label = labels[source];
  if (!label) {
    badge.hidden = true;
    return;
  }
  badge.textContent = `Source: ${label}`;
  badge.hidden = false;
}

export function renderAntigravityQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;

  renderMarkup(container, quotas.map((q, i) => {
    const icon = getAntigravityIcon(q.modelId);
    const displayName = escapeHTML(q.displayName || q.label || q.modelId);
    const displayPct = q.cardPercent != null ? q.cardPercent : (q.usagePercent || 0);
    const usagePct = displayPct.toFixed(1);
    const cardLabel = escapeHTML(q.cardLabel || 'Usage');
    const status = q.status || 'healthy';
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const countdownId = `countdown-antigravity-${escapeHTML(q.modelId)}`;
    const progressId = `progress-antigravity-${escapeHTML(q.modelId)}`;
    const percentId = `percent-antigravity-${escapeHTML(q.modelId)}`;
    const fractionId = `fraction-antigravity-${escapeHTML(q.modelId)}`;
    const statusId = `status-antigravity-${escapeHTML(q.modelId)}`;
    const resetId = `reset-antigravity-${escapeHTML(q.modelId)}`;

    // Format the remaining percent (leave as-is - separate fallback computation)
    const remainingPct = (q.remainingPercent || 0).toFixed(1);
    const fractionText = q.cardPercent != null ? `${cardLabel}` : `${remainingPct}% remaining`;

    return `<article class="quota-card antigravity-card" data-quota="${escapeHTML(q.modelId)}" data-provider="antigravity" role="button" tabindex="0" aria-label="View ${displayName} details" style="animation-delay: ${i * 60}ms">
      <header class="card-header">
        <h2 class="quota-title">
          <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
          ${displayName}
          ${q.isExhausted ? '<span class="exhausted-badge">Exhausted</span>' : ''}
        </h2>
        <span class="countdown" id="${countdownId}">${q.timeUntilResetSeconds > 0 ? escapeHTML(formatDuration(q.timeUntilResetSeconds)) : '--:--'}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="${percentId}">${usagePct}%</span>
        <span class="usage-fraction" id="${fractionId}">${fractionText}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(displayPct)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="${progressId}" style="width: ${usagePct}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      <footer class="card-footer">
        <span class="status-badge" id="${statusId}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="${resetId}"${q.resetTime ? ` data-reset-at="${escapeHTML(q.resetTime)}"` : ''}>${q.resetTime ? escapeHTML(formatResetTime(q.resetTime)) : ''}</span>
      </footer>
    </article>`;
  }).join(''));

  // Re-attach modal click handlers for new cards
  container.querySelectorAll('.quota-card[role="button"]').forEach(card => {
    const handler = () => {
      const providerCol = card.closest('.provider-column');
      const providerOverride = providerCol ? providerCol.dataset.provider : 'antigravity';
      openAntigravityModal(card.dataset.quota, providerOverride);
    };
    card.addEventListener('click', handler);
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handler(); }
    });
  });
}

export function updateAntigravityCard(quota) {
  const key = `antigravity-${quota.modelId}`;
  const prev = State.currentQuotas[key];
  State.currentQuotas[key] = {
    percent: quota.usagePercent || 0,
    remainingFraction: quota.remainingFraction,
    remainingPercent: quota.remainingPercent,
    isExhausted: quota.isExhausted,
    status: quota.status || 'healthy',
    resetTime: quota.resetTime,
    timeUntilReset: quota.timeUntilReset,
    timeUntilResetSeconds: quota.timeUntilResetSeconds || 0,
    modelId: quota.modelId,
    label: quota.label,
    displayName: quota.displayName
  };

  const progressEl = document.getElementById(`progress-antigravity-${quota.modelId}`);
  const percentEl = document.getElementById(`percent-antigravity-${quota.modelId}`);
  const fractionEl = document.getElementById(`fraction-antigravity-${quota.modelId}`);
  const statusEl = document.getElementById(`status-antigravity-${quota.modelId}`);
  const resetEl = document.getElementById(`reset-antigravity-${quota.modelId}`);
  const countdownEl = document.getElementById(`countdown-antigravity-${quota.modelId}`);

  const displayPct = quota.cardPercent != null ? quota.cardPercent : (quota.usagePercent || 0);
  const usagePct = displayPct.toFixed(1);
  const status = quota.status || 'healthy';

  if (progressEl) {
    progressEl.style.width = `${usagePct}%`;
    progressEl.setAttribute('data-status', status);
    const bar = progressEl.parentElement;
    if (bar) bar.setAttribute('aria-valuenow', Math.round(displayPct));
  }
  if (percentEl) {
    const oldVal = prev ? prev.percent : 0;
    if (Math.abs(oldVal - displayPct) > 0.2) {
      animateValue(percentEl, oldVal, displayPct, 400, v => `${v.toFixed(1)}%`);
    } else {
      percentEl.textContent = `${usagePct}%`;
    }
  }
  if (fractionEl) {
    // remainingPercent stays as-is - separate computation, not the display toggle
    const remainingPct = (quota.remainingPercent || 0).toFixed(1);
    fractionEl.textContent = quota.cardPercent != null
      ? (quota.cardLabel || 'Usage')
      : `${remainingPct}% remaining`;
  }
  if (statusEl) {
    const config = statusConfig[status] || statusConfig.healthy;
    statusEl.setAttribute('data-status', status);
    renderStatus(statusEl, config.icon, config.label);
  }
  if (resetEl) setResetTimeElement(resetEl, quota.resetTime);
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

// Antigravity quota detail modal
export function openAntigravityModal(groupKey, providerOverride) {
  const provider = providerOverride === 'gemini' ? 'gemini' : 'antigravity';
  const key = `${provider}-${groupKey}`;
  const data = State.currentQuotas[key];
  if (!data) return;

  const modal = document.getElementById('detail-modal');
  const titleEl = document.getElementById('modal-title');
  const bodyEl = document.getElementById('modal-body');
  if (!modal || !bodyEl) return;

  const displayName = data.displayName || data.label || groupKey;
  titleEl.textContent = displayName;

  const usagePct = (data.percent || 0).toFixed(1);
  const remainingPct = (data.remainingPercent || 0).toFixed(1);

  renderMarkup(bodyEl, `
    <div class="modal-stats-grid">
      <div class="modal-stat">
        <span class="modal-stat-label">Usage</span>
        <span class="modal-stat-value">${usagePct}%</span>
      </div>
      <div class="modal-stat">
        <span class="modal-stat-label">Remaining</span>
        <span class="modal-stat-value">${remainingPct}%</span>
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

  if (provider === 'gemini') {
    loadGeminiModalChart(groupKey);
  } else {
    loadAntigravityModalChart(groupKey);
  }
  loadAntigravityModalCycles(groupKey, provider);
}

async function loadAntigravityModalChart(groupKey) {
  const range = State.currentRange || '6h';
  try {
    const res = await authFetch(`${API_BASE}/api/history?range=${range}&provider=antigravity`);
    if (!res.ok) return;
    const data = await res.json();

    const ctx = document.getElementById('modal-chart')?.getContext('2d');
    if (!ctx || !data.datasets) return;

    // Filter to the selected logical quota group dataset
    const modelDataset = data.datasets.find(ds => ds.modelId === groupKey);
    if (!modelDataset) return;

    const labels = data.labels || [];
    const rawData = (modelDataset.data || []).map((y, i) => ({ x: new Date(labels[i]), y }));
    renderPercentModalChart(ctx, modelDataset.label || groupKey, rawData, range);
  } catch (err) { reportDashboardError('loadAntigravityModalChart', err); }
}

// Gemini history is an array of {capturedAt, <familyId>: usagePercent}.
async function loadGeminiModalChart(familyId) {
  const range = State.currentRange || '6h';
  try {
    const res = await authFetch(`${API_BASE}/api/history?range=${range}&provider=gemini`);
    if (!res.ok) return;
    const rows = await res.json();
    const ctx = document.getElementById('modal-chart')?.getContext('2d');
    if (!ctx || !Array.isArray(rows)) return;
    const rawData = rows
      .filter(row => typeof row[familyId] === 'number')
      .map(row => ({ x: new Date(row.capturedAt), y: row[familyId] }));
    if (rawData.length === 0) return;
    renderPercentModalChart(ctx, geminiDisplayNames[familyId] || familyId, rawData, range);
  } catch (err) { reportDashboardError('loadGeminiModalChart', err); }
}

async function loadAntigravityModalCycles(groupKey, provider = 'antigravity') {
  try {
    const res = await authFetch(`${API_BASE}/api/cycle-overview?groupBy=${encodeURIComponent(groupKey)}&provider=${provider}`);
    if (!res.ok) return;
    const data = await res.json();
    const tbody = document.getElementById('modal-cycles-tbody');
    if (!tbody || !data.cycles) return;

    if (data.cycles.length === 0) {
      renderMarkup(tbody, '<tr><td colspan="4" class="empty-state">No cycles recorded yet</td></tr>');
      return;
    }

    renderMarkup(tbody, data.cycles.slice(0, 5).map((cycle, i) => {
      const start = cycle.cycleStart ? new Date(cycle.cycleStart) : null;
      const end = cycle.cycleEnd ? new Date(cycle.cycleEnd) : null;
      const durationMins = start
        ? Math.max(0, Math.round(((end || new Date()) - start) / 60000))
        : 0;
      const primary = (cycle.crossQuotas || []).find(cq => cq.name === groupKey);
      const peak = primary ? primary.percent : 0;
      return `<tr>
        <td>#${data.cycles.length - i}</td>
        <td>${escapeHTML(formatDurationMins(durationMins))}</td>
        <td>${formatNumber(peak)}%</td>
        <td>${formatNumber(cycle.totalDelta || 0)}%</td>
      </tr>`;
    }).join(''));
  } catch (err) { reportDashboardError('loadAntigravityModalCycles', err); }
}
