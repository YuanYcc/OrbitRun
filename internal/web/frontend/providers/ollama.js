import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { formatDuration } from '../format.js';
import { quotaWord, statusConfig } from '../quotas/labels.js';
import { ollamaDisplayNames } from '../quotas/ollama.js';
import { State } from '../state.js';
import { formatResetTime } from '../time/format.js';
import { animateValue } from '../ui/counters.js';

export const ollamaUnknownStatus = { label: 'Unknown', icon: 'M12 8h.01M12 12v4' };

// Keep small included-usage amounts visible below one cent.
function ollamaFormatUsd(value) {
  const v = Number(value) || 0;
  if (v > 0 && v < 0.01) return '$' + v.toFixed(3);
  return '$' + v.toFixed(2);
}

function ollamaLimitUnknown(quota) {
  return quota.format !== 'percent' && (quota.limitUnknown === true || (quota.limitUnknown == null && !quota.limit));
}

export function ollamaUtilizationUnknown(quota) {
  return quota.utilizationUnknown === true || ollamaLimitUnknown(quota);
}

export function ollamaCardLabel(quota) {
  if (quota.format === 'percent') return quota.cardLabel || 'Utilization';
  const used = quota.used || 0;
  if (ollamaLimitUnknown(quota)) {
    return ollamaFormatUsd(used) + ' used';
  }
  return ollamaFormatUsd(used) + ' / ' + ollamaFormatUsd(quota.limit);
}

export function renderOllamaQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;

  if (!Array.isArray(quotas) || quotas.length === 0) {
    renderMarkup(container, '<p class="empty-state">No Ollama data available</p>');
    return;
  }

  renderMarkup(container, quotas.map((q, i) => {
    const icon = '<circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>';
    const displayName = escapeHTML(quotaWord(q.displayName || ollamaDisplayNames[q.name] || q.name));
    const utilizationUnknown = ollamaUtilizationUnknown(q);
    const displayPct = utilizationUnknown ? 0 : (q.cardPercent != null ? q.cardPercent : (q.utilization || 0));
    const usagePct = displayPct.toFixed(1);
    const status = utilizationUnknown ? 'unknown' : (q.status || 'healthy');
    const statusCfg = utilizationUnknown ? ollamaUnknownStatus : (statusConfig[status] || statusConfig.healthy);
    const percentText = utilizationUnknown ? '--' : `${usagePct}%`;
    const progressId = `progress-ollama-${escapeHTML(q.name)}`;
    const percentId = `percent-ollama-${escapeHTML(q.name)}`;
    const fractionId = `fraction-ollama-${escapeHTML(q.name)}`;
    const statusId = `status-ollama-${escapeHTML(q.name)}`;
    const resetId = `reset-ollama-${escapeHTML(q.name)}`;
    const countdownId = `countdown-ollama-${escapeHTML(q.name)}`;

    const cardLabel = ollamaCardLabel(q);

    return `<article class="quota-card ollama-card" data-quota="${escapeHTML(q.name)}" data-provider="ollama" role="button" tabindex="0" aria-label="View ${displayName} details" style="animation-delay: ${i * 60}ms">
      <header class="card-header">
        <h2 class="quota-title">
          <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
          ${displayName}
        </h2>
        <span class="countdown" id="${countdownId}">${q.timeUntilResetSeconds > 0 ? escapeHTML(formatDuration(q.timeUntilResetSeconds)) : '--:--'}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="${percentId}">${percentText}</span>
        <span class="usage-fraction" id="${fractionId}">${escapeHTML(cardLabel)}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar"${utilizationUnknown ? '' : ` aria-valuenow="${Math.round(displayPct)}"`} aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="${progressId}" style="width: ${usagePct}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      <footer class="card-footer">
        <span class="status-badge" id="${statusId}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="${resetId}"${q.resetsAt ? ` data-reset-at="${escapeHTML(q.resetsAt)}"` : ''}>${q.resetsAt ? escapeHTML(formatResetTime(q.resetsAt)) : ''}</span>
      </footer>
    </article>`;
  }).join(''));
}

export function ollamaQuotaSetsMatch(container, quotas) {
  if (!container || !Array.isArray(quotas)) return false;

  const renderedCards = Array.from(container.querySelectorAll('.ollama-card[data-quota]'));
  const hasRenderedState = renderedCards.length > 0 || container.querySelector('.empty-state') !== null;
  if (!hasRenderedState) return false;

  const renderedNames = new Set(renderedCards.map(card => card.dataset.quota));
  const incomingNames = new Set(quotas.map(quota => quota && quota.name).filter(Boolean));
  if (renderedCards.length !== incomingNames.size || renderedNames.size !== incomingNames.size) return false;

  return Array.from(incomingNames).every(name => renderedNames.has(name));
}

export function updateOllamaCard(quota) {
  const key = `ollama-${quota.name}`;
  const prev = State.currentQuotas[key];
  const utilizationUnknown = ollamaUtilizationUnknown(quota);
  const displayPct = utilizationUnknown ? 0 : (quota.cardPercent != null ? quota.cardPercent : (quota.utilization || 0));
  State.currentQuotas[key] = {
    percent: utilizationUnknown ? 0 : (quota.utilization || 0),
    displayPercent: displayPct,
    used: quota.used || 0,
    limit: quota.limit || 0,
    status: utilizationUnknown ? 'unknown' : (quota.status || 'healthy'),
    renewsAt: quota.resetsAt,
    timeUntilResetSeconds: quota.timeUntilResetSeconds || 0,
    name: quota.name,
    displayName: quota.displayName
  };

  const usagePct = displayPct.toFixed(1);
  const status = utilizationUnknown ? 'unknown' : (quota.status || 'healthy');

  const progressEl = document.getElementById(`progress-ollama-${quota.name}`);
  const percentEl = document.getElementById(`percent-ollama-${quota.name}`);
  const fractionEl = document.getElementById(`fraction-ollama-${quota.name}`);
  const statusEl = document.getElementById(`status-ollama-${quota.name}`);
  const resetEl = document.getElementById(`reset-ollama-${quota.name}`);
  const countdownEl = document.getElementById(`countdown-ollama-${quota.name}`);

  if (progressEl) {
    progressEl.style.width = `${usagePct}%`;
    progressEl.setAttribute('data-status', status);
    const bar = progressEl.parentElement;
    if (bar) {
      if (utilizationUnknown) bar.removeAttribute('aria-valuenow');
      else bar.setAttribute('aria-valuenow', Math.round(displayPct));
    }
  }
  if (percentEl) {
    if (utilizationUnknown) {
      percentEl.textContent = '--';
    } else {
      const oldVal = prev ? (prev.displayPercent ?? prev.percent) : 0;
      if (Math.abs(oldVal - displayPct) > 0.2) {
        animateValue(percentEl, oldVal, displayPct, 400, v => `${v.toFixed(1)}%`);
      } else {
        percentEl.textContent = `${usagePct}%`;
      }
    }
  }
  if (fractionEl) {
    fractionEl.textContent = ollamaCardLabel(quota);
  }
  if (statusEl) {
    const config = utilizationUnknown ? ollamaUnknownStatus : (statusConfig[status] || statusConfig.healthy);
    statusEl.setAttribute('data-status', status);
    renderStatus(statusEl, config.icon, config.label);
  }
  if (resetEl) {
    if (quota.resetsAt) {
      resetEl.setAttribute('data-reset-at', quota.resetsAt);
      resetEl.textContent = formatResetTime(quota.resetsAt);
    } else {
      resetEl.removeAttribute('data-reset-at');
      resetEl.textContent = '';
    }
  }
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

// renderOllamaModelBreakdown lists per-model request counts (and cost when > 0).
export function renderOllamaModelBreakdown(models, containerId, modelsRange) {
  const container = document.getElementById(containerId);
  if (!container) return;
  if (!Array.isArray(models) || models.length === 0) {
    container.textContent = '';
    return;
  }
  const sorted = models.slice().sort((a, b) => (b.requestCount || 0) - (a.requestCount || 0));
  const rows = sorted.map((m) => {
    const name = escapeHTML(m.name || 'Unknown');
    const reqs = (m.requestCount || 0).toLocaleString();
    const cost = (m.cost || 0) > 0 ? `<span class="ollama-model-cost">${ollamaFormatUsd(m.cost)}</span>` : '';
    return `<li class="ollama-model-row">
      <span class="ollama-model-name">${name}</span>
      <span class="ollama-model-reqs">${escapeHTML(reqs)} req</span>
      ${cost}
    </li>`;
  }).join('');
  const title = modelsRange === '7d' ? 'Model Usage - Last 7 Days' : 'Model Usage';
  renderMarkup(container, `<h3 class="ollama-model-title">${title}</h3><ul class="ollama-model-list">${rows}</ul>`);
}
