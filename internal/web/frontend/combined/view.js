import { saveAlibabaAccount } from '../accounts/alibaba.js';
import { saveCodexAccount } from '../accounts/codex.js';
import { saveMiniMaxAccount } from '../accounts/minimax.js';
import { accountOverviewCardHTML } from '../accounts/overview.js';
import { BASE_PATH } from '../api/http.js';
import { computeYMax } from '../charts/chart.js';
import { buildChartOptions } from '../charts/options.js';
import { historyAgeLabel } from '../charts/status.js';
import { buildProviderCardDatasets } from './datasets.js';
import { buildAllProviderEntries } from './entries.js';
import { loadProviderCardCollapseState, saveProviderCardCollapseState } from './preferences.js';
import {
  renderAPIIntegrationsSummaryCard,
  renderProviderInsightsHTML,
  renderProviderKPIHTML,
} from './summary.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { saveDefaultProvider } from '../preferences.js';
import { codexUsageSourceNoteHTML } from '../providers/codex.js';
import { mistralMoney } from '../providers/mistral.js';
import { State } from '../state.js';
import { getThemeColors } from '../ui/colors.js';

function destroyProviderCardCharts() {
  Object.values(State.providerCharts || {}).forEach((chart) => {
    if (chart && typeof chart.destroy === 'function') {
      chart.destroy();
    }
  });
  State.providerCharts = {};
}

// providerHistoryError returns the backend read error recorded for one card,
// exact account first, then the provider as a whole.
function providerHistoryError(entry) {
  const errors = State.allProvidersHistory && State.allProvidersHistory.errors;
  if (!errors || typeof errors !== 'object') return '';
  if (entry.historyErrorKey && errors[entry.historyErrorKey]) return String(errors[entry.historyErrorKey]);
  if (entry.provider && errors[entry.provider]) return String(errors[entry.provider]);
  return '';
}

// providerHistoryStaleMark is the amber hollow dot for a mini-chart whose
// latest read failed: the lines stay, with their age in the tooltip.
function providerHistoryStaleMark(entry) {
  if (!providerHistoryError(entry)) return '';
  const rows = Array.isArray(entry.historyRows) ? entry.historyRows : [];
  if (rows.length === 0) return '';
  const lastCaptured = rows[rows.length - 1] && rows[rows.length - 1].capturedAt;
  const lastMs = lastCaptured ? Date.parse(lastCaptured) : NaN;
  const age = Number.isFinite(lastMs) ? historyAgeLabel(lastMs) : '';
  const reason = age ? `Last updated ${age} - refresh failed` : 'Refresh failed - showing previous data';
  const label = escapeHTML(reason);
  return `<span class="provider-chart-stale-dot chart-stale-dot stale" role="img" title="${label}" aria-label="${label}"></span>`;
}

// allViewEntryIsWaiting: nothing has arrived for this provider yet - no
// quota, no balance stat, no history, no insight. A provider with any of
// those keeps its card (and stale data stays visible).
export function allViewEntryIsWaiting(entry) {
  if (entry.summaryOnly || Array.isArray(entry.accountsGroup) || entry.hasSnapshot) return false;
  const has = (v) => Array.isArray(v) && v.length > 0;
  // Title-only guidance ("Getting Started") is not data; a real insight
  // carries a metric.
  const dataInsights = (entry.insights?.insights || []).filter(i => i && i.metric);
  return !has(entry.quotas) && !has(entry.historyRows)
    && !has(entry.insights?.stats) && dataInsights.length === 0;
}

export function renderAllProvidersView() {
  const container = document.getElementById('all-providers-container');
  if (!container) return;

  const allEntries = buildAllProviderEntries();
  const entries = window.OrbitPlatforms?.project(allEntries) ?? allEntries;
  const collapsedState = loadProviderCardCollapseState();
  destroyProviderCardCharts();

  if (entries.length === 0) {
    renderMarkup(container, '<p class="insight-text">No provider data available yet.</p>');
    return;
  }

  // A provider that has sent nothing yet gets one line, not a whole card.
  const waiting = entries.filter(allViewEntryIsWaiting);
  const shown = entries.filter(entry => !allViewEntryIsWaiting(entry));

  renderMarkup(container, shown.map((entry) => {
    const pref = window.OrbitPlatforms?.get(entry.provider);
    const collapsed = pref?.compact || Boolean(collapsedState[entry.cardKey]);
    const badge = entry.badge ? `<span class="provider-card-badge">${escapeHTML(entry.badge)}</span>` : '';
    // The first KPI card carries the chip. Only a provider without KPI cards
    // (balance providers such as DeepSeek) needs it in the header instead.
    const hasKpiChip = Array.isArray(entry.quotas) && entry.quotas.length > 0;
    const peak = entry.peakMeta && !hasKpiChip && window.OnWatchPeak
      ? window.OnWatchPeak.peakChipMarkup(entry.peakMeta)
      : '';
    const hasChartData = Array.isArray(entry.historyRows) && entry.historyRows.length > 0;
    const chartSection = hasChartData
      ? `<div class="provider-chart">
          <canvas id="provider-chart-${escapeHTML(entry.cardKey)}"></canvas>
        </div>`
      : `<div class="provider-chart provider-chart-empty">
          <p class="insight-text">Collecting data...</p>
        </div>`;
    if (entry.summaryOnly) {
      return renderAPIIntegrationsSummaryCard(entry, collapsed);
    }
    const staleMark = providerHistoryStaleMark(entry);
    const cardHeader = `<header class="provider-card-header">
        <div class="provider-card-title">
          <a class="provider-card-link" href="${escapeHTML(BASE_PATH)}/?provider=${encodeURIComponent(entry.provider)}" data-provider="${escapeHTML(entry.provider)}" title="Open ${escapeHTML(entry.title)}">${escapeHTML(entry.title)}</a>
          ${badge}${peak}${staleMark}
        </div>
        ${pref ? '<button type="button" class="platform-card-menu" aria-haspopup="dialog" data-platform-menu="'+escapeHTML(pref.key)+'" aria-label="'+escapeHTML(window.slT('platform.manage',{name:entry.title}))+'">•••</button>' : ''}
        <button class="provider-card-collapse-btn" type="button" data-card-key="${escapeHTML(entry.cardKey)}" aria-expanded="${collapsed ? 'false' : 'true'}" aria-label="${collapsed ? 'Expand' : 'Collapse'} ${escapeHTML(entry.title)}">
          <svg class="provider-card-collapse-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="m9 6 6 6-6 6"/>
          </svg>
        </button>
      </header>`;
    if (Array.isArray(entry.accountsGroup)) {
      const cards = entry.accountsGroup
        .map((account, idx) => accountOverviewCardHTML(entry.provider, account, idx))
        .join('');
      return `<section class="provider-card provider-card-wide ${collapsed ? 'collapsed' : ''}" data-card-key="${escapeHTML(entry.cardKey)}" data-provider="${escapeHTML(entry.provider)}">
      ${cardHeader}
      <div class="provider-card-body">
        <div class="accounts-overview-grid">${cards}</div>
      </div>
    </section>`;
    }
    return `<section class="provider-card ${collapsed ? 'collapsed' : ''}" data-card-key="${escapeHTML(entry.cardKey)}" data-provider="${escapeHTML(entry.provider)}">
      ${cardHeader}
      <div class="provider-card-body">
        ${entry.provider === 'codex' ? codexUsageSourceNoteHTML(entry.usageSourceNote) : ''}
        <div class="provider-kpis">${renderProviderKPIHTML(entry.quotas, entry.provider)}</div>
        ${entry.provider === "mistral" && entry.showBilling ? `<p>Pay-as-you-go: ${escapeHTML(mistralMoney(entry.billing?.amount,entry.billing?.currency))}</p>` : ""}
        ${(() => {
          const insightsHTML = renderProviderInsightsHTML(entry.provider, entry.insights);
          return insightsHTML ? `<div class="provider-insights">${insightsHTML}</div>` : '';
        })()}
        ${chartSection}
      </div>
    </section>`;
  }).join('') + (waiting.length ? `<section class="provider-waiting provider-card-wide" aria-label="Providers waiting for data">
      <span class="provider-waiting-label">Waiting for first data</span>
      ${waiting.map(entry => `<a class="provider-waiting-link provider-card-link" href="${escapeHTML(BASE_PATH)}/?provider=${encodeURIComponent(entry.provider)}" data-provider="${escapeHTML(entry.provider)}">${escapeHTML(entry.title)}</a>`).join('')}
    </section>` : ''));

  container.querySelectorAll('.provider-card-link').forEach((link) => {
    link.addEventListener('click', () => saveDefaultProvider(link.dataset.provider));
  });

  // Grouped multi-account cards in the All view navigate to the provider tab,
  // pinning the clicked account as the active selection.
  container.querySelectorAll('.accounts-overview-grid .account-overview-card').forEach((card) => {
    const provider = card.dataset.provider;
    const accountId = parseInt(card.dataset.accountId, 10);
    const go = () => {
      if (provider === 'minimax') saveMiniMaxAccount(accountId);
      else if (provider === 'alibaba') saveAlibabaAccount(accountId);
      else saveCodexAccount(accountId);
      saveDefaultProvider(provider);
      window.location.href = `${BASE_PATH}/?provider=${provider}`;
    };
    card.addEventListener('click', go);
    card.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); go(); }
    });
  });

  container.querySelectorAll('.provider-card-collapse-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      const cardKey = btn.dataset.cardKey;
      const card = container.querySelector(`.provider-card[data-card-key="${cardKey}"]`);
      if (!card) return;
      card.classList.toggle('collapsed');
      const collapsed = card.classList.contains('collapsed');
      btn.setAttribute('aria-expanded', collapsed ? 'false' : 'true');
      const title = card.querySelector('.provider-card-link')?.textContent || 'provider card';
      btn.setAttribute('aria-label', `${collapsed ? 'Expand' : 'Collapse'} ${title}`);
      collapsedState[cardKey] = collapsed;
      saveProviderCardCollapseState(collapsedState);
    });
  });

  container.querySelectorAll('.provider-card[data-api-integrations-link="true"]').forEach((card) => {
    card.addEventListener('click', (event) => {
      if (event.target.closest('.provider-card-collapse-btn')) return;
      saveDefaultProvider('api-integrations');
      window.location.href = '/?provider=api-integrations';
    });
  });

  const chartRange = State.currentRange || '6h';
  const colors = getThemeColors();
  entries.forEach((entry) => {
    const chartHost = container.querySelector(`.provider-card[data-card-key="${entry.cardKey}"] .provider-chart`);
    const canvas = container.querySelector(`#provider-chart-${entry.cardKey}`);
    const rows = Array.isArray(entry.historyRows) ? entry.historyRows : [];
    if (!chartHost || !canvas) return;

    const datasets = buildProviderCardDatasets(entry.provider, rows, chartRange);
    if (!datasets.length) {
      chartHost.classList.add('provider-chart-empty');
      renderMarkup(chartHost, '<p class="insight-text">Collecting data...</p>');
      return;
    }

    chartHost.classList.remove('provider-chart-empty');

    const chart = new Chart(canvas, {
      type: 'line',
      data: { datasets },
      options: buildChartOptions(colors, computeYMax(datasets), chartRange)
    });
    State.providerCharts[entry.cardKey] = chart;
  });
}
