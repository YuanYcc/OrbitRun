import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { formatDuration, formatNumber } from '../format.js';
import { minimaxDisplayNames, statusConfig } from '../quotas/labels.js';
import { State } from '../state.js';
import { formatResetTime, setResetTimeElement } from '../time/format.js';

function minimaxCardKey(name) {
  return String(name || '').replace(/[^a-zA-Z0-9_-]/g, '-');
}

export function minimaxSharedSubtitle(sharedModels) {
  if (!Array.isArray(sharedModels) || sharedModels.length === 0) return '';
  const labels = sharedModels
    .map(name => String(name || '').replace(/^MiniMax-/, ''))
    .filter(Boolean);
  return labels.length > 0 ? `Shared: ${labels.join(', ')}` : '';
}

export function renderMiniMaxQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;

  renderMarkup(container, quotas.map((q, i) => {
    const cardKey = minimaxCardKey(q.name);
    const displayName = q.displayName || minimaxDisplayNames[q.name] || q.name;
    const subtitle = minimaxSharedSubtitle(q.sharedModels);
    const displayPct = q.cardPercent != null ? q.cardPercent : (q.usagePercent || 0);
    const usagePct = displayPct.toFixed(1);
    const cardLabel = escapeHTML(q.cardLabel || 'Usage');
    const status = q.status || 'healthy';
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const countdownId = `countdown-minimax-${cardKey}`;
    const progressId = `progress-minimax-${cardKey}`;
    const percentId = `percent-minimax-${cardKey}`;
    const fractionId = `fraction-minimax-${cardKey}`;
    const statusId = `status-minimax-${cardKey}`;
    const resetId = `reset-minimax-${cardKey}`;
    const subtitleId = `subtitle-minimax-${cardKey}`;

    const isWeekly = q.isWeekly || false;
    const weeklyBadge = isWeekly ? ' <span class="weekly-badge">Weekly</span>' : '';

    return `<article class="quota-card minimax-card${isWeekly ? ' minimax-weekly' : ''}" data-quota="${escapeHTML(q.name)}" data-provider="minimax" style="animation-delay: ${i * 60}ms">
      <header class="card-header">
        <div class="quota-title-block">
          <h2 class="quota-title">
            <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 2L2 7l10 5 10-5-10-5zM2 17l10 5 10-5M2 12l10 5 10-5"/></svg>
            ${escapeHTML(displayName)}${weeklyBadge}
          </h2>
          <div class="quota-subtitle" id="${subtitleId}"${subtitle ? '' : ' hidden'}>${escapeHTML(subtitle)}</div>
        </div>
        <span class="countdown" id="${countdownId}">${q.timeUntilResetSeconds > 0 ? escapeHTML(formatDuration(q.timeUntilResetSeconds)) : '--:--'}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="${percentId}">${usagePct}%</span>
        <span class="usage-fraction" id="${fractionId}">${formatNumber(q.used || 0)} / ${formatNumber(q.total || 0)}</span>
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
        <span class="reset-time" id="${resetId}"${q.resetAt ? ` data-reset-at="${escapeHTML(q.resetAt)}"` : ''}>${q.resetAt ? escapeHTML(formatResetTime(q.resetAt)) : ''}</span>
      </footer>
    </article>`;
  }).join(''));
}

export function updateMiniMaxCard(quota) {
  const cardKey = minimaxCardKey(quota.name);
  const key = `minimax-${quota.name}`;
  State.currentQuotas[key] = {
    percent: quota.usagePercent || 0,
    usage: quota.used || 0,
    limit: quota.total || 0,
    status: quota.status || 'healthy',
    renewsAt: quota.resetAt,
    timeUntilResetSeconds: quota.timeUntilResetSeconds || 0,
    name: quota.name,
    displayName: quota.displayName,
    sharedModels: quota.sharedModels || []
  };

  const displayPct = quota.cardPercent != null ? quota.cardPercent : (quota.usagePercent || 0);
  const usagePct = displayPct.toFixed(1);
  const status = quota.status || 'healthy';
  const progressEl = document.getElementById(`progress-minimax-${cardKey}`);
  const percentEl = document.getElementById(`percent-minimax-${cardKey}`);
  const fractionEl = document.getElementById(`fraction-minimax-${cardKey}`);
  const statusEl = document.getElementById(`status-minimax-${cardKey}`);
  const resetEl = document.getElementById(`reset-minimax-${cardKey}`);
  const countdownEl = document.getElementById(`countdown-minimax-${cardKey}`);
  const subtitleEl = document.getElementById(`subtitle-minimax-${cardKey}`);
  const subtitle = minimaxSharedSubtitle(quota.sharedModels);

  if (progressEl) {
    progressEl.style.width = `${usagePct}%`;
    progressEl.setAttribute('data-status', status);
    const bar = progressEl.parentElement;
    if (bar) bar.setAttribute('aria-valuenow', Math.round(displayPct));
  }
  if (percentEl) percentEl.textContent = `${usagePct}%`;
  if (fractionEl) fractionEl.textContent = `${formatNumber(quota.used || 0)} / ${formatNumber(quota.total || 0)}`;
  if (statusEl) {
    const config = statusConfig[status] || statusConfig.healthy;
    statusEl.setAttribute('data-status', status);
    renderStatus(statusEl, config.icon, config.label);
  }
  if (resetEl) setResetTimeElement(resetEl, quota.resetAt);
  if (subtitleEl) {
    subtitleEl.textContent = subtitle;
    subtitleEl.hidden = !subtitle;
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
