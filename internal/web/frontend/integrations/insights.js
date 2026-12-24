import { renderMarkup } from '../dom.js';
import { formatNumber } from '../format.js';
import { uiString } from '../i18n.js';
import { insightStatValueHTML } from '../insights/cards.js';
import { getAPIIntegrationEntries, ingestLabel } from './health.js';
import { parseAPIIntegrationsWindow, saveAPIIntegrationsActiveWindow } from './preferences.js';
import { State, getCurrentProvider } from '../state.js';

function apiIntegrationWindowLabel(value) {
  if (value === '24h') return ingestLabel('window24h', '24 h');
  const days = Number.parseInt(value, 10);
  return ingestLabel('windowDays', '{n} d', {n: days});
}

function ensureAPIIntegrationsInsightsControls() {
  const header = document.querySelector('#api-integrations-recent-insights-panel .section-header');
  if (!header) return;

  let controls = header.querySelector('.api-integrations-insights-controls');
  if (!controls) {
    controls = document.createElement('label');
    controls.className = 'api-integrations-insights-controls';
    renderMarkup(controls, `
      <span class="api-integrations-insights-controls-label" data-i18n="ingest.activeWindow"></span>
      <select class="page-size-select" id="api-integrations-active-window-select">
        <option value="24h"></option><option value="3d"></option><option value="8d"></option><option value="30d"></option>
      </select>
    `);
    const select = controls.querySelector('select');
    select.value = State.apiIntegrationsActiveWindow || '8d';
    select.addEventListener('change', () => {
      State.apiIntegrationsActiveWindow = select.value || '8d';
      saveAPIIntegrationsActiveWindow(State.apiIntegrationsActiveWindow);
      renderAPIIntegrationsInsights();
    });
    header.appendChild(controls);
  }
  renderMarkup(controls.querySelector('span'), ingestLabel('activeWindow', 'Activity window'));
  for (const option of controls.querySelectorAll('option')) renderMarkup(option, apiIntegrationWindowLabel(option.value));
}

export function renderAPIIntegrationsInsights() {
  const allTimeEl = document.getElementById('api-integrations-all-time-stats');
  const recentEl = document.getElementById('api-integrations-recent-stats');
  if (!allTimeEl || !recentEl || getCurrentProvider() !== 'api-integrations') return;

  ensureAPIIntegrationsInsightsControls();
  if (State.apiIntegrationsCurrent == null) return;

  const entries = getAPIIntegrationEntries();
  const history = State.apiIntegrationsHistory || {};
  if (entries.length === 0) {
    renderMarkup(allTimeEl, `<p class="insight-text" data-i18n="ingest.allTimeEmpty">${ingestLabel('allTimeEmpty', 'No totals yet. They appear when OrbitRun imports the first usage record.')}</p>`);
    renderMarkup(recentEl, `<p class="insight-text" data-i18n="ingest.recentEmpty">${ingestLabel('recentEmpty', 'No recent activity has been imported yet.')}</p>`);
    return;
  }

  const now = Date.now();
  const activeWindowMs = parseAPIIntegrationsWindow();
  const activeThreshold = now - activeWindowMs;

  const totals = entries.reduce((acc, entry) => {
    acc.inputTokens += Number(entry.promptTokens || 0);
    acc.outputTokens += Number(entry.completionTokens || 0);
    acc.totalTokens += Number(entry.totalTokens || 0);
    acc.requestCount += Number(entry.requestCount || 0);
    const lastCapturedAt = entry.lastCapturedAt ? Date.parse(entry.lastCapturedAt) : NaN;
    if (Number.isFinite(lastCapturedAt) && lastCapturedAt >= activeThreshold) {
      acc.activeIntegrations += 1;
    }
    return acc;
  }, {
    inputTokens: 0,
    outputTokens: 0,
    totalTokens: 0,
    requestCount: 0,
    activeIntegrations: 0,
  });

  let recentInputTokens = 0;
  let recentOutputTokens = 0;
  let recentRequestCount = 0;
  let recentWindowTokens = 0;
  let firstHalfTokens = 0;
  let secondHalfTokens = 0;
  let busiestRecentIntegration = null;
  let busiestRecentTokens = -1;
  Object.entries(history).forEach(([integrationName, rows]) => {
    const typedRows = Array.isArray(rows) ? rows : [];
    if (typedRows.length === 0) return;
    const halfIndex = Math.ceil(typedRows.length / 2);
    let integrationRecentTokens = 0;
    typedRows.forEach((row, index) => {
      const value = Number(row.totalTokens || 0);
      const inputValue = Number(row.promptTokens || 0);
      const outputValue = Number(row.completionTokens || 0);
      const requestValue = Number(row.requestCount || 0);
      recentWindowTokens += value;
      recentInputTokens += inputValue;
      recentOutputTokens += outputValue;
      recentRequestCount += requestValue;
      integrationRecentTokens += value;
      if (index < halfIndex) {
        firstHalfTokens += value;
      } else {
        secondHalfTokens += value;
      }
    });
    if (integrationRecentTokens > busiestRecentTokens) {
      busiestRecentTokens = integrationRecentTokens;
      busiestRecentIntegration = integrationName;
    }
  });

  const totalProviders = new Set(entries.flatMap((entry) =>
    (Array.isArray(entry.providers) ? entry.providers : []).map((provider) => provider.provider).filter(Boolean)
  ));
  const avgTokensPerCall = totals.requestCount > 0 ? totals.totalTokens / totals.requestCount : 0;
  const trendDelta = secondHalfTokens - firstHalfTokens;
  const trendPct = firstHalfTokens > 0 ? (trendDelta / firstHalfTokens) * 100 : 0;
  const recentAvgTokensPerCall = recentRequestCount > 0 ? recentWindowTokens / recentRequestCount : 0;

  const statHTML = (label, value, detail) => `
    <div class="insight-stat">
      ${insightStatValueHTML(value)}
      <div class="insight-stat-label">${label}</div>
      <div class="insight-stat-sublabel">${detail}</div>
    </div>
  `;
  const n = formatNumber;
  const callsAverage = amount => amount > 0 ? n(amount.toFixed(1)) : n(0);
  const label = ingestLabel;
  renderMarkup(allTimeEl, [
    [label('trackedIntegrations', 'Tracked integrations'), n(entries.length), label('totalIntegrationsDetail', 'Integrations recorded since tracking began')],
    [label('cardProviders', 'Providers'), n(totalProviders.size), label('totalProvidersDetail', 'Distinct providers across all integrations')],
    [label('cardTokens', 'Total tokens'), n(totals.totalTokens), label('totalTokensDetail', 'Accumulated token volume')],
    [label('inputTokens', 'Input tokens'), n(totals.inputTokens), label('allInputDetail', 'Input tokens across all records')],
    [label('outputTokens', 'Output tokens'), n(totals.outputTokens), label('allOutputDetail', 'Output tokens across all records')],
    [label('cardRequests', 'Requests'), n(totals.requestCount), label('allCallsDetail', 'Calls since tracking began')],
    [label('averageTokens', 'Average tokens per call'), callsAverage(avgTokensPerCall), label('averageAllDetail', 'Average across all recorded calls')],
  ].map(row => statHTML(...row)).join(''));

  // option labels are escaped for HTML; pass the plain window label as data
  // so interpolation is escaped only once.
  const windowValue = State.apiIntegrationsActiveWindow || '8d';
  const activityWindow = windowValue === '24h'
    ? uiString('ingest.window24h', '24 h')
    : uiString('ingest.windowDays', '{n} d').replace('{n}', Number.parseInt(windowValue, 10));
  const active = statHTML(
    label('activeIntegrations', 'Active integrations ({window})', {window: activityWindow}),
    n(totals.activeIntegrations), label('activeDetail', 'Integrations with usage in this activity window')
  );
  if (!Object.values(history).some(rows => Array.isArray(rows) && rows.length > 0)) {
    renderMarkup(recentEl, active + `<p class="insight-text">${label('busiestEmpty', 'Waiting for more recent activity')}</p>`);
    return;
  }
  const rangeDetail = label('rangeDetail', 'Recorded in the selected chart range');
  const trendDetail = trendDelta > 0
    ? label('rangeUp', '{n} more tokens than the earlier half', {n: n(trendDelta)})
    : trendDelta < 0
      ? label('rangeDown', '{n} fewer tokens than the earlier half', {n: n(-trendDelta)})
      : label('rangeSame', 'No change from the earlier half');
  renderMarkup(recentEl, active + [
    [label('rangeTokens', 'Tokens in chart range'), n(recentWindowTokens), rangeDetail],
    [label('rangeInput', 'Input tokens in chart range'), n(recentInputTokens), rangeDetail],
    [label('rangeOutput', 'Output tokens in chart range'), n(recentOutputTokens), rangeDetail],
    [label('rangeCalls', 'Calls in chart range'), n(recentRequestCount), rangeDetail],
    [label('rangeTrend', 'Change from the earlier half'), `${trendPct > 0 ? '+' : ''}${n(trendPct.toFixed(1))}%`, trendDetail],
    [label('rangeAverage', 'Average tokens per call in range'), callsAverage(recentAvgTokensPerCall), rangeDetail],
    [label('busiest', 'Busiest integration in range'), busiestRecentIntegration || '--', busiestRecentTokens > 0
      ? label('busiestDetail', '{n} tokens in the selected range', {n: n(busiestRecentTokens)})
      : label('busiestEmpty', 'Waiting for more recent activity')],
  ].map(row => statHTML(...row)).join(''));
}
