import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { formatDuration } from '../format.js';
import { quotaWord, statusConfig } from '../quotas/labels.js';
import { opencodeDisplayNames } from '../quotas/opencode.js';
import { State } from '../state.js';
import { formatResetTime } from '../time/format.js';
import { animateValue } from '../ui/counters.js';
import { peakChipHTML } from '../ui/peak.js';

// openCodeCardLabel renders the card's fraction line. Percent-only quotas
// (key mode: a bare percent, synthetic limit of 100) show the same static
// "Utilization" label as Codex and Anthropic instead of a fake "10 / 100".
// Cookie mode reports real dollar amounts and keeps its "$used / $limit".
function openCodeCardLabel(q) {
  if (q.format === 'currency') {
    return '$' + (q.used || 0).toFixed(2) + ' / $' + (q.limit || 0).toFixed(2);
  }
  if (q.percentOnly) return 'Utilization';
  return (q.used || 0) + ' / ' + (q.limit || 0);
}

// openCodeStatusNote is the raw upstream window status for a tooltip suffix.
// Empty for a healthy ("ok") or absent status; an unknown value is shown as-is.
function openCodeStatusNote(q) {
  const label = q.statusLabel;
  if (!label || String(label).toLowerCase() === 'ok') return '';
  return String(label);
}

export function renderOpenCodeQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;

  if (!Array.isArray(quotas) || quotas.length === 0) {
    renderMarkup(container, '<p class="empty-state">No OpenCode Go data available</p>');
    return;
  }

  renderMarkup(container, quotas.map((q, i) => {
    const icon = '<circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>';
    const displayName = escapeHTML(quotaWord(q.displayName || opencodeDisplayNames[q.name] || q.name));
    const safeName = escapeHTML(q.name);
    const displayPct = q.cardPercent != null ? q.cardPercent : (q.utilization || 0);
    const usagePct = displayPct.toFixed(1);
    const status = q.status || 'healthy';
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const progressId = `progress-opencode-${safeName}`;
    const percentId = `percent-opencode-${safeName}`;
    const fractionId = `fraction-opencode-${safeName}`;
    const statusId = `status-opencode-${safeName}`;
    const resetId = `reset-opencode-${safeName}`;
    const countdownId = `countdown-opencode-${safeName}`;

    const cardLabel = openCodeCardLabel(q);
    const statusNote = openCodeStatusNote(q);
    const statusTitle = statusNote ? ` title="${escapeHTML(statusNote)}"` : '';

    return `<article class="quota-card opencode-card" data-quota="${safeName}" data-provider="opencode" role="button" tabindex="0" aria-label="View ${displayName} details" style="animation-delay: ${i * 60}ms">
      <header class="card-header">
        <div class="quota-title-block">
          <h2 class="quota-title">
            <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
            ${displayName}
          </h2>
          ${i === 0 ? peakChipHTML('opencode') : ''}
        </div>
        <span class="countdown" id="${countdownId}">${q.timeUntilResetSeconds > 0 ? escapeHTML(formatDuration(q.timeUntilResetSeconds)) : '--:--'}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="${percentId}">${usagePct}%</span>
        <span class="usage-fraction" id="${fractionId}">${escapeHTML(cardLabel)}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(displayPct)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="${progressId}" style="width: ${usagePct}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      <footer class="card-footer">
        <span class="status-badge" id="${statusId}" data-status="${escapeHTML(status)}"${statusTitle}>
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusNote ? statusNote : statusCfg.label)}
        </span>
        <span class="reset-time" id="${resetId}"${q.resetsAt ? ` data-reset-at="${escapeHTML(q.resetsAt)}"` : ''}>${q.resetsAt ? escapeHTML(formatResetTime(q.resetsAt)) : ''}</span>
      </footer>
    </article>`;
  }).join(''));
}

export function openCodeQuotaSetsMatch(container, quotas) {
  if (!container || !Array.isArray(quotas)) return false;

  const renderedCards = Array.from(container.querySelectorAll('.opencode-card[data-quota]'));
  const hasRenderedState = renderedCards.length > 0 || container.querySelector('.empty-state') !== null;
  if (!hasRenderedState) return false;

  const renderedNames = new Set(renderedCards.map(card => card.dataset.quota));
  const incomingNames = new Set(quotas.map(quota => quota && quota.name).filter(Boolean));
  if (renderedCards.length !== incomingNames.size || renderedNames.size !== incomingNames.size) return false;

  return Array.from(incomingNames).every(name => renderedNames.has(name));
}

export function updateOpenCodeCard(quota) {
  const key = `opencode-${quota.name}`;
  const prev = State.currentQuotas[key];
  State.currentQuotas[key] = {
    percent: quota.utilization || 0,
    used: quota.used || 0,
    limit: quota.limit || 0,
    status: quota.status || 'healthy',
    renewsAt: quota.resetsAt,
    timeUntilResetSeconds: quota.timeUntilResetSeconds || 0,
    name: quota.name,
    displayName: quota.displayName
  };

  const displayPct = quota.cardPercent != null ? quota.cardPercent : (quota.utilization || 0);
  const usagePct = displayPct.toFixed(1);
  const status = quota.status || 'healthy';

  const progressEl = document.getElementById(`progress-opencode-${quota.name}`);
  const percentEl = document.getElementById(`percent-opencode-${quota.name}`);
  const fractionEl = document.getElementById(`fraction-opencode-${quota.name}`);
  const statusEl = document.getElementById(`status-opencode-${quota.name}`);
  const resetEl = document.getElementById(`reset-opencode-${quota.name}`);
  const countdownEl = document.getElementById(`countdown-opencode-${quota.name}`);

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
    fractionEl.textContent = openCodeCardLabel(quota);
  }
  if (statusEl) {
    const config = statusConfig[status] || statusConfig.healthy;
    const statusNote = openCodeStatusNote(quota);
    statusEl.setAttribute('data-status', status);
    if (statusNote) {
      statusEl.setAttribute('title', statusNote);
    } else {
      statusEl.removeAttribute('title');
    }
    renderStatus(statusEl, config.icon, statusNote ? statusNote : config.label);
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
