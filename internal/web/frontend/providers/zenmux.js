import { API_BASE, authFetch } from '../api/http.js';
import { processDataWithGaps } from '../charts/options.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { formatDuration } from '../format.js';
import { getQuotaStatus } from '../quotas/status.js';
import { State } from '../state.js';
import { formatDateTime, formatResetTime } from '../time/format.js';

// Zenmux publishes rolling utilization and monthly caps, but no monthly usage.
export function zenmuxCardsHTML(quotas) {
  if (!Array.isArray(quotas) || quotas.length === 0) return '<p class="insight-text">No Zenmux data available yet.</p>';
  return quotas.map(q => {
    const hasPercent = typeof q.utilization === 'number' && Number.isFinite(q.utilization);
    const shown = hasPercent && typeof q.cardPercent === 'number' ? q.cardPercent : q.utilization;
    const pct = hasPercent ? shown.toFixed(1) + '% ' + (q.cardLabel || 'Used') : 'Usage unavailable';
    const value = v => typeof v === 'number' && Number.isFinite(v) ? v.toLocaleString('en-US', { maximumFractionDigits: 4 }) : 'Unknown';
    const usd = v => typeof v === 'number' && Number.isFinite(v) ? v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 4 }) : 'Unknown';
    const fraction = q.name === 'monthly' ? 'Limit: ' + value(q.limit) + ' flows' : value(q.used) + ' / ' + value(q.limit) + ' flows';
    const barPercent = Math.max(0, Math.min(shown, 100));
    const bar = hasPercent ? `<div class="progress-wrapper"><div class="progress-bar" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${barPercent}"><div class="progress-fill" data-status="${getQuotaStatus(q.utilization)}" style="width:${barPercent}%"></div></div></div>` : '';
    const seconds = q.resetsAt ? Math.floor((new Date(q.resetsAt).getTime() - Date.now()) / 1000) : 0;
    const reset = seconds > 0 ? `<span class="reset-time" data-reset-at="${escapeHTML(q.resetsAt)}">${escapeHTML(formatResetTime(q.resetsAt))}</span>` : '';
    const countdown = seconds > 0 ? `<span class="countdown zenmux-countdown" data-reset-at="${escapeHTML(q.resetsAt)}">${escapeHTML(formatDuration(seconds))}</span>` : '';
    const details = [];
    if (q.remaining != null) details.push(value(q.remaining) + ' flows remaining');
    if (q.usedValueUsd != null) details.push('Used value: $' + usd(q.usedValueUsd));
    if (q.name === 'five_hour' && q.remainingResets != null) details.push('Early resets remaining: ' + value(q.remainingResets));
    if (q.maxValueUsd != null) details.push('Limit value: $' + usd(q.maxValueUsd));
    if (typeof q.ratePerHour === 'number' && Number.isFinite(q.ratePerHour)) {
      details.push('~' + Number(q.ratePerHour.toPrecision(2)) + '%/h' + (q.exhaustHours > 0 ? ' | ~' + Number(q.exhaustHours.toPrecision(2)) + 'h to 100%' : ''));
    }
    return `<article class="quota-card" data-quota="${escapeHTML(q.name)}"><header class="card-header"><h2 class="quota-title">${escapeHTML(q.displayName || q.name)}</h2>${countdown}</header><div class="progress-stats"><span class="usage-percent">${escapeHTML(pct)}</span><span class="usage-fraction">${escapeHTML(fraction)}</span></div>${bar}<footer class="card-footer"><span>${escapeHTML(details.join(' | '))}</span>${reset}</footer></article>`;
  }).join('');
}

export function renderZenmuxCards(data, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;
  renderMarkup(container, zenmuxCardsHTML(data.quotas));
  const info = document.getElementById('zenmux-plan-info');
  if (info) {
    const parts = [];
    if (data.plan && data.plan.tier) parts.push('Plan: ' + data.plan.tier);
    if (data.plan && data.plan.expires_at) parts.push('Subscription expires: ' + formatDateTime(data.plan.expires_at));
    if (data.accountStatus) parts.push('Account: ' + data.accountStatus);
    info.textContent = parts.join(' | ');
  }
}

// Account analytics rows are model/time aggregates, never individual requests.
export function zenmuxUsageNumber(value) {
  if (value == null) return 'Unknown';
  const parts = String(value).split('.');
  parts[0] = parts[0].replace(/\B(?=(\d{3})+(?!\d))/g, ',');
  return parts.join('.');
}
export function zenmuxUsageBucketLabel(value) {
  const s = String(value || '');
  if (s.length < 8) return s;
  return `${s.slice(0,4)}-${s.slice(4,6)}-${s.slice(6,8)}${s.length >= 10 ? ' ' + s.slice(8,10) + ':' + (s.length >= 12 ? s.slice(10,12) : '00') : ''}`;
}
// Decimal metrics can exceed Number's exact integer range.
function zenmuxDecimalParts(value) {
  const parts = value.split('.');
  return { digits: BigInt(parts.join('')), scale: (parts[1] || '').length };
}
function zenmuxDecimalString(digits, scale) {
  const text = digits.toString().padStart(scale + 1, '0');
  if (!scale) return text;
  const fraction = text.slice(-scale).replace(/0+$/, '');
  return text.slice(0, -scale) + (fraction ? '.' + fraction : '');
}
function zenmuxDecimalAdd(a, b) {
  if (a == null || b == null) return null;
  const left = zenmuxDecimalParts(a), right = zenmuxDecimalParts(b);
  const scale = Math.max(left.scale, right.scale);
  return zenmuxDecimalString(left.digits * 10n ** BigInt(scale - left.scale) + right.digits * 10n ** BigInt(scale - right.scale), scale);
}
function zenmuxDecimalCompare(a, b) {
  if (a == null || b == null) return a == null ? (b == null ? 0 : -1) : 1;
  const left = zenmuxDecimalParts(a), right = zenmuxDecimalParts(b);
  const scale = Math.max(left.scale, right.scale);
  const x = left.digits * 10n ** BigInt(scale - left.scale);
  const y = right.digits * 10n ** BigInt(scale - right.scale);
  return x < y ? -1 : x > y ? 1 : 0;
}
export function zenmuxGroupUsage(rows) {
  const models = new Map();
  rows.forEach(row => {
    if (!models.has(row.modelSlug)) {
      models.set(row.modelSlug, {modelSlug: row.modelSlug, requestCounts: row.requestCounts, tokens: row.tokens});
    } else {
      const model = models.get(row.modelSlug);
      model.requestCounts = zenmuxDecimalAdd(model.requestCounts, row.requestCounts);
      model.tokens = zenmuxDecimalAdd(model.tokens, row.tokens);
    }
  });
  return [...models.values()].sort((a,b) => zenmuxDecimalCompare(b.requestCounts, a.requestCounts) || zenmuxDecimalCompare(b.tokens, a.tokens) || a.modelSlug.localeCompare(b.modelSlug));
}
export function zenmuxUsageRowsHTML(rows, view = 'interval') {
  if (!rows.length) return '<p class="insight-text">No model usage was returned for this period and billing filter.</p>';
  const interval = view === 'interval';
  const body = rows.map(row => `<tr>${interval ? `<td>${escapeHTML(zenmuxUsageBucketLabel(row.bizTime))}</td>` : ''}<td>${escapeHTML(row.modelSlug)}</td><td>${escapeHTML(zenmuxUsageNumber(row.requestCounts))}</td><td>${escapeHTML(zenmuxUsageNumber(row.tokens))}</td></tr>`).join('');
  return `<div class="table-wrapper"><table class="data-table"><thead><tr>${interval ? '<th>Time bucket</th>' : ''}<th>Model</th><th>Requests</th><th>Tokens</th></tr></thead><tbody>${body}</tbody></table></div>`;
}
export function zenmuxFractionPercent(value) {
  if (value == null || zenmuxDecimalCompare(value, '1') > 0) return 'Unknown';
  const decimal = zenmuxDecimalParts(value);
  return zenmuxDecimalString(decimal.digits * 100n, decimal.scale) + '%';
}
export function zenmuxEndpointRowsHTML(rows, data = {}) {
  if (!rows.length) return '<p class="insight-text">No endpoint details were returned.</p>';
  const success = data.uptime == null ? '' : `<span>Success rate: ${escapeHTML(zenmuxFractionPercent(data.uptime))}</span>`;
  const body = rows.map(row => {
    const labels = (row.endpointSlug === data.mainEndpointSlug ? ' <span>Main</span>' : '') + (row.endpointSlug === data.fastestEndpointSlug ? ' <span>Fastest</span>' : '');
    return `<tr><td>${escapeHTML(row.endpointSlug)}${labels}</td><td>${escapeHTML(zenmuxUsageNumber(row.requestCounts))}</td><td>${escapeHTML(zenmuxFractionPercent(row.requestRatio))}</td><td>${escapeHTML(zenmuxUsageNumber(row.tokens))}</td><td>${escapeHTML(zenmuxUsageNumber(row.medianLatency))}</td><td>${escapeHTML(zenmuxUsageNumber(row.medianThroughput))}</td></tr>`;
  }).join('');
  return `${success}<div class="table-wrapper"><table class="data-table"><thead><tr><th>Endpoint</th><th>Requests</th><th>Request share</th><th>Tokens</th><th>Median latency (ms)</th><th>Median throughput (tokens/s)</th></tr></thead><tbody>${body}</tbody></table></div>`;
}

export function setupZenmuxUsage() {
  const form = document.getElementById('zenmux-usage-form');
  if (!form) return;
  const dimension = document.getElementById('zenmux-usage-dimension');
  const month = document.getElementById('zenmux-usage-month');
  const day = document.getElementById('zenmux-usage-day');
  const hour = document.getElementById('zenmux-usage-hour');
  const billing = document.getElementById('zenmux-usage-billing');
  const status = document.getElementById('zenmux-usage-status');
  const staleDot = document.getElementById('zenmux-usage-stale-dot');
  const results = document.getElementById('zenmux-usage-results');
  const endpoints = document.getElementById('zenmux-endpoint-results');
  // markStale keeps the rendered rows honest after a failed refresh: the dot
  // and its tooltip say the numbers are old without adding another text line.
  const markStale = reason => {
    if (!staleDot) return;
    staleDot.classList.add('stale');
    staleDot.setAttribute('title', reason);
    staleDot.setAttribute('aria-label', reason);
  };
  const clearStale = () => {
    if (!staleDot) return;
    staleDot.classList.remove('stale');
    staleDot.removeAttribute('title');
    staleDot.removeAttribute('aria-label');
  };
  const now = new Date();
  const localDay = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
  month.value = localDay.slice(0,7); day.value = localDay; hour.value = now.toISOString().slice(0,13) + ':00';
  dimension.addEventListener('change', () => {
    document.getElementById('zenmux-usage-month-label').hidden = dimension.value !== 'BIZ_MTH';
    document.getElementById('zenmux-usage-day-label').hidden = dimension.value !== 'BIZ_DT';
    document.getElementById('zenmux-usage-hour-label').hidden = dimension.value !== 'BIZ_HOUR';
  });
  let activeQuery = null;
  let page = 0;
  let rows = [];
  let modelRows = [];
  let intervalRows = [];
  let view = 'model';
  let selectedModel = '';
  const pageSize = 50;
  let requestSeq = 0;
  let inFlight = false;
  // Do not leave results under filter controls that no longer describe them.
  [dimension, month, day, hour, billing].forEach(control => control.addEventListener('change', () => {
    requestSeq++;
    activeQuery = null;
    results.textContent = '';
    endpoints.textContent = '';
    clearStale();
    status.textContent = 'Filters changed. Select Show usage.';
  }));
  function renderPage() {
    const ordered = view === 'model' ? modelRows : intervalRows;
    const totalPages = Math.max(1, Math.ceil(ordered.length / pageSize));
    page = Math.max(0, Math.min(page, totalPages - 1));
    const models = modelRows.map(row => row.modelSlug);
    if (!models.includes(selectedModel)) selectedModel = models[0] || '';
    const options = models.map(model => `<option value="${escapeHTML(model)}"${model === selectedModel ? ' selected' : ''}>${escapeHTML(model)}</option>`).join('');
    const paging = totalPages > 1 ? `<div class="zenmux-usage-actions"><button type="button" class="page-size-select" data-page="prev" ${page === 0 ? 'disabled' : ''}>Previous</button><span>Page ${page + 1} of ${totalPages}</span><button type="button" class="page-size-select" data-page="next" ${page + 1 >= totalPages ? 'disabled' : ''}>Next</button></div>` : '';
    const choice = rows.length ? `<div class="zenmux-usage-actions"><label>View <select class="page-size-select" id="zenmux-usage-view"><option value="model"${view === 'model' ? ' selected' : ''}>By model</option><option value="interval"${view === 'interval' ? ' selected' : ''}>By interval</option></select></label></div>` : '';
    const selection = models.length ? `<div class="zenmux-usage-actions"><label for="zenmux-model-select">Provider endpoints for model</label><select class="page-size-select" id="zenmux-model-select">${options}</select><button type="button" class="page-size-select" data-endpoints>Show endpoints</button></div>` : '';
    renderMarkup(results, `${choice}${zenmuxUsageRowsHTML(ordered.slice(page * pageSize, (page + 1) * pageSize), view)}${paging}${selection}`);
  }
  async function query(params) {
    inFlight = true;
    form.setAttribute('aria-busy', 'true');
    const sequence = ++requestSeq;
    status.textContent = 'Loading account usage...';
    try {
      const response = await authFetch(`${API_BASE}/api/zenmux/usage?${params}`);
      const payload = await response.json();
      if (sequence !== requestSeq) return null;
      if (!response.ok) {
        const reason = payload.error || 'Account usage is unavailable.';
        status.textContent = reason;
        if (results.innerHTML) markStale(reason);
        return null;
      }
      status.textContent = '';
      clearStale();
      return payload;
    } catch (_) {
      if (sequence === requestSeq) {
        status.textContent = 'Account usage is unavailable. Try again later.';
        if (results.innerHTML) markStale('Last refresh failed. Showing the previous results.');
      }
      return null;
    } finally {
      inFlight = false;
      form.setAttribute('aria-busy', 'false');
    }
  }
  form.addEventListener('submit', async event => {
    event.preventDefault();
    if (inFlight) { status.textContent = 'Request in progress. Please wait.'; return; }
    const value = dimension.value === 'BIZ_MTH' ? month.value : dimension.value === 'BIZ_DT' ? day.value : hour.value;
    if (!value) { status.textContent = 'Select a valid period.'; return; }
    const time = value.replace(/[-:T]/g, '').slice(0, dimension.value === 'BIZ_MTH' ? 6 : dimension.value === 'BIZ_DT' ? 8 : 10);
    const params = new URLSearchParams({dimension: dimension.value, time});
    if (billing.value) params.set('bill_type', billing.value);
    // Keep the previous results on screen while this request runs: a failed
    // refresh must leave the last-known rows visible rather than blanking the
    // panel to an error line.
    const payload = await query(params);
    if (!payload) return;
    activeQuery = params; endpoints.textContent = ''; rows = payload.data.tokensByModel || []; page = 0; selectedModel = '';
    modelRows = zenmuxGroupUsage(rows);
    intervalRows = [...rows].sort((a,b) => b.bizTime.localeCompare(a.bizTime) || a.modelSlug.localeCompare(b.modelSlug));
    renderPage();
  });
  results.addEventListener('change', event => {
    if (event.target.id === 'zenmux-usage-view') {
      requestSeq++;
      view = event.target.value;
      page = 0;
      endpoints.textContent = '';
      status.textContent = '';
      renderPage();
    } else if (event.target.id === 'zenmux-model-select') {
      requestSeq++;
      selectedModel = event.target.value;
      endpoints.textContent = '';
      status.textContent = 'Model changed. Select Show endpoints.';
    }
  });
  results.addEventListener('click', async event => {
    const button = event.target.closest('button');
    if (!button || !activeQuery) return;
    if (button.dataset.page) { requestSeq++; endpoints.textContent = ''; page += button.dataset.page === 'next' ? 1 : -1; renderPage(); return; }
    if (button.hasAttribute('data-endpoints')) {
      if (inFlight) return;
      const model = document.getElementById('zenmux-model-select').value;
      const params = new URLSearchParams(activeQuery); params.set('model', model);
      endpoints.textContent = '';
      const payload = await query(params);
      if (!payload) return;
      renderMarkup(endpoints, `<h4>Endpoint totals for ${escapeHTML(model)}</h4>${zenmuxEndpointRowsHTML(payload.data.endpointUsages || [], payload.data)}`);
    }
  });
  form.requestSubmit();
}

export function zenmuxHistoryDatasets(rows, range) {
  const configs = [
    {name: 'five_hour', label: '5-Hour Flows', color: '#0D9488'},
    {name: 'weekly', label: '7-Day Flows', color: '#F59E0B'},
  ];
  return configs.filter(c => rows.some(row => (row.quotas || []).some(q => q.name === c.name && typeof q.utilization === 'number'))).map(c => {
    const points = rows.map(row => {
      const q = (row.quotas || []).find(v => v.name === c.name);
      return {x: new Date(row.capturedAt), y: q && typeof q.utilization === 'number' ? q.utilization : null};
    });
    const processed = processDataWithGaps(points, range);
    return {label: c.label, data: processed.data, borderColor: c.color, fill: false, tension: 0, borderWidth: 2, pointRadius: processed.pointRadii, spanGaps: false, hidden: State.hiddenQuotas.has(c.name)};
  });
}
