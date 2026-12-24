import { providerParam } from '../accounts/params.js';
import { API_BASE, authFetch } from '../api/http.js';
import { requestAccountChanged, requestAccountFor } from '../charts/status.js';
import { getSingleViewInsightCards, getSingleViewInsightStats } from '../combined/summary.js';
import { renderAllProvidersView } from '../combined/view.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { localizeInsightRow, uiString } from '../i18n.js';
import {
  attachInsightCardEvents,
  buildEnrichedStatHTML,
  insightStatValueHTML,
  renderHiddenInsightsBadge,
  renderInsightCards,
} from './cards.js';
import { expandCorrelatedKeys, toggleInsightVisibility } from './preferences.js';
import { renderInsightsRangePills } from './range.js';
import { renderAPIIntegrationsInsights } from '../integrations/insights.js';
import { State, getCurrentProvider, isAccountsOverviewMode } from '../state.js';

export function renderSingleInsightView(requestProvider, data, statsEl, cardsEl) {
  // Single provider mode
  let allStats = (data.stats || []).map(localizeInsightRow);
  let allInsights = (data.insights || []).map(localizeInsightRow);

  allStats = getSingleViewInsightStats(requestProvider, allStats);
  allInsights = getSingleViewInsightCards(requestProvider, allInsights);

  // Filter out hidden insights
  const expandedHidden = expandCorrelatedKeys(State.hiddenInsights);
  allInsights = allInsights.filter(i => !i.key || !expandedHidden.has(i.key));

  // Render stats
  if (statsEl) {
    renderMarkup(statsEl, allStats.length > 0 ? allStats.map(s =>
      (s.metric || s.severity || s.desc)
        ? buildEnrichedStatHTML(s)
        : `<div class="insight-stat">
            ${insightStatValueHTML(s.value)}
            <div class="insight-stat-label">${escapeHTML(s.label)}</div>
            ${s.sublabel ? `<div class="insight-stat-sublabel">${escapeHTML(s.sublabel)}</div>` : ''}
          </div>`
    ).join('') : '');
    statsEl.querySelectorAll('.insight-card').forEach(card => {
      attachInsightCardEvents(card, statsEl);
    });
    statsEl.querySelectorAll('.insight-eye-btn').forEach(btn => {
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        toggleInsightVisibility(btn.dataset.key);
      });
    });
  }

  // Render insight cards
  renderInsightCards(cardsEl, allInsights);
}
export async function fetchDeepInsights() {
  const provider = getCurrentProvider();
  if (provider === 'api-integrations') {
    renderAPIIntegrationsInsights();
    return;
  }
  // Per-account insights don't apply to the aggregate all-accounts overview.
  if (isAccountsOverviewMode(provider)) return;
  const requestProvider = provider;
  const requestAccount = requestAccountFor(requestProvider);
  const requestRange = State.insightsRange;
  const requestSeq = (State.insightsRequestSeq || 0) + 1;
  State.insightsRequestSeq = requestSeq;
  const panel = document.querySelector('.insights-panel');
  const statsEl = document.getElementById('insights-stats');
  const cardsEl = document.getElementById('insights-cards');
  if (provider !== 'both' && !cardsEl) return;

  // Render range selector pills in the insights header (once)
  if (provider !== 'both') {
    renderInsightsRangePills(provider);
  }

  try {
    const res = await authFetch(`${API_BASE}/api/insights?${providerParam()}&range=${requestRange}`);
    if (!res.ok) throw new Error('Failed to fetch insights');
    const data = await res.json();

    if (State.insightsRequestSeq !== requestSeq) return;
    if (getCurrentProvider() !== requestProvider) return;
    if (requestAccountChanged(requestProvider, requestAccount)) return;
    if (State.insightsRange !== requestRange) return;

    if (requestProvider === 'both') {
      State.allProvidersInsights = data;
      renderAllProvidersView();
      return;
    } else {
      State.lastInsightView = {requestProvider, requestAccount, requestRange, data};
      renderSingleInsightView(requestProvider, data, statsEl, cardsEl);
    }

    // Render hidden insights badge
    renderHiddenInsightsBadge();
  } catch (err) {
    // insights fetch error - panel shows fallback state
    if (State.insightsRequestSeq !== requestSeq) return;
    if (getCurrentProvider() !== requestProvider) return;
    if (requestProvider === 'both') return;
    if (statsEl) statsEl.textContent = '';
    renderMarkup(cardsEl, '<p class="insight-text" data-i18n="codex.insight.unavailable">' + escapeHTML(uiString('codex.insight.unavailable', 'Unable to load insights.')) + '</p>');
  }
}
