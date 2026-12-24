import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { formatDuration } from '../format.js';
import { statusConfig } from '../quotas/labels.js';
import { museDisplayNames } from '../quotas/muse.js';
import { getQuotaStatus } from '../quotas/status.js';
import { State } from '../state.js';
import { formatResetTime } from '../time/format.js';

// musePercent resolves the figure the card shows, honouring the Remaining
// display mode that buildMuseCurrent already emits via applyDisplayModeToResponse.
function musePercent(quota) {
  return quota.cardPercent != null ? quota.cardPercent : (quota.utilization || 0);
}

// museCardLabel formats the fraction line for the active display mode.
function museCardLabel(quota) {
  if (quota.cardLabel) return quota.cardLabel;
  const used = quota.used != null ? quota.used : (quota.utilization || 0);
  return used.toFixed(1) + '% used';
}

// museEffectiveQuotas resolves what actually gets rendered, including the
// placeholder shown before the first successful poll. The match check below
// must compare against this same list, or the placeholder counts as a
// mismatch and the grid is torn down and rebuilt on every poll.
function museEffectiveQuotas(quotas) {
  return (quotas && quotas.length) ? quotas : [{ name: 'window_5h', utilization: 0, status: 'healthy' }];
}

export function renderMuseQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;
  container.textContent = '';
  const list = museEffectiveQuotas(quotas);
  list.forEach((q, idx) => {
    const pct = musePercent(q);
    const pctStr = pct.toFixed(1);
    const status = q.status || getQuotaStatus(q.utilization || 0);
    const name = (q.name || 'window_5h');
    const label = escapeHTML(q.displayName || museDisplayNames[name] || name);
    const resetsAt = q.resets_at || q.resetsAt || '';
    const cdSecs = resetsAt ? Math.max(0, Math.floor((new Date(resetsAt).getTime() - Date.now()) / 1000)) : 0;
    const cdText = cdSecs > 0 ? formatDuration(cdSecs) : '--:--';
    if (resetsAt) State.currentQuotas['muse-' + name] = { timeUntilResetSeconds: cdSecs };
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const card = document.createElement('article');
    card.className = 'quota-card muse-card';
    card.dataset.quota = name;
    card.dataset.provider = 'muse';
    card.style.animationDelay = (idx * 60) + 'ms';
    renderMarkup(card, `
      <header class="card-header">
        <div class="quota-title-block">
          <h2 class="quota-title">
            <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18.6 6.6c-2 0-3.6 1-4.9 2.6L12 11.4l-1.7-2.2C9 7.6 7.4 6.6 5.4 6.6c-2.5 0-4.4 2-4.4 4.7 0 2.9 2.1 5.1 4.7 5.1 2 0 3.6-1 4.9-2.6l1.4-1.8 1.4 1.8c1.3 1.6 2.9 2.6 4.9 2.6 2.6 0 4.7-2.2 4.7-5.1 0-2.7-1.9-4.7-4.4-4.7z"/></svg>
            ${label}
          </h2>
        </div>
        <span class="countdown" id="countdown-muse-${escapeHTML(name)}"${resetsAt ? ` data-reset-at="${escapeHTML(resetsAt)}"` : ' style="display:none"'}>${escapeHTML(cdText)}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="percent-muse-${escapeHTML(name)}">${pctStr}%</span>
        <span class="usage-fraction" id="fraction-muse-${escapeHTML(name)}">${escapeHTML(museCardLabel(q))}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(pct)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="progress-muse-${escapeHTML(name)}" style="width:${pctStr}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      <footer class="card-footer">
        <span class="status-badge" id="status-muse-${escapeHTML(name)}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="reset-muse-${escapeHTML(name)}"${resetsAt ? ` data-reset-at="${escapeHTML(resetsAt)}"` : ''}>${resetsAt ? escapeHTML(formatResetTime(resetsAt)) : ''}</span>
      </footer>
    `);
    container.appendChild(card);
  });
}

export function museQuotaSetsMatch(container, quotas) {
  if (!container) return false;
  const expected = museEffectiveQuotas(quotas);
  const renderedCards = Array.from(container.querySelectorAll('.muse-card[data-quota]'));
  if (renderedCards.length !== expected.length) return false;
  const rendered = new Set(renderedCards.map(c => c.dataset.quota));
  return expected.every(q => rendered.has(q.name));
}

export function updateMuseCard(quota) {
  const name = quota.name || 'window_5h';
  const pct = musePercent(quota);
  const pctStr = pct.toFixed(1);
  const status = quota.status || getQuotaStatus(quota.utilization || 0);
  const progressEl = document.getElementById(`progress-muse-${name}`);
  const percentEl = document.getElementById(`percent-muse-${name}`);
  const fractionEl = document.getElementById(`fraction-muse-${name}`);
  const statusEl = document.getElementById(`status-muse-${name}`);
  const resetEl = document.getElementById(`reset-muse-${name}`);
  const countdownEl = document.getElementById(`countdown-muse-${name}`);
  if (percentEl) percentEl.textContent = pctStr + '%';
  if (fractionEl) fractionEl.textContent = museCardLabel(quota);
  if (progressEl) {
    progressEl.style.width = pctStr + '%';
    progressEl.dataset.status = status;
    const bar = progressEl.parentElement;
    if (bar) bar.setAttribute('aria-valuenow', Math.round(pct));
  }
  const resetsAt = quota.resets_at || quota.resetsAt || '';
  if (resetEl) {
    resetEl.textContent = resetsAt ? formatResetTime(resetsAt) : '';
    if (resetsAt) resetEl.dataset.resetAt = resetsAt;
  }
  if (statusEl) {
    const cfg = statusConfig[status] || statusConfig.healthy;
    statusEl.dataset.status = status;
    renderStatus(statusEl, cfg.icon, cfg.label, true);
  }
  if (countdownEl && resetsAt) {
    const secs = Math.max(0, Math.floor((new Date(resetsAt).getTime() - Date.now()) / 1000));
    State.currentQuotas['muse-' + name] = { timeUntilResetSeconds: secs };
    countdownEl.dataset.resetAt = resetsAt;
    countdownEl.style.display = '';
    countdownEl.textContent = secs > 0 ? formatDuration(secs) : '--:--';
  }
}
