import { alibabaAccountParam, codexAccountParam, minimaxAccountParam, providerParam } from '../accounts/params.js';
import { authFetch } from '../api/http.js';
import { overviewAccounts } from '../charts/accounts.js';
import { requestAccountChanged, requestAccountFor } from '../charts/status.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { formatDuration, formatNumber } from '../format.js';
import { formatBalanceAmount, isBalanceProvider } from '../providers/balance.js';
import { isCodexFreePlan } from '../quotas/codex.js';
import { getQuotaDisplayName, renewalCategories } from '../quotas/overview.js';
import { State, getCurrentProvider, isAccountsOverviewMode, shouldShowOverviewTable } from '../state.js';
import { handleTableSort } from './actions.js';
import { renderPagination } from './pagination.js';
import { formatDateTime } from '../time/format.js';

// ── Cycle Overview ──

function getOverviewCategories() {
  const provider = getCurrentProvider();
  if (provider === 'both') {
    // Merge all categories
    return [
      ...(renewalCategories.anthropic || []),
      ...(renewalCategories.synthetic || []),
      ...(renewalCategories.zai || []),
      ...(renewalCategories.copilot || []),
      ...renewalCategories.codex || [],
      ...(renewalCategories.antigravity || []),
      ...(renewalCategories.minimax || []),
      ...(renewalCategories.openrouter || []),
      ...(renewalCategories.gemini || []),
      ...(renewalCategories.cursor || [])
    ];
  }
  if (provider === 'codex') {
    const codexCategories = renewalCategories.codex || [];
    const visible = new Set((State.codexQuotaNames || []).filter(Boolean));
    if (visible.size > 0) {
      return codexCategories.filter(cat => visible.has(cat.groupBy));
    }
    if (isCodexFreePlan(State.codexPlanType)) {
      return codexCategories.filter(cat => cat.groupBy !== 'five_hour');
    }
    return codexCategories;
  }
  return renewalCategories[provider] || [];
}

export async function setupOverviewControls() {
  const pillsContainer = document.getElementById('overview-period-pills');
  if (!pillsContainer) return;

  const categories = getOverviewCategories();
  if (categories.length === 0) {
    renderMarkup(pillsContainer, '<span class="filter-label">No categories available</span>');
    State.overviewGroupBy = null;
    return;
  }

  const hasCurrent = categories.some(cat => cat.groupBy === State.overviewGroupBy);
  if (!hasCurrent) {
    State.overviewGroupBy = categories[0].groupBy;
  }

  renderMarkup(pillsContainer, categories.map((cat) =>
    `<button class="filter-pill ${cat.groupBy === State.overviewGroupBy ? 'active' : ''}" data-group-by="${escapeHTML(cat.groupBy)}">${escapeHTML(cat.label)}</button>`
  ).join(''));

  // Click handler for pills
  pillsContainer.onclick = (e) => {
    const pill = e.target.closest('.filter-pill');
    if (!pill) return;
    pillsContainer.querySelectorAll('.filter-pill').forEach(p => p.classList.remove('active'));
    pill.classList.add('active');
    State.overviewGroupBy = pill.dataset.groupBy;
    State.overviewPage = 1;
    fetchCycleOverview();
  };

  // Page size
  const pageSizeEl = document.getElementById('overview-page-size');
  if (pageSizeEl) {
    pageSizeEl.onchange = () => {
      State.overviewPageSize = parseInt(pageSizeEl.value, 10);
      State.overviewPage = 1;
      renderOverviewTable();
    };
  }
}

export function syncCodexOverviewControls() {
  if (getCurrentProvider() !== 'codex') return;
  setupOverviewControls().then(() => {
    const section = document.querySelector('.cycle-overview-section');
    if (section && !section.hidden) {
      fetchCycleOverview();
    }
  });
}

// Truncate label for pill buttons

export async function fetchCycleOverview() {
  if (!shouldShowOverviewTable()) return;
  const provider = getCurrentProvider();
  const requestProvider = provider;
  const requestAccount = requestAccountFor(requestProvider);
  const categories = getOverviewCategories();
  if (categories.length === 0) return;
  if (!categories.some(cat => cat.groupBy === State.overviewGroupBy)) {
    State.overviewGroupBy = categories[0].groupBy;
  }
  if (!State.overviewGroupBy) return;
  const requestGroupBy = State.overviewGroupBy;
  const requestSeq = (State.overviewRequestSeq || 0) + 1;
  State.overviewRequestSeq = requestSeq;

  // All-accounts overview: merge each account's cycle overview, tagged by account.
  if (isAccountsOverviewMode(provider)) {
    const accounts = overviewAccounts(provider);
    const results = await Promise.all(accounts.map(async (acc) => {
      const url = `/api/cycle-overview?provider=${provider}&groupBy=${requestGroupBy}&limit=50&account=${encodeURIComponent(acc.id)}`;
      try {
        const r = await authFetch(url);
        if (!r.ok) return { acc, cycles: [], quotaNames: [] };
        const d = await r.json();
        return { acc, cycles: d.cycles || [], quotaNames: d.quotaNames || [] };
      } catch (e) {
        return { acc, cycles: [], quotaNames: [] };
      }
    }));
    if (State.overviewRequestSeq !== requestSeq) return;
    if (getCurrentProvider() !== requestProvider) return;
    if (!isAccountsOverviewMode(provider)) return;
    if (State.overviewGroupBy !== requestGroupBy) return;
    const qn = new Set();
    const merged = [];
    results.forEach(({ acc, cycles, quotaNames }) => {
      quotaNames.forEach(n => qn.add(n));
      cycles.forEach(c => merged.push({ ...c, _account: acc.name }));
    });
    merged.sort((a, b) => new Date(b.cycleStart).getTime() - new Date(a.cycleStart).getTime());
    State.allOverviewData = merged;
    State.overviewQuotaNames = [...qn];
    renderOverviewTable();
    return;
  }

  let url;
  if (provider === 'both') {
    // Determine which provider this groupBy belongs to
    let effectiveProvider = 'synthetic';
    for (const [prov, cats] of Object.entries(renewalCategories)) {
      if (cats.some(c => c.groupBy === requestGroupBy)) {
        effectiveProvider = prov;
        break;
      }
    }
    const accountParam = effectiveProvider === 'codex' ? codexAccountParam() : effectiveProvider === 'minimax' ? minimaxAccountParam() : effectiveProvider === 'alibaba' ? alibabaAccountParam() : '';
    url = `/api/cycle-overview?provider=${effectiveProvider}&groupBy=${requestGroupBy}&limit=50${accountParam}`;
  } else {
    url = `/api/cycle-overview?${providerParam()}&groupBy=${requestGroupBy}&limit=50`;
  }

  try {
    const res = await authFetch(url);
    if (!res.ok) return;
    const data = await res.json();
    if (State.overviewRequestSeq !== requestSeq) return;
    if (getCurrentProvider() !== requestProvider) return;
    if (requestAccountChanged(requestProvider, requestAccount)) return;
    if (State.overviewGroupBy !== requestGroupBy) return;

    State.allOverviewData = data.cycles || [];
    State.overviewQuotaNames = data.quotaNames || [];
    if (isBalanceProvider(requestProvider)) State.balanceCurrency = data.currency || '';
    renderOverviewTable();
  } catch (e) {
    reportDashboardError('fetchCycleOverview', e);
  }
}

export function renderOverviewTable() {
  const thead = document.getElementById('overview-thead');
  const tbody = document.getElementById('overview-tbody');
  const info = document.getElementById('overview-info');
  const pagination = document.getElementById('overview-pagination');
  if (!thead || !tbody) return;

  const quotaNames = State.overviewQuotaNames;
  const overviewProv = getOverviewProvider();
  const usePercent = overviewProv === 'anthropic' || overviewProv === 'codex' || overviewProv === 'antigravity' || overviewProv === 'minimax' || overviewProv === 'gemini' || overviewProv === 'openrouter' || overviewProv === 'cursor' || overviewProv === 'grok' || overviewProv === 'kimi' || overviewProv === 'mistral' || overviewProv === 'opencode' || overviewProv === 'ollama' || overviewProv === 'muse' || overviewProv === 'commandcode' || overviewProv === 'alibaba';
  const deltaUsesPercent = usePercent && overviewProv !== 'minimax';
  const windowProvider = overviewProv === 'opencode' || overviewProv === 'commandcode' || overviewProv === 'alibaba';
  const showDurationDelta = overviewProv !== 'minimax' && !windowProvider;
  const showAccount = isAccountsOverviewMode(getCurrentProvider());
  const accountTh = showAccount ? '<th data-sort-key="account" role="button" tabindex="0">Account <span class="sort-arrow"></span></th>' : '';

  // Build dynamic header
  let headerHtml = `
    <tr>
      ${accountTh}
      <th data-sort-key="id" role="button" tabindex="0">Cycle <span class="sort-arrow"></span></th>
      <th data-sort-key="start" role="button" tabindex="0">Start <span class="sort-arrow"></span></th>
      <th data-sort-key="end" role="button" tabindex="0">End <span class="sort-arrow"></span></th>`;
  if (windowProvider) {
    headerHtml += '<th data-sort-key="reset" role="button" tabindex="0">Reset <span class="sort-arrow"></span></th>';
  }
  if (showDurationDelta) {
    headerHtml += `
      <th data-sort-key="duration" role="button" tabindex="0">Duration <span class="sort-arrow"></span></th>
      <th data-sort-key="totalDelta" role="button" tabindex="0">Total Delta${deltaUsesPercent ? ' %' : ''} <span class="sort-arrow"></span></th>`;
  }

  quotaNames.forEach(qn => {
    const isPrimary = qn === State.overviewGroupBy;
    const displayName = escapeHTML(getQuotaDisplayName(qn, overviewProv));
    const safeQuotaName = escapeHTML(qn);
    const suffix = usePercent ? ' %' : '';
    const maxIndicator = isPrimary ? (windowProvider ? ' Peak' : ' Max') : (windowProvider ? ' at peak' : '');
    headerHtml += `<th data-sort-key="cq_${safeQuotaName}" role="button" tabindex="0" ${isPrimary ? 'class="overview-primary-col"' : ''}>${displayName}${maxIndicator}${suffix} <span class="sort-arrow"></span></th>`;
  });
  headerHtml += '</tr>';
  renderMarkup(thead, headerHtml);

  // Attach sort handlers to new headers and restore sort indicator
  thead.querySelectorAll('th[data-sort-key]').forEach(th => {
    th.addEventListener('click', () => handleTableSort('overview', th, renderOverviewTable));
    th.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleTableSort('overview', th, renderOverviewTable); } });
    // Restore sort indicator if this column is currently sorted
    if (State.overviewSort.key === th.dataset.sortKey) {
      th.setAttribute('data-sort-dir', State.overviewSort.dir);
    }
  });

  let data = [...State.allOverviewData];

  // Sort
  if (State.overviewSort.key) {
    const { key, dir } = State.overviewSort;
    data.sort((a, b) => {
      let va, vb;
      if (key === 'id') { va = a.cycleId; vb = b.cycleId; }
      else if (key === 'start') { va = a.cycleStart; vb = b.cycleStart; }
      else if (key === 'end') { va = a.cycleEnd || ''; vb = b.cycleEnd || ''; }
      else if (key === 'reset') { va = a.resetsAt || ''; vb = b.resetsAt || ''; }
      else if (key === 'duration') {
        va = a.cycleEnd ? new Date(a.cycleEnd) - new Date(a.cycleStart) : 0;
        vb = b.cycleEnd ? new Date(b.cycleEnd) - new Date(b.cycleStart) : 0;
      }
      else if (key === 'totalDelta') { va = a.totalDelta; vb = b.totalDelta; }
      else if (key === 'account') { va = a._account || ''; vb = b._account || ''; }
      else if (key.startsWith('cq_')) {
        const qn = key.slice(3);
        va = windowProvider && qn === State.overviewGroupBy ? a.peakValue : getCrossQuotaPercent(a, qn);
        vb = windowProvider && qn === State.overviewGroupBy ? b.peakValue : getCrossQuotaPercent(b, qn);
      }
      else { va = 0; vb = 0; }
      if (va < vb) return dir === 'asc' ? -1 : 1;
      if (va > vb) return dir === 'asc' ? 1 : -1;
      return 0;
    });
  }

  // Pagination
  const pageSize = State.overviewPageSize || 10;
  const totalRows = data.length;
  const totalPages = pageSize > 0 ? Math.ceil(totalRows / pageSize) : 1;
  if (State.overviewPage > totalPages) State.overviewPage = totalPages || 1;
  const page = State.overviewPage;
  const startIdx = pageSize > 0 ? (page - 1) * pageSize : 0;
  const pageData = pageSize > 0 ? data.slice(startIdx, startIdx + pageSize) : data;

  // Format value with rate: "45.2% [⚡5.2%/hr]"
  const fmtOverviewWithRate = (val, durationHrs, suffix) => {
    if (typeof val !== 'number') return '--';
    const valStr = val.toFixed(1) + suffix;
    if (durationHrs > 0) {
      const rate = val / durationHrs;
      return `${valStr} <span class="rate-indicator">[⚡${rate.toFixed(1)}${suffix}/hr]</span>`;
    }
    return valStr;
  };

  if (pageData.length === 0) {
    const colCount = (showAccount ? 1 : 0) + (showDurationDelta ? 5 : 3) + (windowProvider ? 1 : 0) + quotaNames.length;
    const emptyMsg = overviewProv === 'cursor'
      ? 'No completed monthly billing cycles found for this quota yet.'
      : 'No completed cycles found for this period.';
    renderMarkup(tbody, `<tr><td colspan="${colCount}" class="empty-state">${escapeHTML(emptyMsg)}</td></tr>`);
  } else {
    renderMarkup(tbody, pageData.map(row => {
      const start = row.cycleStart || null;
      const end = row.cycleEnd || null;
      const startDate = start ? new Date(start) : null;
      const endDate = end ? new Date(end) : null;
      const durationMs = (startDate && endDate) ? endDate - startDate : 0;
      const durationHrs = durationMs / 3600000;
      const duration = durationMs > 0 ? formatDuration(Math.floor(durationMs / 1000)) : '--';
      const suffix = deltaUsesPercent ? '%' : '';

      // An active cycle shows its badge in Cycle only; End has no date yet.
      const isActive = !end || row.cycleId === -1 || row.cycleId === 'active';
      const cycleLabel = isActive ? '<span class="badge">Active</span>' : escapeHTML(row.cycleId);
      const endLabel = end && !isActive ? formatDateTime(end) : '--';
      const accountTd = showAccount ? `<td>${escapeHTML(row._account || '')}</td>` : '';

      let html = `<tr>
        ${accountTd}
        <td>${cycleLabel}</td>
        <td>${start ? formatDateTime(start) : '--'}</td>
        <td>${endLabel}</td>`;
      if (windowProvider) {
        html += `<td>${row.resetsAt ? formatDateTime(row.resetsAt) : '--'}</td>`;
      }
      if (showDurationDelta) {
        html += `
        <td>${escapeHTML(duration)}</td>
        <td>${isBalanceProvider(overviewProv) ? escapeHTML(formatBalanceAmount(row.totalDelta, State.balanceCurrency)) : fmtOverviewWithRate(row.totalDelta, durationHrs, suffix)}</td>`;
      }

      quotaNames.forEach(qn => {
        const isPrimary = qn === State.overviewGroupBy;
        const pct = windowProvider && isPrimary && Number.isFinite(row.peakValue)
          ? row.peakValue : getCrossQuotaPercent(row, qn);
        const delta = getCrossQuotaDelta(row, qn);
        const cls = getThresholdClass(pct);
        let cellVal = '--';
        if (pct >= 0) {
          if (windowProvider) {
            cellVal = `${pct.toFixed(1)}%`;
          } else if (overviewProv === 'minimax' || overviewProv === 'gemini') {
            const cq = getCrossQuotaValue(row, qn);
            const used = Number(cq?.value || 0);
            const limit = Number(cq?.limit || 0);
            const percentText = `${pct.toFixed(1)}%`;
            const deltaText = delta == null ? '' : ` <span class="delta">(${delta >= 0 ? '+' : ''}${delta.toFixed(1)}%)</span>`;
            cellVal = limit > 0
              ? `${formatNumber(used)} / ${formatNumber(limit)} <span class="delta">(${percentText})</span>${deltaText}`
              : `${formatNumber(used)} <span class="delta">(${percentText})</span>${deltaText}`;
          } else if (usePercent) {
            cellVal = fmtPctWithDelta(pct, delta);
          } else {
            const cq = getCrossQuotaValue(row, qn);
            cellVal = cq ? formatNumber(cq.value) : pct.toFixed(1) + '%';
          }
        }
        html += `<td class="${cls}${isPrimary ? ' overview-primary-val' : ''}">${cellVal}</td>`;
      });

      html += '</tr>';
      return html;
    }).join(''));
  }

  // Info
  if (info) {
    const showStart = totalRows > 0 ? startIdx + 1 : 0;
    const showEnd = pageSize > 0 ? Math.min(startIdx + pageSize, totalRows) : totalRows;
    info.textContent = totalRows > 0 ? `Showing ${showStart}-${showEnd} of ${totalRows}` : '';
  }

  // Pagination buttons
  if (pagination) {
    renderMarkup(pagination, renderPagination('overview', page, totalPages));
  }
}

export function getCrossQuotaPercent(row, quotaName) {
  if (!row.crossQuotas || row.crossQuotas.length === 0) return -1;
  const entry = row.crossQuotas.find(cq => cq.name === quotaName);
  return entry ? entry.percent : -1;
}

export function getCrossQuotaDelta(row, quotaName) {
  if (!row.crossQuotas || row.crossQuotas.length === 0) return null;
  const entry = row.crossQuotas.find(cq => cq.name === quotaName);
  return entry ? entry.delta : null;
}

export function getCrossQuotaValue(row, quotaName) {
  if (!row.crossQuotas || row.crossQuotas.length === 0) return null;
  return row.crossQuotas.find(cq => cq.name === quotaName) || null;
}

// Format value with delta inline: "24.0% (+12.3%)"
export function fmtPctWithDelta(pct, delta) {
  if (pct == null || pct < 0) return '--';
  const pctStr = pct.toFixed(1) + '%';
  if (delta == null) return pctStr;
  const deltaStr = delta >= 0 ? `+${delta.toFixed(1)}%` : `${delta.toFixed(1)}%`;
  return `${pctStr} <span class="delta">(${deltaStr})</span>`;
}

function getOverviewProvider() {
  const gb = State.overviewGroupBy;
  if (!gb) return getCurrentProvider();
  for (const [prov, cats] of Object.entries(renewalCategories)) {
    if (cats.some(c => c.groupBy === gb)) return prov;
  }
  return getCurrentProvider();
}

export function getThresholdClass(pct) {
  if (pct < 0) return '';
  if (pct >= 95) return 'threshold-critical';
  if (pct >= 80) return 'threshold-danger';
  if (pct >= 50) return 'threshold-warning';
  return 'threshold-healthy';
}
