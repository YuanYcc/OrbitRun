import { providerParam } from '../accounts/params.js';
import { API_BASE, authFetch } from '../api/http.js';
import { requestAccountChanged, requestAccountFor } from '../charts/status.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { formatDurationMins, formatNumber } from '../format.js';
import { getCodexSessionLabel, updateCodexSessionHeaders } from '../quotas/codex.js';
import { State, getCurrentProvider, shouldShowSessionsTable } from '../state.js';
import { getAnthropicSessionLabel, updateAnthropicSessionHeaders } from './anthropic.js';
import { renderPagination } from './pagination.js';

// ── Sessions Table (client-side search/sort/paginate + expandable rows) ──

export async function fetchSessions() {
  if (!shouldShowSessionsTable()) return;
  const requestProvider = getCurrentProvider();
  // Hide sessions section for providers without session tracking.
  const sessionsEl = document.getElementById('sessions-section');
  if (requestProvider === 'minimax' || requestProvider === 'alibaba') {
    if (sessionsEl) sessionsEl.hidden = true;
    return;
  }
  if (sessionsEl) sessionsEl.hidden = false;
  const requestAccount = requestAccountFor(requestProvider);
  const requestSeq = (State.sessionsRequestSeq || 0) + 1;
  State.sessionsRequestSeq = requestSeq;

  try {
    const res = await authFetch(`${API_BASE}/api/sessions?${providerParam()}`);
    if (!res.ok) throw new Error('Failed to fetch sessions');
    const data = await res.json();
    if (State.sessionsRequestSeq !== requestSeq) return;
    if (getCurrentProvider() !== requestProvider) return;
    if (requestAccountChanged(requestProvider, requestAccount)) return;

    const provider = requestProvider;

    if (provider === 'both') {
      // "both" response: { synthetic: [...], zai: [...], anthropic: [...], codex: [...] }
      let merged = [];
      if (data.synthetic) merged = merged.concat(data.synthetic.map(s => ({ ...s, _provider: 'Syn' })));
      if (data.zai) merged = merged.concat(data.zai.map(s => ({ ...s, _provider: 'Z.ai' })));
      if (data.anthropic) merged = merged.concat(data.anthropic.map(s => ({ ...s, _provider: 'Anth' })));
      if (data.minimax) merged = merged.concat(data.minimax.map(s => ({ ...s, _provider: 'MiniMax' })));
      if (data.gemini) merged = merged.concat(data.gemini.map(s => ({ ...s, _provider: 'Gemini' })));
      if (data.codex) merged = merged.concat(data.codex.map(s => ({ ...s, _provider: 'Codex' })));
      merged.sort((a, b) => new Date(b.startedAt).getTime() - new Date(a.startedAt).getTime());
      State.allSessionsData = merged;
    } else {
      State.allSessionsData = data;
    }
    State.sessionsPage = 1;
    renderSessionsTable();
    // Update Anthropic session headers with actual quota names after render
    if (getCurrentProvider() === 'anthropic') {
      updateAnthropicSessionHeaders();
    } else if (getCurrentProvider() === 'codex') {
      updateCodexSessionHeaders();
    }
  } catch (err) {
    reportDashboardError('fetchSessions', err);
  }
}

function getSessionComputedFields(session) {
  const start = new Date(session.startedAt);
  const end = session.endedAt ? new Date(session.endedAt) : new Date();
  const durationMins = Math.round((end - start) / 60000);
  const totalConsumption = (session.maxSubRequests || 0) + (session.maxSearchRequests || 0) + (session.maxToolRequests || 0);
  const durationHours = durationMins / 60;
  const consumptionRate = durationHours > 0 ? totalConsumption / durationHours : 0;
  const snapshotsPerMin = durationMins > 0 ? (session.snapshotCount || 0) / durationMins : 0;
  return {
    start, end, durationMins,
    durationStr: formatDurationMins(durationMins),
    isActive: !session.endedAt,
    totalConsumption, consumptionRate, snapshotsPerMin, durationHours
  };
}

export function renderSessionsTable() {
  const tbody = document.getElementById('sessions-tbody');
  const infoEl = document.getElementById('sessions-info');
  const paginationEl = document.getElementById('sessions-pagination');
  if (!tbody) return;

  const provider = getCurrentProvider();
  const isBoth = provider === 'both';
  const isZai = provider === 'zai';
  const isAnthropic = provider === 'anthropic';
  const isCodex = provider === 'codex';
  const isMiniMax = provider === 'minimax';
  const isAntigravity = provider === 'antigravity';
  const isGemini = provider === 'gemini';
  const colSpan = isBoth ? 6 : isZai ? 5 : isCodex ? 6 : isMiniMax ? 6 : isAntigravity ? 7 : isGemini ? 7 : 7;

  let data = State.allSessionsData.map((s, i) => ({ ...s, _computed: getSessionComputedFields(s), _index: i }));

  // Sort
  if (State.sessionsSort.key) {
    const dir = State.sessionsSort.dir === 'asc' ? 1 : -1;
    data.sort((a, b) => {
      let va, vb;
      switch (State.sessionsSort.key) {
        case 'id': va = a.id; vb = b.id; break;
        case 'start': va = a._computed.start.getTime(); vb = b._computed.start.getTime(); break;
        case 'end': va = a._computed.end.getTime(); vb = b._computed.end.getTime(); break;
        case 'duration': va = a._computed.durationMins; vb = b._computed.durationMins; break;
        case 'snapshots': va = a.snapshotCount || 0; vb = b.snapshotCount || 0; break;
        case 'sub': va = a.maxSubRequests; vb = b.maxSubRequests; break;
        case 'search': va = a.maxSearchRequests; vb = b.maxSearchRequests; break;
        case 'tool': va = a.maxToolRequests; vb = b.maxToolRequests; break;
        case 'provider': va = a._provider || ''; vb = b._provider || ''; break;
        default: va = 0; vb = 0;
      }
      return va > vb ? dir : va < vb ? -dir : 0;
    });
  }

  const total = data.length;
  const pageSize = State.sessionsPageSize;
  const totalPages = pageSize > 0 ? Math.max(1, Math.ceil(total / pageSize)) : 1;
  if (State.sessionsPage > totalPages) State.sessionsPage = totalPages;
  const page = State.sessionsPage;
  const startIdx = pageSize > 0 ? (page - 1) * pageSize : 0;
  const pageData = pageSize > 0 ? data.slice(startIdx, startIdx + pageSize) : data;

  if (infoEl) {
    if (total === 0) {
      // The empty row already says so.
      infoEl.textContent = '';
    } else {
      infoEl.textContent = `Showing ${startIdx + 1}-${Math.min(startIdx + pageData.length, total)} of ${total}`;
    }
  }

  if (total === 0) {
    renderMarkup(tbody, `<tr><td colspan="${colSpan}" class="empty-state">No sessions recorded yet.</td></tr>`);
  } else if (isBoth) {
    // Both: show Provider, Session, Start, End, Duration, Snapshots
    renderMarkup(tbody, pageData.map(session => {
      const c = session._computed;
      return `<tr class="session-row">
        <td><span class="badge">${escapeHTML(session._provider || '-')}</span></td>
        <td>${escapeHTML(session.id.slice(0, 8))}${c.isActive ? ' <span class="badge">Active</span>' : ''}</td>
        <td>${c.start.toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</td>
        <td>${session.endedAt ? new Date(session.endedAt).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : 'Active'}</td>
        <td>${escapeHTML(c.durationStr)}</td>
        <td>${escapeHTML(session.snapshotCount || 0)}</td>
      </tr>`;
    }).join(''));
  } else if (isZai) {
    // Z.ai: show Session, Start, End, Duration, Snapshots
    renderMarkup(tbody, pageData.map(session => {
      const c = session._computed;
      const isExpanded = State.expandedSessionId === session.id;
      const mainRow = `<tr class="session-row" role="button" tabindex="0" data-session-id="${escapeHTML(session.id)}">
        <td>${escapeHTML(session.id.slice(0, 8))}${c.isActive ? ' <span class="badge">Active</span>' : ''}</td>
        <td>${c.start.toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</td>
        <td>${session.endedAt ? new Date(session.endedAt).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : 'Active'}</td>
        <td>${escapeHTML(c.durationStr)}</td>
        <td>${escapeHTML(session.snapshotCount || 0)}</td>
      </tr>`;
      const detailRow = `<tr class="session-detail-row ${isExpanded ? 'expanded' : ''}" data-detail-for="${escapeHTML(session.id)}">
        <td colspan="${colSpan}">
          <div class="session-detail-content">
            <div class="session-detail-grid">
              <div class="detail-item">
                <span class="detail-label">Poll Interval</span>
                <span class="detail-value">${session.pollInterval ? Math.round(session.pollInterval / 1000) : '-'}s</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots</span>
                <span class="detail-value">${escapeHTML(session.snapshotCount || 0)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots/min</span>
                <span class="detail-value">${c.snapshotsPerMin.toFixed(2)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Duration</span>
                <span class="detail-value">${escapeHTML(c.durationStr)}</span>
              </div>
            </div>
          </div>
        </td>
      </tr>`;
      return mainRow + detailRow;
    }).join(''));
  } else if (isAnthropic) {
    // Anthropic: show Session, Start, End, Duration, + dynamic quota columns (max 3)
    // Labels come from State.anthropicSessionQuotas (populated on first current-data fetch)
    const lbl0 = getAnthropicSessionLabel(0);
    const lbl1 = getAnthropicSessionLabel(1);
    const lbl2 = getAnthropicSessionLabel(2);
    renderMarkup(tbody, pageData.map(session => {
      const c = session._computed;
      const isExpanded = State.expandedSessionId === session.id;
      const fmtPct = (v) => v != null ? v.toFixed(1) + '%' : '-';
      const fmtDelta = (start, end) => {
        const d = (end || 0) - (start || 0);
        return d >= 0 ? `+${d.toFixed(1)}%` : `${d.toFixed(1)}%`;
      };
      // Format with delta inline: "45.2% (+12.3%)"
      const fmtWithDelta = (start, max) => {
        const pct = max != null ? max.toFixed(1) + '%' : '-';
        if (start == null || max == null) return pct;
        const d = max - start;
        const delta = d >= 0 ? `+${d.toFixed(1)}%` : `${d.toFixed(1)}%`;
        return `${pct} <span class="delta">(${delta})</span>`;
      };
      const mainRow = `<tr class="session-row" role="button" tabindex="0" data-session-id="${escapeHTML(session.id)}">
        <td>${escapeHTML(session.id.slice(0, 8))}${c.isActive ? ' <span class="badge">Active</span>' : ''}</td>
        <td>${c.start.toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</td>
        <td>${session.endedAt ? new Date(session.endedAt).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : 'Active'}</td>
        <td>${escapeHTML(c.durationStr)}</td>
        <td>${fmtWithDelta(session.startSubRequests, session.maxSubRequests)}</td>
        <td>${fmtWithDelta(session.startSearchRequests, session.maxSearchRequests)}</td>
        <td>${fmtWithDelta(session.startToolRequests, session.maxToolRequests)}</td>
      </tr>`;
      const detailRow = `<tr class="session-detail-row ${isExpanded ? 'expanded' : ''}" data-detail-for="${escapeHTML(session.id)}">
        <td colspan="${colSpan}">
          <div class="session-detail-content">
            <div class="session-detail-grid">
              <div class="detail-item">
                <span class="detail-label">${escapeHTML(lbl0)}</span>
                <span class="detail-value">${fmtPct(session.startSubRequests)} &rarr; ${fmtPct(session.maxSubRequests)} (${fmtDelta(session.startSubRequests, session.maxSubRequests)})</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">${escapeHTML(lbl1)}</span>
                <span class="detail-value">${fmtPct(session.startSearchRequests)} &rarr; ${fmtPct(session.maxSearchRequests)} (${fmtDelta(session.startSearchRequests, session.maxSearchRequests)})</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">${escapeHTML(lbl2)}</span>
                <span class="detail-value">${fmtPct(session.startToolRequests)} &rarr; ${fmtPct(session.maxToolRequests)} (${fmtDelta(session.startToolRequests, session.maxToolRequests)})</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots</span>
                <span class="detail-value">${escapeHTML(session.snapshotCount || 0)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots/min</span>
                <span class="detail-value">${c.snapshotsPerMin.toFixed(2)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Duration</span>
                <span class="detail-value">${escapeHTML(c.durationStr)}</span>
              </div>
            </div>
          </div>
        </td>
      </tr>`;
      return mainRow + detailRow;
    }).join(''));
  } else if (isCodex) {
    // Codex: show Session, Start, End, Duration, 2 dynamic quota columns
    const codexLabel0 = getCodexSessionLabel(0);
    const codexLabel1 = getCodexSessionLabel(1);
    renderMarkup(tbody, pageData.map(session => {
      const c = session._computed;
      const isExpanded = State.expandedSessionId === session.id;
      const fmtPct = (v) => v != null ? v.toFixed(1) + '%' : '-';
      const fmtDelta = (start, end) => {
        const d = (end || 0) - (start || 0);
        return d >= 0 ? `+${d.toFixed(1)}%` : `${d.toFixed(1)}%`;
      };
      const fmtWithDelta = (start, max) => {
        const pct = max != null ? max.toFixed(1) + '%' : '-';
        if (start == null || max == null) return pct;
        const d = max - start;
        const delta = d >= 0 ? `+${d.toFixed(1)}%` : `${d.toFixed(1)}%`;
        return `${pct} <span class="delta">(${delta})</span>`;
      };
      const mainRow = `<tr class="session-row" role="button" tabindex="0" data-session-id="${escapeHTML(session.id)}">
        <td>${escapeHTML(session.id.slice(0, 8))}${c.isActive ? ' <span class="badge">Active</span>' : ''}</td>
        <td>${c.start.toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</td>
        <td>${session.endedAt ? new Date(session.endedAt).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : 'Active'}</td>
        <td>${escapeHTML(c.durationStr)}</td>
        <td>${fmtWithDelta(session.startSubRequests, session.maxSubRequests)}</td>
        <td>${fmtWithDelta(session.startSearchRequests, session.maxSearchRequests)}</td>
      </tr>`;
      const detailRow = `<tr class="session-detail-row ${isExpanded ? 'expanded' : ''}" data-detail-for="${escapeHTML(session.id)}">
        <td colspan="${colSpan}">
          <div class="session-detail-content">
            <div class="session-detail-grid">
              <div class="detail-item">
                <span class="detail-label">${escapeHTML(codexLabel0)}</span>
                <span class="detail-value">${fmtPct(session.startSubRequests)} &rarr; ${fmtPct(session.maxSubRequests)} (${fmtDelta(session.startSubRequests, session.maxSubRequests)})</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">${escapeHTML(codexLabel1)}</span>
                <span class="detail-value">${fmtPct(session.startSearchRequests)} &rarr; ${fmtPct(session.maxSearchRequests)} (${fmtDelta(session.startSearchRequests, session.maxSearchRequests)})</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots</span>
                <span class="detail-value">${escapeHTML(session.snapshotCount || 0)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots/min</span>
                <span class="detail-value">${c.snapshotsPerMin.toFixed(2)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Duration</span>
                <span class="detail-value">${escapeHTML(c.durationStr)}</span>
              </div>
            </div>
          </div>
        </td>
      </tr>`;
      return mainRow + detailRow;
    }).join(''));
  } else if (isMiniMax) {
    // Helper to get current MiniMax plan quota total from loaded card data
    function _minimaxQuotaTotal() {
      for (const [key, q] of Object.entries(State.currentQuotas || {})) {
        if (q && q.total > 0 && String(key).startsWith('minimax')) return q.total;
      }
      return 0;
    }
    renderMarkup(tbody, pageData.map(session => {
      const c = session._computed;
      const isExpanded = State.expandedSessionId === session.id;
      const startUsed = Number(session.startSubRequests || 0);
      const peakUsed = Number(session.maxSubRequests || 0);
      const sessionDelta = Math.max(0, peakUsed - startUsed);
      const hourlyRate = c.durationHours > 0 ? sessionDelta / c.durationHours : 0;

      const quotaTotal = _minimaxQuotaTotal();
      const peakPct = quotaTotal > 0 ? ((peakUsed / quotaTotal) * 100).toFixed(1) + '%' : '';
      const mainRow = `<tr class="session-row" role="button" tabindex="0" data-session-id="${escapeHTML(session.id)}">
        <td>${c.start.toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</td>
        <td>${session.endedAt ? new Date(session.endedAt).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : '<span class="badge badge-active">Active</span>'}</td>
        <td>${escapeHTML(c.durationStr)}</td>
        <td>${formatNumber(peakUsed)}${peakPct ? ' (' + peakPct + ')' : ''}</td>
        <td>${formatNumber(sessionDelta)}</td>
        <td>${escapeHTML(session.snapshotCount || 0)}</td>
      </tr>`;

      // Weekly quota data (repurposed fields: searchRequests=weekly, toolRequests=weeklyTotal)
      const weeklyPeak = Number(session.maxSearchRequests || 0);
      const weeklyStart = Number(session.startSearchRequests || 0);
      const weeklyTotal = Number(session.maxToolRequests || 0);
      const weeklyDelta = Math.max(0, weeklyPeak - weeklyStart);
      const weeklyPct = weeklyTotal > 0 ? ((weeklyPeak / weeklyTotal) * 100).toFixed(1) + '%' : '';
      const hasWeekly = weeklyTotal > 0;

      const detailRow = `<tr class="session-detail-row ${isExpanded ? 'expanded' : ''}" data-detail-for="${escapeHTML(session.id)}">
        <td colspan="${colSpan}">
          <div class="session-detail-content">
            <div class="session-detail-grid">
              <div class="detail-item">
                <span class="detail-label">Quota Pool</span>
                <span class="detail-value">MiniMax Coding Plan</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Start Used</span>
                <span class="detail-value">${formatNumber(startUsed)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Peak Used</span>
                <span class="detail-value">${formatNumber(peakUsed)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Session Delta</span>
                <span class="detail-value">${formatNumber(sessionDelta)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Burn Rate</span>
                <span class="detail-value">${hourlyRate > 0 ? `${formatNumber(hourlyRate)}/hr` : '0/hr'}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots/min</span>
                <span class="detail-value">${c.snapshotsPerMin.toFixed(2)}</span>
              </div>
              ${hasWeekly ? `
              <div class="detail-item" style="grid-column: 1 / -1; border-top: 1px solid var(--border-default, #e0e0e0); padding-top: 8px; margin-top: 4px;">
                <span class="detail-label" style="font-weight: 600;">Weekly Quota</span>
                <span class="detail-value">${formatNumber(weeklyPeak)} / ${formatNumber(weeklyTotal)}${weeklyPct ? ' (' + weeklyPct + ')' : ''}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Weekly Start</span>
                <span class="detail-value">${formatNumber(weeklyStart)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Weekly Delta</span>
                <span class="detail-value">${formatNumber(weeklyDelta)}</span>
              </div>` : ''}
            </div>
          </div>
        </td>
      </tr>`;

      return mainRow + detailRow;
    }).join(''));
  } else if (provider === 'antigravity') {
    // Antigravity: show Session, Start, End, Duration, and grouped quota usage
    renderMarkup(tbody, pageData.map(session => {
      const c = session._computed;
      const isExpanded = State.expandedSessionId === session.id;
      const fmtPct = (v) => v != null ? v.toFixed(1) + '%' : '-';
      const fmtDelta = (start, end) => {
        const d = (end || 0) - (start || 0);
        return d >= 0 ? `+${d.toFixed(1)}%` : `${d.toFixed(1)}%`;
      };
      const fmtWithDelta = (start, max) => {
        const pct = max != null ? max.toFixed(1) + '%' : '-';
        if (start == null || max == null) return pct;
        const d = max - start;
        const delta = d >= 0 ? `+${d.toFixed(1)}%` : `${d.toFixed(1)}%`;
        return `${pct} <span class="delta">(${delta})</span>`;
      };

      const mainRow = `<tr class="session-row" role="button" tabindex="0" data-session-id="${escapeHTML(session.id)}">
        <td>${escapeHTML(session.id.slice(0, 8))}${c.isActive ? ' <span class="badge">Active</span>' : ''}</td>
        <td>${c.start.toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</td>
        <td>${session.endedAt ? new Date(session.endedAt).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : 'Active'}</td>
        <td>${escapeHTML(c.durationStr)}</td>
        <td>${fmtWithDelta(session.startSubRequests, session.maxSubRequests)}</td>
        <td>${fmtWithDelta(session.startSearchRequests, session.maxSearchRequests)}</td>
      </tr>`;

      const detailRow = `<tr class="session-detail-row ${isExpanded ? 'expanded' : ''}" data-detail-for="${escapeHTML(session.id)}">
        <td colspan="6">
          <div class="session-detail-content">
            <div class="session-detail-grid">
              <div class="detail-item">
                <span class="detail-label">Claude + GPT Quota</span>
                <span class="detail-value">${fmtPct(session.startSubRequests)} &rarr; ${fmtPct(session.maxSubRequests)} (${fmtDelta(session.startSubRequests, session.maxSubRequests)})</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Gemini Quota</span>
                <span class="detail-value">${fmtPct(session.startSearchRequests)} &rarr; ${fmtPct(session.maxSearchRequests)} (${fmtDelta(session.startSearchRequests, session.maxSearchRequests)})</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots</span>
                <span class="detail-value">${escapeHTML(session.snapshotCount || 0)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots/min</span>
                <span class="detail-value">${c.snapshotsPerMin.toFixed(2)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Duration</span>
                <span class="detail-value">${escapeHTML(c.durationStr)}</span>
              </div>
            </div>
          </div>
        </td>
      </tr>`;
      return mainRow + detailRow;
    }).join(''));
  } else if (isGemini) {
    // Gemini: show Session, Start, End, Duration, and per-model usage percentages
    renderMarkup(tbody, pageData.map(session => {
      const c = session._computed;
      const isExpanded = State.expandedSessionId === session.id;
      const fmtPct = (v) => v != null ? v.toFixed(1) + '%' : '-';
      const fmtDelta = (start, end) => {
        const d = (end || 0) - (start || 0);
        return d >= 0 ? `+${d.toFixed(1)}%` : `${d.toFixed(1)}%`;
      };
      const fmtWithDelta = (start, max) => {
        const pct = max != null ? max.toFixed(1) + '%' : '-';
        if (start == null || max == null) return pct;
        const d = max - start;
        const delta = d >= 0 ? `+${d.toFixed(1)}%` : `${d.toFixed(1)}%`;
        return `${pct} <span class="delta">(${delta})</span>`;
      };

      const mainRow = `<tr class="session-row" role="button" tabindex="0" data-session-id="${escapeHTML(session.id)}">
        <td>${escapeHTML(session.id.slice(0, 8))}${c.isActive ? ' <span class="badge">Active</span>' : ''}</td>
        <td>${c.start.toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</td>
        <td>${session.endedAt ? new Date(session.endedAt).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : 'Active'}</td>
        <td>${escapeHTML(c.durationStr)}</td>
        <td>${fmtWithDelta(session.startSubRequests, session.maxSubRequests)}</td>
        <td>${fmtWithDelta(session.startSearchRequests, session.maxSearchRequests)}</td>
        <td>${fmtWithDelta(session.startToolRequests, session.maxToolRequests)}</td>
      </tr>`;

      const detailRow = `<tr class="session-detail-row ${isExpanded ? 'expanded' : ''}" data-detail-for="${escapeHTML(session.id)}">
        <td colspan="7">
          <div class="session-detail-content">
            <div class="session-detail-grid">
              <div class="detail-item">
                <span class="detail-label">Model Quota 1</span>
                <span class="detail-value">${fmtPct(session.startSubRequests)} &rarr; ${fmtPct(session.maxSubRequests)} (${fmtDelta(session.startSubRequests, session.maxSubRequests)})</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Model Quota 2</span>
                <span class="detail-value">${fmtPct(session.startSearchRequests)} &rarr; ${fmtPct(session.maxSearchRequests)} (${fmtDelta(session.startSearchRequests, session.maxSearchRequests)})</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Model Quota 3</span>
                <span class="detail-value">${fmtPct(session.startToolRequests)} &rarr; ${fmtPct(session.maxToolRequests)} (${fmtDelta(session.startToolRequests, session.maxToolRequests)})</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots</span>
                <span class="detail-value">${escapeHTML(session.snapshotCount || 0)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots/min</span>
                <span class="detail-value">${c.snapshotsPerMin.toFixed(2)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Duration</span>
                <span class="detail-value">${escapeHTML(c.durationStr)}</span>
              </div>
            </div>
          </div>
        </td>
      </tr>`;
      return mainRow + detailRow;
    }).join(''));
  } else {
    // Synthetic: show Session, Start, End, Duration, Sub, Search, Tool
    renderMarkup(tbody, pageData.map(session => {
      const c = session._computed;
      const isExpanded = State.expandedSessionId === session.id;
      const mainRow = `<tr class="session-row" role="button" tabindex="0" data-session-id="${escapeHTML(session.id)}">
        <td>${escapeHTML(session.id.slice(0, 8))}${c.isActive ? ' <span class="badge">Active</span>' : ''}</td>
        <td>${c.start.toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</td>
        <td>${session.endedAt ? new Date(session.endedAt).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : 'Active'}</td>
        <td>${escapeHTML(c.durationStr)}</td>
        <td>${formatNumber(session.maxSubRequests)}</td>
        <td>${formatNumber(session.maxSearchRequests)}</td>
        <td>${formatNumber(session.maxToolRequests)}</td>
      </tr>`;
      const detailRow = `<tr class="session-detail-row ${isExpanded ? 'expanded' : ''}" data-detail-for="${escapeHTML(session.id)}">
        <td colspan="${colSpan}">
          <div class="session-detail-content">
            <div class="session-detail-grid">
              <div class="detail-item">
                <span class="detail-label">Sub Max</span>
                <span class="detail-value">${formatNumber(session.maxSubRequests)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Search Max</span>
                <span class="detail-value">${formatNumber(session.maxSearchRequests)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Tool Max</span>
                <span class="detail-value">${formatNumber(session.maxToolRequests)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Total Consumption</span>
                <span class="detail-value">${formatNumber(c.totalConsumption)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Rate</span>
                <span class="detail-value">${formatNumber(c.consumptionRate)}/hr</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots/min</span>
                <span class="detail-value">${c.snapshotsPerMin.toFixed(2)}</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Poll Interval</span>
                <span class="detail-value">${session.pollInterval ? Math.round(session.pollInterval / 1000) : '-'}s</span>
              </div>
              <div class="detail-item">
                <span class="detail-label">Snapshots</span>
                <span class="detail-value">${escapeHTML(session.snapshotCount || 0)}</span>
              </div>
            </div>
          </div>
        </td>
      </tr>`;
      return mainRow + detailRow;
    }).join(''));
  }

  // Pagination
  if (paginationEl) {
    renderMarkup(paginationEl, (pageSize > 0 && totalPages > 1) ? renderPagination('sessions', page, totalPages) : '');
  }
}
