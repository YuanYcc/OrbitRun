import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { formatDuration } from '../format.js';
import { quotaWord, statusConfig } from '../quotas/labels.js';
import { getQuotaStatus } from '../quotas/status.js';
import { State } from '../state.js';
import { formatResetTime } from '../time/format.js';

// Kimi Code quota renderer (weekly / 5h / total style quotas).
function kimiDisplayName(name) {
  const map = { seven_day: '7-day', weekly: '7-day', '5h': '5-hour', total: 'Total' };
  return map[name] || name;
}

export function renderKimiQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;
  container.textContent = '';
  const list = (quotas && quotas.length) ? quotas : [{ name: 'seven_day', utilization: 0, status: 'healthy' }];
  list.forEach((q, idx) => {
    const pct = (q.utilization || 0);
    const pctStr = pct.toFixed(1);
    const status = q.status || getQuotaStatus(pct);
    const name = (q.name || 'seven_day');
    const label = escapeHTML(q.displayName || q.label || kimiDisplayName(name));
    const resetsAt = q.resets_at || q.resetsAt || '';
    const cdSecs = resetsAt ? Math.max(0, Math.floor((new Date(resetsAt).getTime() - Date.now()) / 1000)) : 0;
    const cdText = cdSecs > 0 ? formatDuration(cdSecs) : '--:--';
    if (resetsAt) State.currentQuotas['kimi-' + name] = { timeUntilResetSeconds: cdSecs };
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const card = document.createElement('article');
    card.className = 'quota-card kimi-card';
    card.dataset.quota = name;
    card.dataset.provider = 'kimi';
    card.style.animationDelay = (idx * 60) + 'ms';
    renderMarkup(card, `
      <header class="card-header">
        <div class="quota-title-block">
          <h2 class="quota-title">
            <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="9"/><path d="M8 12h8M12 8v8"/></svg>
            ${label}
          </h2>
        </div>
        <span class="countdown" id="countdown-kimi-${escapeHTML(name)}"${resetsAt ? ` data-reset-at="${escapeHTML(resetsAt)}"` : ' style="display:none"'}>${escapeHTML(cdText)}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="percent-kimi-${escapeHTML(name)}">${pctStr}%</span>
        <span class="usage-fraction" id="fraction-kimi-${escapeHTML(name)}">${escapeHTML(quotaWord("Utilization"))}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(pct)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="progress-kimi-${escapeHTML(name)}" style="width:${pctStr}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      <footer class="card-footer">
        <span class="status-badge" id="status-kimi-${escapeHTML(name)}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="reset-kimi-${escapeHTML(name)}"${resetsAt ? ` data-reset-at="${escapeHTML(resetsAt)}"` : ''}>${resetsAt ? escapeHTML(formatResetTime(resetsAt)) : ''}</span>
      </footer>
    `);
    container.appendChild(card);
  });
}

export function updateKimiQuotaCards(quotas, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;
  // If count changed, full re-render
  if ((quotas || []).length !== container.querySelectorAll('.quota-card').length) {
    renderKimiQuotaCards(quotas, containerId);
    return;
  }
  (quotas || []).forEach(q => {
    const name = q.name || 'seven_day';
    const pct = q.utilization || 0;
    const pctStr = pct.toFixed(1);
    const status = q.status || getQuotaStatus(pct);
    if (!document.getElementById('percent-kimi-' + name)) {
      renderKimiQuotaCards(quotas, containerId);
      return;
    }
    const pctEl = document.getElementById('percent-kimi-' + name);
    if (pctEl) pctEl.textContent = pctStr + '%';
    const fill = document.getElementById('progress-kimi-' + name);
    if (fill) {
      fill.style.width = pctStr + '%';
      fill.dataset.status = status;
    }
    const bar = fill ? fill.parentElement : null;
    if (bar) bar.setAttribute('aria-valuenow', Math.round(pct));
    const resetsAt = q.resets_at || q.resetsAt || '';
    const resetEl = document.getElementById('reset-kimi-' + name);
    if (resetEl) {
      resetEl.textContent = resetsAt ? formatResetTime(resetsAt) : '';
      if (resetsAt) resetEl.dataset.resetAt = resetsAt;
    }
    const statusEl = document.getElementById('status-kimi-' + name);
    if (statusEl) {
      const cfg = statusConfig[status] || statusConfig.healthy;
      statusEl.dataset.status = status;
      renderStatus(statusEl, cfg.icon, cfg.label, true);
    }
    const cd = document.getElementById('countdown-kimi-' + name);
    if (cd && resetsAt) {
      const secs = Math.max(0, Math.floor((new Date(resetsAt).getTime() - Date.now()) / 1000));
      State.currentQuotas['kimi-' + name] = { timeUntilResetSeconds: secs };
      cd.dataset.resetAt = resetsAt;
      cd.style.display = '';
      cd.textContent = secs > 0 ? formatDuration(secs) : '--:--';
    }
  });
}
