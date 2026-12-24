import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { formatDuration } from '../format.js';
import { alibabaDisplayNames } from '../quotas/alibaba.js';
import { statusConfig } from '../quotas/labels.js';
import { getQuotaStatus } from '../quotas/status.js';
import { State } from '../state.js';
import { formatResetTime } from '../time/format.js';

// alibabaPercent resolves the figure the card shows, honouring the Remaining
// display mode that buildAlibabaCurrent emits.
function alibabaPercent(quota) {
  return quota.cardPercent != null ? quota.cardPercent : (quota.utilization || 0);
}

function alibabaCardLabel(quota) {
  if (quota.cardLabel) return quota.cardLabel;
  const used = Number(quota.utilization) || 0;
  return used.toFixed(1) + '% of window used';
}

// alibabaEffectiveQuotas resolves what gets rendered. Before the first
// successful poll the payload has no quotas and nothing is rendered: a
// placeholder 0% would show a made-up "healthy" state. The match check below
// compares against this same list so cards are rebuilt exactly once.
export function alibabaEffectiveQuotas(quotas) {
  return Array.isArray(quotas) ? quotas : [];
}

// alibabaCanRenderPayload reports whether a /api/current payload should touch
// the grid. A failed storage read (readOK false) carries no rows and must leave
// the last-known cards in place; a successful read with no rows shows the empty
// state once.
export function alibabaCanRenderPayload(data) {
  return Boolean(data) && data.quotas != null && data.readOK !== false;
}

// alibabaGridHasContent reports whether the grid already shows anything (quota
// cards, account overview cards or an empty state). A failed read must never
// replace existing content, but on the very first load there is none.
function alibabaGridHasContent(container) {
  if (!container) return false;
  if (container.querySelector('.alibaba-card')
    || container.querySelector('.account-overview-card')
    || container.querySelector('.empty-state')) return true;
  if (container.children && container.children.length > 0) return true;
  return String(container.innerHTML || '').trim() !== '';
}

// alibabaShowReadError explains a blank Alibaba panel when the first load's
// storage read failed. It is skipped when cards are already rendered, so a
// refresh error keeps the last-known values. The data-read-error marker keeps
// the message distinct from the real empty state, so a later successful load
// redraws the grid instead of leaving "retrying" on screen.
export function alibabaShowReadError(containerId) {
  const container = document.getElementById(containerId);
  if (!container || alibabaGridHasContent(container)) return;
  renderMarkup(container, '<p class="empty-state" data-read-error="1">' + escapeHTML('Could not load Alibaba data - retrying') + '</p>');
}

export function renderAlibabaQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;
  container.textContent = '';
  const list = alibabaEffectiveQuotas(quotas);
  if (list.length === 0) {
    renderMarkup(container, '<p class="empty-state">No Alibaba data yet. Tracking begins after the first successful poll.</p>');
    return;
  }
  list.forEach((q, idx) => {
    const pct = alibabaPercent(q);
    const pctStr = pct.toFixed(1);
    const status = q.status || getQuotaStatus(q.utilization || 0);
    const name = (q.name || 'five_hour');
    const label = q.displayName || alibabaDisplayNames[name] || name;
    const resetsAt = q.resets_at || q.resetsAt || '';
    const cdSecs = resetsAt ? Math.max(0, Math.floor((new Date(resetsAt).getTime() - Date.now()) / 1000)) : 0;
    const cdText = cdSecs > 0 ? formatDuration(cdSecs) : '--:--';
    if (resetsAt) State.currentQuotas['alibaba-' + name] = { timeUntilResetSeconds: cdSecs };
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const card = document.createElement('article');
    card.className = 'quota-card alibaba-card';
    card.dataset.quota = name;
    card.dataset.provider = 'alibaba';
    card.style.animationDelay = (idx * 60) + 'ms';
    renderMarkup(card, `
      <header class="card-header">
        <div class="quota-title-block">
          <h2 class="quota-title">
            <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15 14"/></svg>
            ${escapeHTML(label)}
          </h2>
        </div>
        <span class="countdown" id="countdown-alibaba-${escapeHTML(name)}"${resetsAt ? ` data-reset-at="${escapeHTML(resetsAt)}"` : ' style="display:none"'}>${escapeHTML(cdText)}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="percent-alibaba-${escapeHTML(name)}">${pctStr}%</span>
        <span class="usage-fraction" id="fraction-alibaba-${escapeHTML(name)}">${escapeHTML(alibabaCardLabel(q))}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(pct)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="progress-alibaba-${escapeHTML(name)}" style="width:${pctStr}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      <footer class="card-footer">
        <span class="status-badge" id="status-alibaba-${escapeHTML(name)}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="reset-alibaba-${escapeHTML(name)}"${resetsAt ? ` data-reset-at="${escapeHTML(resetsAt)}"` : ''}>${resetsAt ? escapeHTML(formatResetTime(resetsAt)) : ''}</span>
      </footer>
    `);
    container.appendChild(card);
  });
}

export function alibabaQuotaSetsMatch(container, quotas) {
  if (!container) return false;
  // Overview cards (all-accounts mode) share the grid; never treat them as quota cards.
  if (container.querySelector('.account-overview-card')) return false;
  const expected = alibabaEffectiveQuotas(quotas);
  const renderedCards = Array.from(container.querySelectorAll('.alibaba-card[data-quota]'));
  // An empty payload needs the empty state rendered once; a bare grid does not
  // yet match it. The first-load read-error message is not the empty state, so
  // a later successful load replaces it.
  if (expected.length === 0) {
    return container.querySelector('.empty-state') !== null
      && container.querySelector('.empty-state[data-read-error]') === null;
  }
  if (renderedCards.length !== expected.length) return false;
  const rendered = new Set(renderedCards.map(c => c.dataset.quota));
  return expected.every(q => rendered.has(q.name));
}

export function updateAlibabaCard(quota) {
  const name = quota.name || 'five_hour';
  const pct = alibabaPercent(quota);
  const pctStr = pct.toFixed(1);
  const status = quota.status || getQuotaStatus(quota.utilization || 0);
  const progressEl = document.getElementById(`progress-alibaba-${name}`);
  const percentEl = document.getElementById(`percent-alibaba-${name}`);
  const fractionEl = document.getElementById(`fraction-alibaba-${name}`);
  const statusEl = document.getElementById(`status-alibaba-${name}`);
  const resetEl = document.getElementById(`reset-alibaba-${name}`);
  const countdownEl = document.getElementById(`countdown-alibaba-${name}`);
  if (percentEl) percentEl.textContent = pctStr + '%';
  if (fractionEl) fractionEl.textContent = alibabaCardLabel(quota);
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
    State.currentQuotas['alibaba-' + name] = { timeUntilResetSeconds: secs };
    countdownEl.dataset.resetAt = resetsAt;
    countdownEl.style.display = '';
    countdownEl.textContent = secs > 0 ? formatDuration(secs) : '--:--';
  }
}
