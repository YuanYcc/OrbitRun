import { codexAccountParam } from '../accounts/params.js';
import { API_BASE, authFetch } from '../api/http.js';
import { getSegmentStyle, processDataWithGaps } from '../charts/options.js';
import { appendMarkup, escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { formatDuration, formatDurationMins, formatNumber, toTitleCase } from '../format.js';
import { anthropicQuotaIcons } from '../quotas/anthropic.js';
import { codexDisplayNames, filterCodexQuotasForPlan, normalizeCodexPlanType } from '../quotas/codex.js';
import { codexChartColorMap } from '../quotas/colors.js';
import { freshnessLabel, quotaWord, statusConfig } from '../quotas/labels.js';
import { State } from '../state.js';
import { formatResetTime, setResetTimeElement } from '../time/format.js';
import { getThemeColors } from '../ui/colors.js';
import { animateValue } from '../ui/counters.js';
import { showDetailModal } from '../ui/modal.js';

// ── Codex Dynamic Card Rendering ──

// codexAutoStartBadge returns a small pill for a Codex quota card when the
// auto quota-starter (Beta) is enabled for that window. five_hour -> auto_start_5h,
// seven_day -> auto_start_7d. Returns '' otherwise.
export function codexAutoStartBadge(quotaName) {
  const ps = (State.providerSettings && State.providerSettings.codex) || {};
  const env = (State.providerEnvDefaults && State.providerEnvDefaults.codex) || {};
  const key = quotaName === 'five_hour' ? 'auto_start_5h'
    : (quotaName === 'seven_day' ? 'auto_start_7d' : null);
  // A window with nothing saved follows .env, as the daemon does.
  const value = key && ps[key] ? ps[key] : (key ? env[key] : '');
  if (value !== 'on') return '';
  return `<span class="auto-start-badge" title="Auto-start is on (Beta): when this window resets, OrbitRun sends a tiny Codex request to start the window automatically.">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/></svg>
    Auto-start
  </span>`;
}

// syncCodexAutoStartBadges adds/removes the Auto-start badge on already-rendered
// Codex cards to match the current toggle state, without a full re-render. Called
// after saving provider settings so the badge updates immediately. Covers both
// the per-account `.quota-card.codex-card` and the multi-account overview's
// `.account-overview-quota` rows.
export function syncCodexAutoStartBadges() {
  document.querySelectorAll('.quota-card.codex-card').forEach(card => {
    const title = card.querySelector('.quota-title');
    if (!title) return;
    const existing = title.querySelector('.auto-start-badge');
    const html = codexAutoStartBadge(card.dataset.quota);
    if (html && !existing) {
      appendMarkup(title, html);
    } else if (!html && existing) {
      existing.remove();
    }
  });
  document.querySelectorAll('.account-overview-quota[data-quota]').forEach(row => {
    const label = row.querySelector('.aoq-label');
    if (!label) return;
    const existing = label.querySelector('.auto-start-badge');
    const html = codexAutoStartBadge(row.dataset.quota);
    if (html && !existing) {
      appendMarkup(label, html);
    } else if (!html && existing) {
      existing.remove();
    }
  });
}

// Banked reset credits (issue #152): a compact "1 reset" chip in the first
// card header, styled like the peak chip and sharing its floating tooltip.
// The count is available_count, the number the Codex CLI shows. The payload's
// applicable count is narrower (usable right now) and reads 0 while a reset is
// banked, so it is not used for the label. Zero or unknown shows nothing.
function codexResetCreditsCount(rc) {
  if (!rc || typeof rc.available_count !== 'number' || !isFinite(rc.available_count)) return 0;
  return Math.max(0, Math.floor(rc.available_count));
}

function codexResetCreditsTipText(count, nextExpiresAt, expiryUnknown) {
  let tip = count === 1 ? '1 banked reset' : `${count} banked resets`;
  const ms = nextExpiresAt ? new Date(nextExpiresAt).getTime() - Date.now() : NaN;
  if (isFinite(ms)) {
    tip += ms <= 0 ? ' - next expires now' : ` - next expires in ${formatDuration(Math.floor(ms / 1000))}`;
  } else if (expiryUnknown) {
    tip += ' - expiry unknown';
  }
  return tip;
}

function codexResetCreditsTooltip(rc, count) {
  const unknown = Array.isArray(rc.credits) && rc.credits.some(c => c.expiry_unknown);
  return codexResetCreditsTipText(count, rc.next_expires_at, unknown);
}

// The chip re-renders only when its count changes, so the 30s ticker keeps
// the expiry countdown in its tooltip current.
export function refreshResetChipTips(root) {
  (root || document).querySelectorAll('.reset-chip-wrap[data-reset-count]').forEach(el => {
    const count = parseInt(el.dataset.resetCount, 10) || 0;
    if (count <= 0) return;
    const tip = codexResetCreditsTipText(count, el.dataset.resetExpires || '', el.dataset.resetUnknown === '1');
    el.setAttribute('data-peak-tip', tip);
    const label = count === 1 ? '1 reset' : `${count} resets`;
    el.setAttribute('aria-label', `${label}. ${tip}`);
  });
}

function codexResetCreditsHTML(rc) {
  const count = codexResetCreditsCount(rc);
  if (count <= 0) return '';
  const label = count === 1 ? '1 reset' : `${count} resets`;
  const tip = codexResetCreditsTooltip(rc, count);
  const unknown = Array.isArray(rc.credits) && rc.credits.some(c => c.expiry_unknown);
  return `<span class="peak-chip-wrap reset-chip-wrap" data-peak-tip="${escapeHTML(tip)}" data-reset-count="${escapeHTML(count)}" data-reset-expires="${escapeHTML(rc.next_expires_at || '')}" data-reset-unknown="${unknown ? '1' : ''}" tabindex="0" role="img" aria-label="${escapeHTML(label + '. ' + tip)}">`
    + `<span class="peak-chip reset-chip">${escapeHTML(label)}</span>`
    + '</span>';
}

// The chip identity used to decide whether a re-render is needed: only the
// count, so the live expiry tooltip never forces a re-render on every poll.
export function codexResetCreditsKeyFromData(rc) {
  return String(codexResetCreditsCount(rc));
}

export function codexResetCreditsKey(container) {
  if (!container) return '0';
  const chip = container.querySelector('.reset-chip-wrap');
  return chip ? String(parseInt(chip.dataset.resetCount, 10) || 0) : '0';
}

export function renderCodexQuotaCards(quotas, containerId, planType, usageSourceNote, pause) {
  const container = document.getElementById(containerId);
  if (!container) return;
  const visibleQuotas = filterCodexQuotasForPlan(quotas, planType);
  const resetsHTML = codexResetCreditsHTML(pause && pause.resetCredits);
  const sourceNoteHTML = codexPauseNoticeHTML(pause) + codexUsageSourceNoteHTML(usageSourceNote);
  if (visibleQuotas.length === 0) {
    renderMarkup(container, `${sourceNoteHTML}<p class="empty-state">No Codex quota data available yet.</p>`);
    return;
  }

  renderMarkup(container, sourceNoteHTML + visibleQuotas.map((q, i) => {
    const icon = anthropicQuotaIcons[q.name] || '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>';
    const displayName = escapeHTML(quotaWord(q.displayName || codexDisplayNames[q.name] || q.name));
    const cardPercent = q.cardPercent != null ? q.cardPercent : (q.utilization || 0);
    const utilPct = cardPercent.toFixed(1);
    const cardLabel = escapeHTML(quotaWord(q.cardLabel || 'Utilization'));
    const status = q.status || 'healthy';
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const countdownId = `countdown-codex-${escapeHTML(q.name)}`;
    const progressId = `progress-codex-${escapeHTML(q.name)}`;
    const percentId = `percent-codex-${escapeHTML(q.name)}`;
    const statusId = `status-codex-${escapeHTML(q.name)}`;
    const resetId = `reset-codex-${escapeHTML(q.name)}`;

    return `<article class="quota-card codex-card${q.isStale ? ' stale-card' : ''}" data-quota="${escapeHTML(q.name)}" data-provider="codex" role="button" tabindex="0" aria-label="View ${displayName} details" style="animation-delay: ${i * 60}ms">
      <header class="card-header">
        <h2 class="quota-title">
          <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
          ${displayName}
          ${codexAutoStartBadge(q.name)}
          ${i === 0 ? resetsHTML : ''}
        </h2>
        <span class="countdown" id="${countdownId}">${q.timeUntilResetSeconds > 0 ? escapeHTML(formatDuration(q.timeUntilResetSeconds)) : '--:--'}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="${percentId}">${utilPct}%</span>
        <span class="usage-fraction">${cardLabel}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(cardPercent)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="${progressId}" style="width: ${utilPct}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      ${q.ageSeconds != null ? `<div class="card-freshness${q.isStale ? ' stale' : ''}">${escapeHTML(freshnessLabel(q))}</div>` : ''}
      <footer class="card-footer">
        <span class="status-badge" id="${statusId}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="${resetId}"${q.resetsAt ? ` data-reset-at="${escapeHTML(q.resetsAt)}"` : ''}>${q.resetsAt ? escapeHTML(formatResetTime(q.resetsAt)) : ''}</span>
      </footer>
    </article>`;
  }).join(''));

  container.querySelectorAll('.quota-card[role="button"]').forEach(card => {
    const handler = () => {
      const providerCol = card.closest('.provider-column');
      const providerOverride = providerCol ? providerCol.dataset.provider : 'codex';
      openCodexModal(card.dataset.quota, providerOverride);
    };
    card.addEventListener('click', handler);
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handler(); }
    });
  });
}

export function formatCodexPlan(planType, planLabel) {
  if (typeof planLabel === 'string' && planLabel.trim()) return planLabel.trim();
  const normalized = normalizeCodexPlanType(planType);
  if (!normalized) return 'Unknown Plan';
  return toTitleCase(normalized);
}

export function codexUsageSourceNoteHTML(note) {
  if (!note) return '';
  return `<p class="codex-usage-source-note" role="note">${escapeHTML(note)}</p>`;
}

// A paused Codex account needs re-authentication: its last snapshot is stale,
// so flag it instead of rendering the old numbers as live data. Minimal UI: a
// status dot whose tooltip carries the reason, no inline text (issue #147).
function codexPauseNoticeHTML(payload) {
  if (!payload || !payload.paused) return '';
  const reason = payload.pausedReason || 'Polling is paused. Re-authenticate via the Codex CLI to resume.';
  return `<span class="codex-paused-dot" role="img" aria-label="${escapeHTML(reason)}" title="${escapeHTML(reason)}"></span>`;
}

// Render Codex cards for a specific account (used in "both" view with multiple accounts)
export function renderCodexQuotaCardsForAccount(quotas, container, accountName, planType, accountId, usageSourceNote, planLabel, pause) {
  const visibleQuotas = filterCodexQuotasForPlan(quotas, planType);
  const safeAccountId = String(accountId || accountName || 'default').replace(/[^a-zA-Z0-9_-]/g, '-');

  const header = document.createElement('div');
  header.className = 'codex-account-header';
  renderMarkup(header, `
    <span class="codex-account-name">${escapeHTML(accountName)}</span>
    <span class="codex-account-meta">
      ${codexResetCreditsHTML(pause && pause.resetCredits)}
      <span class="codex-account-plan">${escapeHTML(formatCodexPlan(planType, planLabel))}</span>
    </span>
  `);
  container.appendChild(header);
  appendMarkup(container, codexPauseNoticeHTML(pause));
  appendMarkup(container, codexUsageSourceNoteHTML(usageSourceNote));

  if (visibleQuotas.length === 0) {
    const empty = document.createElement('p');
    empty.className = 'empty-state';
    empty.textContent = 'No Codex quota data available for this account yet.';
    container.appendChild(empty);
    return;
  }

  const cardsDiv = document.createElement('div');
  cardsDiv.className = 'codex-account-cards';
  renderMarkup(cardsDiv, visibleQuotas.map((q, i) => {
    const icon = anthropicQuotaIcons[q.name] || '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>';
    const displayName = escapeHTML(quotaWord(q.displayName || codexDisplayNames[q.name] || q.name));
    const cardPercent = q.cardPercent != null ? q.cardPercent : (q.utilization || 0);
    const utilPct = cardPercent.toFixed(1);
    const cardLabel = escapeHTML(quotaWord(q.cardLabel || 'Utilization'));
    const status = q.status || 'healthy';
    const statusCfg = statusConfig[status] || statusConfig.healthy;
    const cardKey = `codex-${safeAccountId}-${escapeHTML(q.name)}`;

    return `<article class="quota-card codex-card${q.isStale ? ' stale-card' : ''}" id="card-${cardKey}" data-quota="${escapeHTML(q.name)}" data-provider="codex" data-account-id="${escapeHTML(accountId)}" aria-label="${escapeHTML(accountName)} ${displayName}" style="animation-delay: ${i * 60}ms">
      <header class="card-header">
        <h2 class="quota-title">
          <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
          ${displayName}
          ${codexAutoStartBadge(q.name)}
        </h2>
        <span class="countdown" id="countdown-${cardKey}">${escapeHTML(q.timeUntilResetSeconds > 0 ? formatDuration(q.timeUntilResetSeconds) : '--:--')}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" id="percent-${cardKey}">${utilPct}%</span>
        <span class="usage-fraction">${cardLabel}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(cardPercent)}" aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" id="progress-${cardKey}" style="width: ${utilPct}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      ${q.ageSeconds != null ? `<div class="card-freshness${q.isStale ? ' stale' : ''}">${escapeHTML(freshnessLabel(q))}</div>` : ''}
      <footer class="card-footer">
        <span class="status-badge" id="status-${cardKey}" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time" id="reset-${cardKey}"${q.resetsAt ? ` data-reset-at="${escapeHTML(q.resetsAt)}"` : ''}>${q.resetsAt ? escapeHTML(formatResetTime(q.resetsAt)) : ''}</span>
      </footer>
    </article>`;
  }).join(''));

  container.appendChild(cardsDiv);
}

export function renderCodexAccountSections(accounts) {
  const container = document.getElementById('codex-accounts-container-both');
  if (!container) return;

  container.textContent = '';
  if (!Array.isArray(accounts) || accounts.length === 0) {
    renderMarkup(container, '<p class="empty-state">No Codex account usage found yet.</p>');
    return;
  }

  accounts.forEach((account) => {
    const accountId = account.accountId || account.id || 1;
    const accountName = account.accountName || account.name || `Account ${accountId}`;
    const section = document.createElement('section');
    section.className = 'codex-account-section';
    section.dataset.accountId = String(accountId);
    renderCodexQuotaCardsForAccount(account.quotas || [], section, accountName, account.planType, accountId, account.usageSourceNote, account.planLabel, account);
    container.appendChild(section);
  });
}

export function updateCodexCard(quota) {
  const key = `codex-${quota.name}`;
  const prev = State.currentQuotas[key];
  const cardPercent = quota.cardPercent != null ? quota.cardPercent : (quota.utilization || 0);
  const cardLabel = quotaWord(quota.cardLabel || 'Utilization');
  State.currentQuotas[key] = {
    percent: cardPercent,
    usage: quota.utilization || 0,
    limit: 100,
    headroom: quota.headroom || Math.max(0, 100 - (quota.utilization || 0)),
    currentRate: quota.currentRate || 0,
    projectedUtil: quota.projectedUtil || 0,
    status: quota.status || 'healthy',
    renewsAt: quota.resetsAt,
    timeUntilReset: quota.timeUntilReset,
    timeUntilResetSeconds: quota.timeUntilResetSeconds || 0,
    cardLabel,
    name: quota.name,
    displayName: quota.displayName,
    ageSeconds: quota.ageSeconds || 0,
    isStale: quota.isStale || false
  };

  const progressEl = document.getElementById(`progress-codex-${quota.name}`);
  const percentEl = document.getElementById(`percent-codex-${quota.name}`);
  const statusEl = document.getElementById(`status-codex-${quota.name}`);
  const resetEl = document.getElementById(`reset-codex-${quota.name}`);
  const countdownEl = document.getElementById(`countdown-codex-${quota.name}`);

  const utilPct = cardPercent.toFixed(1);
  const status = quota.status || 'healthy';

  if (progressEl) {
    progressEl.style.width = `${utilPct}%`;
    progressEl.setAttribute('data-status', status);
  }
  if (percentEl) {
    const oldVal = prev ? prev.percent : 0;
    if (Math.abs(oldVal - cardPercent) > 0.2) {
      animateValue(percentEl, oldVal, cardPercent, 400, v => `${v.toFixed(1)}%`);
    } else {
      percentEl.textContent = `${utilPct}%`;
    }
  }
  if (statusEl) {
    const config = statusConfig[status] || statusConfig.healthy;
    statusEl.setAttribute('data-status', status);
    renderStatus(statusEl, config.icon, config.label);
  }
  if (resetEl) setResetTimeElement(resetEl, quota.resetsAt);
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

function openCodexModal(quotaName, providerOverride) {
  const key = `codex-${quotaName}`;
  const data = State.currentQuotas[key];
  if (!data) return;

  const modal = document.getElementById('detail-modal');
  const titleEl = document.getElementById('modal-title');
  const bodyEl = document.getElementById('modal-body');
  if (!modal || !bodyEl) return;

  const displayName = data.displayName || codexDisplayNames[quotaName] || quotaName;
  titleEl.textContent = displayName;

  const statusCfg = statusConfig[data.status] || statusConfig.healthy;
  const timeLeft = data.timeUntilResetSeconds > 0 ? formatDuration(data.timeUntilResetSeconds) : 'N/A';
  const modalLabel = data.cardLabel || 'Utilization';

  renderMarkup(bodyEl, `
    <div class="modal-kpi-row">
      <div class="modal-kpi">
        <div class="modal-kpi-value">${data.percent.toFixed(1)}%</div>
        <div class="modal-kpi-label">${escapeHTML(modalLabel)}</div>
      </div>
      <div class="modal-kpi">
        <div class="modal-kpi-value"><span class="status-badge" data-status="${escapeHTML(data.status)}"><svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>${escapeHTML(statusCfg.label)}</span></div>
        <div class="modal-kpi-label">Status</div>
      </div>
      <div class="modal-kpi">
        <div class="modal-kpi-value">${escapeHTML(timeLeft)}</div>
        <div class="modal-kpi-label">Until Reset</div>
      </div>
    </div>
    <h3 class="modal-section-title">Usage History</h3>
    <div class="modal-chart-container">
      <canvas id="modal-chart"></canvas>
    </div>
    <h3 class="modal-section-title">Recent Cycles</h3>
    <div class="table-wrapper">
      <table class="data-table" id="modal-cycles-table">
        <thead><tr><th>Cycle</th><th>Duration</th><th>Peak %</th><th>Total %</th></tr></thead>
        <tbody id="modal-cycles-tbody"><tr><td colspan="4" class="empty-state">Loading...</td></tr></tbody>
      </table>
    </div>
  `);

  showDetailModal(modal);

  loadCodexModalChart(quotaName);
  loadCodexModalCycles(quotaName);
}

async function loadCodexModalChart(quotaName) {
  const ctx = document.getElementById('modal-chart');
  if (!ctx || typeof Chart === 'undefined') return;
  if (State.modalChart) { State.modalChart.destroy(); State.modalChart = null; }

  const range = State.currentRange || '6h';
  const rangeKey = range.toLowerCase();
  const timeUnit = ['7d', '30d', '15d'].includes(rangeKey) ? 'day' : 'hour';

  try {
    const res = await authFetch(`${API_BASE}/api/history?range=${range}&provider=codex${codexAccountParam()}`);
    if (!res.ok) return;
    const data = await res.json();
    if (!Array.isArray(data) || data.length === 0) return;

    const colors = getThemeColors();
    const rawData = data.map(d => ({ x: new Date(d.capturedAt), y: d[quotaName] || 0 }));
    const processed = processDataWithGaps(rawData, range);
    const maxVal = Math.max(...data.map(d => d[quotaName] || 0), 0);
    const yMax = maxVal <= 0 ? 10 : maxVal < 5 ? 10 : Math.min(Math.max(Math.ceil((maxVal * 1.2) / 5) * 5, 10), 100);

    State.modalChart = new Chart(ctx, {
      type: 'line',
      data: {
        datasets: [(() => { const c = codexChartColorMap[quotaName] || { border: '#0EA5E9', bg: 'rgba(14, 165, 233, 0.08)' }; return {
          label: codexDisplayNames[quotaName] || quotaName,
          data: processed.data,
          borderColor: c.border,
          backgroundColor: c.bg,
          fill: true,
          tension: 0.3,
          borderWidth: 2.5,
          pointRadius: processed.pointRadii,
          pointHoverRadius: 5,
          spanGaps: true,
          segment: getSegmentStyle(processed.gapSegments, c.border)
        }; })()]
      },
      options: {
        responsive: true, maintainAspectRatio: false,
        plugins: {
          legend: { display: false },
          tooltip: { backgroundColor: colors.surfaceContainer, titleColor: colors.onSurface, bodyColor: colors.text, borderColor: colors.outline, borderWidth: 1, callbacks: { label: c => `${c.parsed.y.toFixed(1)}%` } }
        },
        scales: {
          x: { type: 'time', time: { unit: timeUnit, displayFormats: { minute: 'HH:mm', hour: ['7d', '30d', '15d', '24h', '3d'].includes(rangeKey) ? 'MMM d, HH:mm' : 'HH:mm', day: 'MMM d' } }, grid: { color: colors.grid, drawBorder: false }, ticks: { color: colors.text, maxTicksLimit: 6, source: 'auto' } },
          y: { grid: { color: colors.grid, drawBorder: false }, ticks: { color: colors.text, callback: v => v + '%' }, min: 0, max: yMax }
        }
      }
    });
  } catch (err) { reportDashboardError('loadCodexModalChart', err); }
}

async function loadCodexModalCycles(quotaName) {
  try {
    const res = await authFetch(`${API_BASE}/api/cycles?type=${quotaName}&provider=codex${codexAccountParam()}`);
    if (!res.ok) return;
    const cycles = await res.json();
    const tbody = document.getElementById('modal-cycles-tbody');
    if (!tbody) return;
    const recent = cycles.slice(0, 5);
    if (recent.length === 0) {
      renderMarkup(tbody, '<tr><td colspan="4" class="empty-state">No cycles yet.</td></tr>');
      return;
    }
    renderMarkup(tbody, recent.map(cycle => {
      const start = new Date(cycle.cycleStart);
      const end = cycle.cycleEnd ? new Date(cycle.cycleEnd) : new Date();
      const durationMins = Math.round((end - start) / 60000);
      const isActive = !cycle.cycleEnd;
      return `<tr>
        <td>#${escapeHTML(cycle.id)}${isActive ? ' <span class="badge">Active</span>' : ''}</td>
        <td>${escapeHTML(formatDurationMins(durationMins))}</td>
        <td>${formatNumber(cycle.peakUtilization || 0)}%</td>
        <td>${formatNumber(cycle.totalDelta || 0)}%</td>
      </tr>`;
    }).join(''));
  } catch (err) { reportDashboardError('loadCodexModalCycles', err); }
}
