import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { formatDuration } from '../format.js';
import { commandCodeDisplayNames } from '../quotas/command-code.js';
import { statusConfig } from '../quotas/labels.js';
import { getQuotaStatus } from '../quotas/status.js';
import { State } from '../state.js';
import { formatResetTime } from '../time/format.js';
import { peakChipHTML } from '../ui/peak.js';

// commandCodePercent resolves the figure the card shows, honouring the
// Remaining display mode that buildCommandCodeCurrent emits.
function commandCodePercent(quota) {
  return quota.cardPercent != null ? quota.cardPercent : (quota.utilization || 0);
}

// commandCodeCardLabel formats the fraction line. The two rate-limit windows
// are denominated in credits with two decimals (1.51 / 14.00), matching the
// reference provider; the monthly card is a dollar balance.
function commandCodeCardLabel(quota) {
  if (quota.cardLabel) return quota.cardLabel;
  const name = quota.name || 'monthly';
  const used = quota.used || 0;
  const limit = quota.limit || 0;
  if (name === 'monthly') {
    if (quota.limitUnknown || limit <= 0) {
      return commandCodeUsd(quota.remaining != null ? quota.remaining : used) + ' remaining';
    }
    return commandCodeUsd(used) + ' / ' + commandCodeUsd(limit);
  }
  const credits = (v) => (Number(v) || 0).toFixed(2);
  if (limit <= 0) {
    return credits(used) + ' credits';
  }
  return credits(used) + ' / ' + credits(limit) + ' cr';
}

function commandCodeUsd(value) {
  const v = Number(value) || 0;
  if (v > 0 && v < 0.01) return '$' + v.toFixed(3);
  return '$' + v.toFixed(2);
}

// commandCodeEffectiveQuotas resolves what gets rendered, including the
// placeholder shown before the first successful poll. The match check below
// must compare against this same list, or the placeholder counts as a mismatch
// and the grid is torn down and rebuilt on every poll.
function commandCodeEffectiveQuotas(quotas) {
  return (quotas && quotas.length) ? quotas : [{ name: 'five_hour', utilization: 0, status: 'healthy' }];
}

export function renderCommandCodeQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;
  container.textContent = '';
  const list = commandCodeEffectiveQuotas(quotas);
  list.forEach((q, idx) => {
    const pct = commandCodePercent(q);
    const pctStr = pct.toFixed(1);
    const status = q.status || getQuotaStatus(q.utilization || 0);
    const name = (q.name || 'five_hour');
    const label = escapeHTML(q.displayName || commandCodeDisplayNames[name] || name);
    const resetsAt = q.resets_at || q.resetsAt || '';
    const cdSecs = resetsAt ? Math.max(0, Math.floor((new Date(resetsAt).getTime() - Date.now()) / 1000)) : 0;
    const cdText = cdSecs > 0 ? formatDuration(cdSecs) : '--:--';
    if (resetsAt) State.currentQuotas['commandcode-' + name] = { timeUntilResetSeconds: cdSecs };
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const card = document.createElement('article');
    card.className = 'quota-card commandcode-card';
    card.dataset.quota = name;
    card.dataset.provider = 'commandcode';
    card.style.animationDelay = (idx * 60) + 'ms';
    renderMarkup(card, `
      <header class="card-header">
        <div class="quota-title-block">
          <h2 class="quota-title">
            <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>
            ${label}
          </h2>
          ${idx === 0 ? peakChipHTML('commandcode') : ''}
        </div>
        <span class="countdown" id="countdown-commandcode-${escapeHTML(name)}"${resetsAt ? ` data-reset-at="${escapeHTML(resetsAt)}"` : ' style="display:none"'}>${escapeHTML(cdText)}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="percent-commandcode-${escapeHTML(name)}">${pctStr}%</span>
        <span class="usage-fraction" id="fraction-commandcode-${escapeHTML(name)}">${escapeHTML(commandCodeCardLabel(q))}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(pct)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="progress-commandcode-${escapeHTML(name)}" style="width:${pctStr}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      <footer class="card-footer">
        <span class="status-badge" id="status-commandcode-${escapeHTML(name)}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="reset-commandcode-${escapeHTML(name)}"${resetsAt ? ` data-reset-at="${escapeHTML(resetsAt)}"` : ''}>${resetsAt ? escapeHTML(formatResetTime(resetsAt)) : ''}</span>
      </footer>
    `);
    container.appendChild(card);
  });
}

export function commandCodeQuotaSetsMatch(container, quotas) {
  if (!container) return false;
  const expected = commandCodeEffectiveQuotas(quotas);
  const renderedCards = Array.from(container.querySelectorAll('.commandcode-card[data-quota]'));
  if (renderedCards.length !== expected.length) return false;
  const rendered = new Set(renderedCards.map(c => c.dataset.quota));
  return expected.every(q => rendered.has(q.name));
}

export function updateCommandCodeCard(quota) {
  const name = quota.name || 'five_hour';
  const pct = commandCodePercent(quota);
  const pctStr = pct.toFixed(1);
  const status = quota.status || getQuotaStatus(quota.utilization || 0);
  const progressEl = document.getElementById(`progress-commandcode-${name}`);
  const percentEl = document.getElementById(`percent-commandcode-${name}`);
  const fractionEl = document.getElementById(`fraction-commandcode-${name}`);
  const statusEl = document.getElementById(`status-commandcode-${name}`);
  const resetEl = document.getElementById(`reset-commandcode-${name}`);
  const countdownEl = document.getElementById(`countdown-commandcode-${name}`);
  if (percentEl) percentEl.textContent = pctStr + '%';
  if (fractionEl) fractionEl.textContent = commandCodeCardLabel(quota);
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
    State.currentQuotas['commandcode-' + name] = { timeUntilResetSeconds: secs };
    countdownEl.dataset.resetAt = resetsAt;
    countdownEl.style.display = '';
    countdownEl.textContent = secs > 0 ? formatDuration(secs) : '--:--';
  }
}
