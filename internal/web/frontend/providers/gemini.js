import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { formatDuration } from '../format.js';
import { openAntigravityModal } from './antigravity.js';
import { geminiDisplayNames, statusConfig } from '../quotas/labels.js';
import { State } from '../state.js';
import { formatResetTime, setResetTimeElement } from '../time/format.js';
import { animateValue } from '../ui/counters.js';

// ── Gemini Quota Cards ──

export function renderGeminiQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;

  if (!quotas || quotas.length === 0) {
    renderMarkup(container, '<p class="empty-state">No Gemini quota data available.</p>');
    return;
  }

  renderMarkup(container, quotas.map((q, i) => {
    const displayName = escapeHTML(q.displayName || geminiDisplayNames[q.modelId] || q.modelId);
    const membersText = escapeHTML(q.members && q.members.length > 0 ? q.members.join(', ') : '');
    const displayPct = q.cardPercent != null ? q.cardPercent : (q.usagePercent || 0);
    const usagePct = displayPct.toFixed(1);
    const cardLabel = escapeHTML(q.cardLabel || 'Usage');
    const status = q.status || 'healthy';
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const countdownId = `countdown-gemini-${escapeHTML(q.modelId)}`;
    const progressId = `progress-gemini-${escapeHTML(q.modelId)}`;
    const percentId = `percent-gemini-${escapeHTML(q.modelId)}`;
    const fractionId = `fraction-gemini-${escapeHTML(q.modelId)}`;
    const statusId = `status-gemini-${escapeHTML(q.modelId)}`;
    const resetId = `reset-gemini-${escapeHTML(q.modelId)}`;

    // remainingPercent is a separate computation - leave as-is
    const remainingPct = (q.remainingPercent || (q.remainingFraction != null ? q.remainingFraction * 100 : 0)).toFixed(1);
    const fractionText = q.cardPercent != null ? cardLabel : `${remainingPct}% remaining`;

    return `<article class="quota-card gemini-card" data-quota="${escapeHTML(q.modelId)}" data-provider="gemini" role="button" tabindex="0" aria-label="View ${displayName} details" style="animation-delay: ${i * 60}ms">
      <header class="card-header">
        <h2 class="quota-title">
          <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
          ${displayName}
          ${q.isExhausted ? '<span class="exhausted-badge">Exhausted</span>' : ''}
        </h2>
        <span class="countdown" id="${countdownId}">${q.timeUntilResetSeconds > 0 ? escapeHTML(formatDuration(q.timeUntilResetSeconds)) : '--:--'}</span>
      </header>
      ${membersText ? `<div class="family-members" style="font-size:0.75rem;opacity:0.7;margin:-4px 0 4px 0;padding:0 16px">${membersText}</div>` : ''}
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
      openGeminiModal(card.dataset.quota);
    };
    card.addEventListener('click', handler);
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handler(); }
    });
  });
}

export function updateGeminiCard(q) {
  const key = `gemini-${q.modelId}`;
  const prev = State.currentQuotas[key];
  State.currentQuotas[key] = {
    percent: q.usagePercent || 0,
    remainingFraction: q.remainingFraction,
    remainingPercent: q.remainingPercent,
    isExhausted: q.isExhausted,
    status: q.status || 'healthy',
    resetTime: q.resetTime,
    timeUntilReset: q.timeUntilReset,
    timeUntilResetSeconds: q.timeUntilResetSeconds || 0,
    modelId: q.modelId,
    label: q.label,
    displayName: q.displayName
  };

  const progressEl = document.getElementById(`progress-gemini-${q.modelId}`);
  const percentEl = document.getElementById(`percent-gemini-${q.modelId}`);
  const fractionEl = document.getElementById(`fraction-gemini-${q.modelId}`);
  const statusEl = document.getElementById(`status-gemini-${q.modelId}`);
  const resetEl = document.getElementById(`reset-gemini-${q.modelId}`);
  const countdownEl = document.getElementById(`countdown-gemini-${q.modelId}`);

  const displayPct = q.cardPercent != null ? q.cardPercent : (q.usagePercent || 0);
  const usagePct = displayPct.toFixed(1);
  const status = q.status || 'healthy';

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
    // remainingPercent is a separate computation - leave as-is
    const remainingPct = (q.remainingPercent || (q.remainingFraction != null ? q.remainingFraction * 100 : 0)).toFixed(1);
    fractionEl.textContent = q.cardPercent != null
      ? (q.cardLabel || 'Usage')
      : `${remainingPct}% remaining`;
  }
  if (statusEl) {
    const config = statusConfig[status] || statusConfig.healthy;
    statusEl.setAttribute('data-status', status);
    renderStatus(statusEl, config.icon, config.label);
  }
  if (resetEl) setResetTimeElement(resetEl, q.resetTime);
  if (countdownEl) {
    if (q.timeUntilResetSeconds > 0) {
      countdownEl.textContent = formatDuration(q.timeUntilResetSeconds);
      countdownEl.classList.toggle('imminent', q.timeUntilResetSeconds < 1800);
      countdownEl.style.display = '';
    } else {
      countdownEl.style.display = 'none';
    }
  }
}

function openGeminiModal(modelId) {
  openAntigravityModal(modelId, 'gemini');
}
