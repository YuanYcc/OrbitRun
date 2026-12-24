import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { formatDuration } from '../format.js';
import { quotaWord, statusConfig } from '../quotas/labels.js';
import { getQuotaStatus } from '../quotas/status.js';
import { State } from '../state.js';
import { formatResetTime } from '../time/format.js';

// ── Data Fetching ──

// Minimal Grok credits renderer (1 quota: "credits"). Supports dynamic label + standard card.
export function renderGrokQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;
  container.textContent = '';
  const list = (quotas && quotas.length) ? quotas : [{ name: 'credits', utilization: 0, status: 'healthy' }];
  list.forEach((q, idx) => {
    const pct = (q.utilization || 0);
    const pctStr = pct.toFixed(1);
    const status = q.status || getQuotaStatus(pct);
    const name = (q.name || 'credits');
    const label = escapeHTML((name === 'credits') ? 'Credits' : (window.GrokDisplayName ? window.GrokDisplayName(name) : name));
    const resetsAt = q.resets_at || q.resetsAt || '';
    const cdSecs = resetsAt ? Math.max(0, Math.floor((new Date(resetsAt).getTime() - Date.now()) / 1000)) : 0;
    const cdText = cdSecs > 0 ? formatDuration(cdSecs) : '--:--';
    if (resetsAt) State.currentQuotas['grok-' + name] = { timeUntilResetSeconds: cdSecs };
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const card = document.createElement('article');
    card.className = 'quota-card grok-card';
    card.dataset.quota = name;
    card.dataset.provider = 'grok';
    card.style.animationDelay = (idx * 60) + 'ms';
    renderMarkup(card, `
      <header class="card-header">
        <div class="quota-title-block">
          <h2 class="quota-title">
            <svg class="quota-icon" viewBox="0 0 24 24" fill="currentColor"><path d="M12 2a10 10 0 100 20 10 10 0 000-20zm0 2a8 8 0 110 16 8 8 0 010-16zm-1 3v4H7v2h4v4h2v-4h4v-2h-4V7h-2z"/></svg>
            ${label}
          </h2>
        </div>
        <span class="countdown" id="countdown-grok-${escapeHTML(name)}"${resetsAt ? ` data-reset-at="${escapeHTML(resetsAt)}"` : ' style="display:none"'}>${escapeHTML(cdText)}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="percent-grok-${escapeHTML(name)}">${pctStr}%</span>
        <span class="usage-fraction" id="fraction-grok-${escapeHTML(name)}">${escapeHTML(quotaWord("Utilization"))}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(pct)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="progress-grok-${escapeHTML(name)}" style="width:${pctStr}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      <footer class="card-footer">
        <span class="status-badge" id="status-grok-${escapeHTML(name)}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="reset-grok-${escapeHTML(name)}"${resetsAt ? ` data-reset-at="${escapeHTML(resetsAt)}"` : ''}>${resetsAt ? escapeHTML(formatResetTime(resetsAt)) : ''}</span>
      </footer>
    `);
    container.appendChild(card);
  });
}

export function updateGrokQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;
  (quotas || []).forEach(q => {
    const name = q.name || 'credits';
    const pct = q.utilization || 0;
    const pctStr = pct.toFixed(1);
    const status = q.status || getQuotaStatus(pct);
    const pctEl = document.getElementById('percent-grok-' + name);
    if (pctEl) pctEl.textContent = pctStr + '%';
    const fill = document.getElementById('progress-grok-' + name);
    if (fill) {
      fill.style.width = pctStr + '%';
      fill.dataset.status = status;
    }
    const bar = fill ? fill.parentElement : null;
    if (bar) bar.setAttribute('aria-valuenow', Math.round(pct));
    const resetsAt = q.resets_at || q.resetsAt || '';
    const resetEl = document.getElementById('reset-grok-' + name);
    if (resetEl) {
      resetEl.textContent = resetsAt ? formatResetTime(resetsAt) : '';
      if (resetsAt) resetEl.dataset.resetAt = resetsAt;
    }
    const statusEl = document.getElementById('status-grok-' + name);
    if (statusEl) {
      const cfg = statusConfig[status] || statusConfig.healthy;
      statusEl.dataset.status = status;
      renderStatus(statusEl, cfg.icon, cfg.label, true);
    }
    const cd = document.getElementById('countdown-grok-' + name);
    if (cd && resetsAt) {
      const secs = Math.max(0, Math.floor((new Date(resetsAt).getTime() - Date.now()) / 1000));
      State.currentQuotas['grok-' + name] = { timeUntilResetSeconds: secs };
      cd.dataset.resetAt = resetsAt;
      cd.style.display = '';
      cd.textContent = secs > 0 ? formatDuration(secs) : '--:--';
    }
  });
}
