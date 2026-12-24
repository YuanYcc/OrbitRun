import {
  alibabaAccountParam,
  anthropicAccountParam,
  codexAccountParam,
  minimaxAccountParam,
  providerParam,
} from '../accounts/params.js';
import { authFetch } from '../api/http.js';
import { overviewAccounts } from '../charts/accounts.js';
import { requestAccountChanged, requestAccountFor } from '../charts/status.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { formatDuration, formatNumber } from '../format.js';
import { formatBalanceAmount, isBalanceProvider } from '../providers/balance.js';
import { getQuotaDisplayName } from '../quotas/overview.js';
import { State, getCurrentProvider, isAccountsOverviewMode, shouldShowCyclesTable } from '../state.js';
import { handleTableSort } from './actions.js';
import {
  fmtPctWithDelta,
  getCrossQuotaDelta,
  getCrossQuotaPercent,
  getCrossQuotaValue,
  getThresholdClass,
} from './overview.js';
import { renderPagination } from './pagination.js';
import { formatDateTime } from '../time/format.js';

// ── Cycles Table (client-side search/sort/paginate) ──

export async function fetchCycles() {
  if (!shouldShowCyclesTable()) return;
  const requestProvider = getCurrentProvider();
  const requestAccount = requestAccountFor(requestProvider);
  const requestRange = State.cyclesRange;
  const requestSeq = (State.cyclesRequestSeq || 0) + 1;
  State.cyclesRequestSeq = requestSeq;
  const provider = requestProvider;
  const loggingHistoryProviders = new Set(['synthetic', 'zai', 'anthropic', 'copilot', 'codex', 'antigravity', 'minimax', 'gemini', 'cursor', 'grok', 'kimi', 'mistral', 'opencode', 'ollama', 'muse', 'commandcode', 'alibaba', 'moonshot', 'deepseek']);

  // All-accounts overview: fetch each account's logging history and merge,
  // tagging every row with its account name for the combined table.
  if (isAccountsOverviewMode(provider)) {
    const rangeDays = Math.min(30, Math.max(1, Math.ceil(State.cyclesRange / (24 * 60 * 60 * 1000))));
    const dynamicLimit = Math.min(50000, rangeDays * 24 * 60);
    const accounts = overviewAccounts(provider);
    const results = await Promise.all(accounts.map(async (acc) => {
      const url = `/api/logging-history?provider=${provider}&limit=${dynamicLimit}&range=${rangeDays}&account=${encodeURIComponent(acc.id)}`;
      try {
        const r = await authFetch(url);
        if (!r.ok) return { acc, logs: [], quotaNames: [] };
        const d = await r.json();
        return { acc, logs: d.logs || [], quotaNames: d.quotaNames || [] };
      } catch (e) {
        return { acc, logs: [], quotaNames: [] };
      }
    }));
    if (State.cyclesRequestSeq !== requestSeq) return;
    if (getCurrentProvider() !== requestProvider) return;
    if (!isAccountsOverviewMode(provider)) return;
    if (State.cyclesRange !== requestRange) return;
    const qn = new Set();
    const merged = [];
    results.forEach(({ acc, logs, quotaNames }) => {
      quotaNames.forEach(n => qn.add(n));
      logs.forEach(log => merged.push({
        cycleId: log.id,
        cycleStart: log.capturedAt,
        cycleEnd: log.capturedAt,
        totalDelta: 0,
        crossQuotas: log.crossQuotas || [],
        _account: acc.name,
      }));
    });
    merged.sort((a, b) => new Date(b.cycleStart).getTime() - new Date(a.cycleStart).getTime());
    State.allCyclesData = merged;
    State.cyclesQuotaNames = [...qn];
    State.cyclesPage = 1;
    State.isLoggingHistory = true;
    renderCyclesTable();
    return;
  }

  if (loggingHistoryProviders.has(provider)) {
    // Convert range from ms to days (min 1, max 30)
    const rangeDays = Math.min(30, Math.max(1, Math.ceil(State.cyclesRange / (24 * 60 * 60 * 1000))));
    // Calculate limit based on range: 1 minute polling = rangeDays * 24 * 60 records
    // Cap at 50000 for performance (enough for ~35 days of 1-minute data)
    const dynamicLimit = Math.min(50000, rangeDays * 24 * 60);
    const accountParam = provider === 'codex' ? codexAccountParam() : provider === 'minimax' ? minimaxAccountParam() : provider === 'alibaba' ? alibabaAccountParam() : provider === 'anthropic' ? anthropicAccountParam() : '';
    const url = `/api/logging-history?provider=${provider}&limit=${dynamicLimit}&range=${rangeDays}${accountParam}`;
    const dataKey = `${provider}${accountParam}`;
    try {
      const res = await authFetch(url);
      if (!res.ok) throw new Error('Failed to fetch logging history');
      const data = await res.json();
      if (State.cyclesRequestSeq !== requestSeq) return;
      if (getCurrentProvider() !== requestProvider) return;
      if (requestAccountChanged(requestProvider, requestAccount)) return;
      if (State.cyclesRange !== requestRange) return;

      State.allCyclesData = (data.logs || []).map(log => ({
        cycleId: log.id,
        cycleStart: log.capturedAt,
        cycleEnd: log.capturedAt,
        totalDelta: 0,
        crossQuotas: log.crossQuotas || [],
      }));
      State.cyclesQuotaNames = data.quotaNames || [];
      if (isBalanceProvider(requestProvider)) State.balanceCurrency = data.currency || '';
      State.cyclesPage = 1;
      State.isLoggingHistory = true;
      State.cyclesDataKey = dataKey;
      State.cyclesFetchFailed = false;
      renderCyclesTable();
    } catch (err) {
      // Still switch to the logging-history columns: the server-rendered
      // fallback has cycle columns. Keep the last rows of this provider and
      // account (stale beats blank), never another account's.
      if (State.cyclesRequestSeq !== requestSeq) return;
      if (getCurrentProvider() !== requestProvider) return;
      if (requestAccountChanged(requestProvider, requestAccount)) return;
      if (State.cyclesRange !== requestRange) return;
      if (State.cyclesDataKey !== dataKey) {
        State.allCyclesData = [];
        State.cyclesQuotaNames = [];
      }
      State.isLoggingHistory = true;
      State.cyclesFetchFailed = true;
      renderCyclesTable();
    }
    return;
  }

  // For both-provider view, keep existing cycle-overview behavior
  let groupBy = 'five_hour';
  const url = `/api/cycle-overview?${providerParam()}&groupBy=${groupBy}&limit=200`;

  try {
    const res = await authFetch(url);
    if (!res.ok) throw new Error('Failed to fetch cycles');
    const data = await res.json();
    if (State.cyclesRequestSeq !== requestSeq) return;
    if (getCurrentProvider() !== requestProvider) return;
    if (requestAccountChanged(requestProvider, requestAccount)) return;
    if (State.cyclesRange !== requestRange) return;

    State.allCyclesData = data.cycles || [];
    State.cyclesQuotaNames = data.quotaNames || [];
    State.cyclesPage = 1;
    State.isLoggingHistory = false;
    renderCyclesTable();
  } catch (err) {
    reportDashboardError('fetchCycles', err);
  }
}

function bucketStartISO(iso, bucketMinutes) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return null;
  const bucketMs = Math.max(1, bucketMinutes) * 60 * 1000;
  return new Date(Math.floor(d.getTime() / bucketMs) * bucketMs).toISOString();
}

function aggregateCyclesByBucket(rows, bucketMinutes) {
  if (!Array.isArray(rows) || rows.length === 0 || bucketMinutes <= 1) return rows;

  const grouped = new Map();
  for (const row of rows) {
    const bucketISO = bucketStartISO(row.cycleStart, bucketMinutes);
    if (!bucketISO) continue;

    // Keep accounts separate when combining the all-accounts overview.
    const groupKey = `${row._account || ''}|${bucketISO}`;
    if (!grouped.has(groupKey)) {
      grouped.set(groupKey, {
        cycleId: row.cycleId,
        cycleStart: bucketISO,
        cycleEnd: row.cycleEnd || null,
        totalDelta: typeof row.totalDelta === 'number' ? row.totalDelta : 0,
        _account: row._account,
        crossQuotas: Array.isArray(row.crossQuotas)
          ? row.crossQuotas.map(cq => ({
              name: cq.name,
              value: cq.value,
              limit: cq.limit,
              percent: cq.percent,
              startPercent: cq.startPercent,
              delta: cq.delta,
            }))
          : [],
      });
      continue;
    }

    const agg = grouped.get(groupKey);
    if (agg.cycleEnd == null) {
      if (row.cycleEnd != null) {
        agg.cycleEnd = row.cycleEnd;
      }
    } else if (row.cycleEnd != null && new Date(row.cycleEnd).getTime() > new Date(agg.cycleEnd).getTime()) {
      agg.cycleEnd = row.cycleEnd;
    }

    if (typeof row.totalDelta === 'number') {
      agg.totalDelta += row.totalDelta;
    }

    const byName = new Map((agg.crossQuotas || []).map(cq => [cq.name, cq]));
    for (const cq of row.crossQuotas || []) {
      if (!byName.has(cq.name)) {
        byName.set(cq.name, {
          name: cq.name,
          value: cq.value,
          limit: cq.limit,
          percent: cq.percent,
          startPercent: cq.startPercent,
          delta: cq.delta,
        });
        continue;
      }
      const existing = byName.get(cq.name);
      if ((cq.percent ?? -1) > (existing.percent ?? -1)) {
        existing.value = cq.value;
        existing.limit = cq.limit;
        existing.percent = cq.percent;
      }
      if (typeof cq.delta === 'number') {
        existing.delta = (typeof existing.delta === 'number' ? existing.delta : 0) + cq.delta;
      }
      if (typeof cq.startPercent === 'number' && (typeof existing.startPercent !== 'number' || cq.startPercent < existing.startPercent)) {
        existing.startPercent = cq.startPercent;
      }
    }
    agg.crossQuotas = [...byName.values()];
  }

  return [...grouped.values()].sort((a, b) => new Date(b.cycleStart).getTime() - new Date(a.cycleStart).getTime());
}

export function windowQuotaSampleHTML(quota) {
  if (!quota) return '--';
  const percent = Number.isFinite(quota.percent) ? `${quota.percent.toFixed(1)}%` : '';
  if (quota.format === 'percent') return percent || '--';
  const amount = value => quota.format === 'currency'
    ? `$${Number(value).toFixed(2)}`
    : Number(value).toLocaleString(undefined, { maximumFractionDigits: 4 });
  if (!Number.isFinite(quota.value)) return percent || '--';
  if (!(quota.limit > 0)) return amount(quota.value);
  return `${amount(quota.value)} / ${amount(quota.limit)} <span class="delta">(${percent})</span>`;
}

export function renderCyclesTable() {
  const thead = document.getElementById('cycles-thead');
  const tbody = document.getElementById('cycles-tbody');
  const infoEl = document.getElementById('cycles-info');
  const paginationEl = document.getElementById('cycles-pagination');
  if (!thead || !tbody) return;

  const provider = getCurrentProvider();
  const windowProvider = provider === 'opencode' || provider === 'commandcode' || provider === 'alibaba';
  const quotaNames = State.cyclesQuotaNames;
  const usePercent = provider === 'anthropic' || provider === 'copilot' || provider === 'codex' || provider === 'antigravity' || provider === 'minimax' || provider === 'gemini' || provider === 'openrouter' || provider === 'cursor' || provider === 'grok' || provider === 'kimi' || provider === 'mistral' || provider === 'opencode' || provider === 'ollama' || provider === 'alibaba';
  const deltaUsesPercent = usePercent && provider !== 'minimax';
  const isLoggingHistory = State.isLoggingHistory === true;
  const showAccount = isAccountsOverviewMode(provider);
  const accountTh = showAccount ? '<th data-sort-key="account" role="button" tabindex="0">Account <span class="sort-arrow"></span></th>' : '';

  // Build dynamic header
  let headerHtml;
  if (isLoggingHistory) {
    // Logging history: simpler header with # and Time
    headerHtml = `
      <tr>
        ${accountTh}
        <th data-sort-key="id" role="button" tabindex="0"># <span class="sort-arrow"></span></th>
        <th data-sort-key="start" role="button" tabindex="0">Time <span class="sort-arrow"></span></th>`;
  } else {
    // Cycle-based: full header with Start, End, Duration, Total Δ
    headerHtml = `
      <tr>
        ${accountTh}
        <th data-sort-key="id" role="button" tabindex="0">Cycle <span class="sort-arrow"></span></th>
        <th data-sort-key="start" role="button" tabindex="0">Start <span class="sort-arrow"></span></th>
        <th data-sort-key="end" role="button" tabindex="0">End <span class="sort-arrow"></span></th>
        <th data-sort-key="duration" role="button" tabindex="0">Duration <span class="sort-arrow"></span></th>
        <th data-sort-key="totalDelta" role="button" tabindex="0">Total Δ${deltaUsesPercent ? ' %' : ''} <span class="sort-arrow"></span></th>`;
  }

  quotaNames.forEach(qn => {
    const displayName = escapeHTML(getQuotaDisplayName(qn, provider));
    const safeQuotaName = escapeHTML(qn);
    const suffix = usePercent && !windowProvider ? ' %' : '';
    headerHtml += `<th data-sort-key="cq_${safeQuotaName}" role="button" tabindex="0">${displayName}${suffix} <span class="sort-arrow"></span></th>`;
  });
  headerHtml += '</tr>';
  renderMarkup(thead, headerHtml);

  // Attach sort handlers to new headers and restore sort indicator
  thead.querySelectorAll('th[data-sort-key]').forEach(th => {
    th.addEventListener('click', () => handleTableSort('cycles', th, renderCyclesTable));
    th.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleTableSort('cycles', th, renderCyclesTable); } });
    if (State.cyclesSort.key === th.dataset.sortKey) {
      th.setAttribute('data-sort-dir', State.cyclesSort.dir);
    }
  });

  // Filter by time range
  const now = Date.now();
  const rangeMs = State.cyclesRange;
  const cutoff = now - rangeMs;

  let data = State.allCyclesData.filter(c =>
    new Date(c.cycleStart).getTime() >= cutoff || !c.cycleEnd
  );

  // Apply bucket aggregation (not for logging history - already point-in-time)
  const bucketMinutes = State.cyclesBucket || 1;
  if (!isLoggingHistory) {
    // Collapse duplicate active rows for cycle-based view
    const activeRows = data.filter(c => !c.cycleEnd);
    if (activeRows.length > 1) {
      const startTimes = activeRows.map(r => new Date(r.cycleStart).getTime()).filter(Number.isFinite);
      const earliestStart = startTimes.length ? Math.min(...startTimes) : Date.now();
      const collapsedByQuota = new Map();
      for (const row of activeRows) {
        for (const cq of (row.crossQuotas || [])) {
          const existing = collapsedByQuota.get(cq.name);
          if (!existing || (cq.percent ?? -1) > (existing.percent ?? -1)) {
            collapsedByQuota.set(cq.name, { ...cq });
          }
        }
      }
      const collapsedActive = {
        cycleId: 'active',
        cycleStart: new Date(earliestStart).toISOString(),
        cycleEnd: null,
        totalDelta: activeRows.reduce((sum, r) => sum + (typeof r.totalDelta === 'number' ? r.totalDelta : 0), 0),
        crossQuotas: [...collapsedByQuota.values()],
      };
      data = [collapsedActive, ...data.filter(c => c.cycleEnd)];
    }
    data = aggregateCyclesByBucket(data, bucketMinutes);
  } else if (bucketMinutes > 1) {
    // For logging history with bucket > 1, aggregate snapshots into time buckets
    data = aggregateCyclesByBucket(data, bucketMinutes);
  }

  // Sort
  if (State.cyclesSort.key) {
    const { key, dir } = State.cyclesSort;
    data.sort((a, b) => {
      let va, vb;
      if (key === 'id') { va = a.cycleId; vb = b.cycleId; }
      else if (key === 'start') { va = a.cycleStart; vb = b.cycleStart; }
      else if (key === 'end') { va = a.cycleEnd || ''; vb = b.cycleEnd || ''; }
      else if (key === 'duration') {
        va = a.cycleEnd ? new Date(a.cycleEnd) - new Date(a.cycleStart) : 0;
        vb = b.cycleEnd ? new Date(b.cycleEnd) - new Date(b.cycleStart) : 0;
      }
      else if (key === 'totalDelta') { va = a.totalDelta; vb = b.totalDelta; }
      else if (key === 'account') { va = a._account || ''; vb = b._account || ''; }
      else if (key.startsWith('cq_')) {
        const qn = key.slice(3);
        va = getCrossQuotaPercent(a, qn);
        vb = getCrossQuotaPercent(b, qn);
      }
      else { va = 0; vb = 0; }
      if (va < vb) return dir === 'asc' ? -1 : 1;
      if (va > vb) return dir === 'asc' ? 1 : -1;
      return 0;
    });
  }

  // Pagination
  const pageSize = State.cyclesPageSize || 10;
  const totalRows = data.length;
  const totalPages = pageSize > 0 ? Math.ceil(totalRows / pageSize) : 1;
  if (State.cyclesPage > totalPages) State.cyclesPage = totalPages || 1;
  const page = State.cyclesPage;
  const startIdx = pageSize > 0 ? (page - 1) * pageSize : 0;
  const pageData = pageSize > 0 ? data.slice(startIdx, startIdx + pageSize) : data;

  // Format value with rate: "45.2% [⚡5.2%/hr]"
  const fmtCyclesWithRate = (val, durationHrs, suffix) => {
    if (typeof val !== 'number') return '--';
    const valStr = val.toFixed(1) + suffix;
    if (durationHrs > 0) {
      const rate = val / durationHrs;
      return `${valStr} <span class="rate-indicator">[⚡${rate.toFixed(1)}${suffix}/hr]</span>`;
    }
    return valStr;
  };

  const colCount = (showAccount ? 1 : 0) + (isLoggingHistory ? (2 + quotaNames.length) : (5 + quotaNames.length));

  if (pageData.length === 0) {
    const emptyMsg = isLoggingHistory
      ? (State.cyclesFetchFailed ? 'Could not load logging history. Retrying on the next refresh.' : provider === 'cursor' ? 'No Cursor usage samples in this range.' : 'No logging data in this range.')
      : (provider === 'cursor' ? 'No Cursor billing-cycle samples in this range.' : 'No polling data in this range.');
    renderMarkup(tbody, `<tr><td colspan="${colCount}" class="empty-state">${escapeHTML(emptyMsg)}</td></tr>`);
  } else {
    renderMarkup(tbody, pageData.map(row => {
      const start = row.cycleStart || null;
      const end = row.cycleEnd || null;
      const startDate = start ? new Date(start) : null;
      const endDate = end ? new Date(end) : null;
      const suffix = deltaUsesPercent ? '%' : '';

      const accountTd = showAccount ? `<td>${escapeHTML(row._account || '')}</td>` : '';
      let html;
      if (isLoggingHistory) {
        // Logging history: simpler row with # and Time
        html = `<tr>
          ${accountTd}
          <td>${escapeHTML(row.cycleId)}</td>
          <td>${start ? formatDateTime(start) : '--'}</td>`;
      } else {
        // Cycle view: full row with Start, End, Duration, Total Δ
        // Calculate duration: for buckets > 1, use bucket window; otherwise use actual span
        let durationHrs, duration;
        if (bucketMinutes > 1) {
          durationHrs = bucketMinutes / 60;
          duration = bucketMinutes >= 60 ? `${bucketMinutes / 60}h` : `${bucketMinutes}m`;
        } else {
          const durationMs = (startDate && endDate) ? endDate - startDate : 0;
          durationHrs = durationMs / 3600000;
          duration = durationMs > 0 ? formatDuration(Math.floor(durationMs / 1000)) : '--';
        }

        // An active cycle shows its badge in Cycle only; End has no date yet.
        const isActive = !end || row.cycleId === -1 || row.cycleId === 'active';
        let cycleLabel;
        if (bucketMinutes > 1) {
          cycleLabel = start ? formatDateTime(start) : '--';
        } else if (isActive) {
          cycleLabel = '<span class="badge">Active</span>';
        } else {
          cycleLabel = escapeHTML(row.cycleId);
        }

        html = `<tr>
          ${accountTd}
          <td>${cycleLabel}</td>
          <td>${start ? formatDateTime(start) : '--'}</td>
          <td>${end && !isActive ? formatDateTime(end) : '--'}</td>
          <td>${escapeHTML(duration)}</td>
          <td>${fmtCyclesWithRate(row.totalDelta, durationHrs, suffix)}</td>`;
      }

      quotaNames.forEach(qn => {
        const pct = getCrossQuotaPercent(row, qn);
        const delta = getCrossQuotaDelta(row, qn);
        const cls = getThresholdClass(pct);
        let cellVal = '--';
        if (pct >= 0) {
          if (windowProvider) {
            const quota = getCrossQuotaValue(row, qn);
            const reset = quota?.resetsAt ? ` title="Resets ${escapeHTML(formatDateTime(quota.resetsAt))}"` : '';
            cellVal = `<span${reset}>${windowQuotaSampleHTML(quota)}</span>`;
          } else if (provider === 'minimax') {
            const cq = getCrossQuotaValue(row, qn);
            const used = Number(cq?.value || 0);
            const limit = Number(cq?.limit || 0);
            const percentText = `${pct.toFixed(1)}%`;
            const deltaText = delta == null ? '' : ` <span class="delta">(${delta >= 0 ? '+' : ''}${delta.toFixed(1)}%)</span>`;
            cellVal = limit > 0
              ? `${formatNumber(used)} / ${formatNumber(limit)} <span class="delta">(${percentText})</span>${deltaText}`
              : `${formatNumber(used)} <span class="delta">(${percentText})</span>${deltaText}`;
          } else if (isBalanceProvider(provider)) {
            const cq = getCrossQuotaValue(row, qn);
            cellVal = cq ? escapeHTML(formatBalanceAmount(cq.value, State.balanceCurrency)) : '--';
          } else if (usePercent) {
            cellVal = fmtPctWithDelta(pct, delta);
          } else {
            const cq = getCrossQuotaValue(row, qn);
            cellVal = cq ? formatNumber(cq.value) : pct.toFixed(1) + '%';
          }
        }
        html += `<td class="${cls}">${cellVal}</td>`;
      });

      html += '</tr>';
      return html;
    }).join(''));
  }

  // Info
  if (infoEl) {
    const showStart = totalRows > 0 ? startIdx + 1 : 0;
    const showEnd = pageSize > 0 ? Math.min(startIdx + pageSize, totalRows) : totalRows;
    infoEl.textContent = totalRows > 0 ? `Showing ${showStart}-${showEnd} of ${totalRows}` : '';
  }

  // Pagination buttons
  if (paginationEl) {
    renderMarkup(paginationEl, renderPagination('cycles', page, totalPages));
  }
}
