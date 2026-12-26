import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { statusConfig } from '../quotas/labels.js';
import { getQuotaStatus } from '../quotas/status.js';
import { State } from '../state.js';
import { animateValue } from '../ui/counters.js';

// OpenRouter quota card rendering
export function renderOpenRouterCard(credits, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;

  const usagePct = (credits.percent || 0).toFixed(1);
  const status = getQuotaStatus(credits.percent || 0);
  const statusCfg = statusConfig[status] || statusConfig.healthy;
  const hasLimit = credits.limit != null && credits.limit > 0;
  const usageStr = '$' + (credits.usage || 0).toFixed(4);
  const limitStr = hasLimit ? '$' + credits.limit.toFixed(4) : 'Unlimited';
  const remainStr = credits.remaining != null ? '$' + credits.remaining.toFixed(4) : '--';

  renderMarkup(container, `<article class="quota-card openrouter-card" data-quota="credits" data-provider="openrouter" style="animation-delay: 0ms">
    <header class="card-header">
      <div class="quota-title-block">
        <h2 class="quota-title">
          <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="12" y1="1" x2="12" y2="23"/><path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"/></svg>
          Credits
        </h2>
        ${credits.isFreeTier ? '<div class="quota-subtitle">Free Tier</div>' : ''}
      </div>
      <span class="countdown" id="countdown-openrouter-credits" style="display: none">--:--</span>
    </header>
    <div class="progress-stats">
      <span class="usage-percent" id="percent-openrouter-credits">${usagePct}%</span>
      <span class="usage-fraction" id="fraction-openrouter-credits">${usageStr} / ${limitStr}</span>
    </div>
    <div class="progress-wrapper">
      <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(credits.percent || 0)}" aria-valuemin="0" aria-valuemax="100">
        <div class="progress-fill" id="progress-openrouter-credits" style="width: ${usagePct}%" data-status="${escapeHTML(status)}"></div>
      </div>
    </div>
    <footer class="card-footer">
      <span class="status-badge" id="status-openrouter-credits" data-status="${escapeHTML(status)}">
        <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
        ${escapeHTML(statusCfg.label)}
      </span>
      <span class="reset-time" id="reset-openrouter-credits">${hasLimit ? 'Remaining: ' + remainStr : ''}</span>
    </footer>
  </article>`);
}

export function updateOpenRouterCard(credits) {
  const key = 'openrouter-credits';
  const prev = State.currentQuotas[key];
  State.currentQuotas[key] = {
    percent: credits.percent || 0,
    usage: credits.usage || 0,
    limit: credits.limit,
    remaining: credits.remaining,
    status: getQuotaStatus(credits.percent || 0),
    isFreeTier: credits.isFreeTier
  };

  const usagePct = (credits.percent || 0).toFixed(1);
  const status = getQuotaStatus(credits.percent || 0);
  const hasLimit = credits.limit != null && credits.limit > 0;
  const usageStr = '$' + (credits.usage || 0).toFixed(4);
  const limitStr = hasLimit ? '$' + credits.limit.toFixed(4) : 'Unlimited';
  const remainStr = credits.remaining != null ? '$' + credits.remaining.toFixed(4) : '--';

  const progressEl = document.getElementById('progress-openrouter-credits');
  const percentEl = document.getElementById('percent-openrouter-credits');
  const fractionEl = document.getElementById('fraction-openrouter-credits');
  const statusEl = document.getElementById('status-openrouter-credits');
  const resetEl = document.getElementById('reset-openrouter-credits');

  if (progressEl) {
    progressEl.style.width = `${usagePct}%`;
    progressEl.setAttribute('data-status', status);
  }
  if (percentEl) {
    const oldVal = prev ? prev.percent : 0;
    if (Math.abs(oldVal - (credits.percent || 0)) > 0.2) {
      animateValue(percentEl, oldVal, credits.percent || 0, 400, v => `${v.toFixed(1)}%`);
    } else {
      percentEl.textContent = `${usagePct}%`;
    }
  }
  if (fractionEl) fractionEl.textContent = `${usageStr} / ${limitStr}`;
  if (statusEl) {
    const config = statusConfig[status] || statusConfig.healthy;
    statusEl.setAttribute('data-status', status);
    renderStatus(statusEl, config.icon, config.label);
  }
  if (resetEl) resetEl.textContent = hasLimit ? 'Remaining: ' + remainStr : '';
}
