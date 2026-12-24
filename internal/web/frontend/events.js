import {
  initAlibabaAccountTabs,
  loadAlibabaAccount,
  loadAlibabaAccounts,
  updateAlibabaAccountTabsVisibility,
} from './accounts/alibaba.js';
import { initAnthropicAccountMenu, loadAnthropicAccounts } from './accounts/anthropic.js';
import {
  initCodexProfileTabs,
  loadCodexAccount,
  loadCodexProfiles,
  updateCodexProfileTabsVisibility,
} from './accounts/codex.js';
import {
  initMiniMaxAccountTabs,
  loadMiniMaxAccount,
  loadMiniMaxAccounts,
  updateMiniMaxAccountTabsVisibility,
} from './accounts/minimax.js';
import { BASE_PATH } from './api/http.js';
import { getSettingsData } from './api/settings.js';
import { startAutoRefresh } from './auto-refresh.js';
import { initChart } from './charts/chart.js';
import { fetchHistory } from './charts/history.js';
import { requestAccountChanged } from './charts/status.js';
import { renderAllProvidersView } from './combined/view.js';
import {
  initCollapsibleSections,
  setupAPIIntegrationsMetricSelector,
  setupCycleFilters,
  setupPasswordToggle,
  setupRangeSelector,
} from './controls.js';
import { fetchCurrent } from './current.js';
import { renderMarkup } from './dom.js';
import { reportDashboardError } from './errors.js';
import { loadHiddenInsights } from './insights/preferences.js';
import { fetchDeepInsights, renderSingleInsightView } from './insights/view.js';
import { renderAPIIntegrationsChart } from './integrations/chart.js';
import { renderAPIIntegrationsCards, renderAPIIntegrationsHealth } from './integrations/health.js';
import { renderAPIIntegrationsInsights } from './integrations/insights.js';
import { loadAPIIntegrationsPreferences } from './integrations/preferences.js';
import { _lazyLoaded, lazyLoadOnVisible } from './lazy-load.js';
import { setupCardModals, setupHeaderActions, setupProviderSelector } from './navigation.js';
import { initNotificationCenter } from './notifications.js';
import { loadDefaultProvider, loadHiddenQuotas } from './preferences.js';
import { renderCodexQuotaCards, syncCodexAutoStartBadges, updateCodexCard } from './providers/codex.js';
import { setupZenmuxUsage } from './providers/zenmux.js';
import { codexDisplayNames, filterCodexQuotasForPlan, updateCodexSessionHeaders } from './quotas/codex.js';
import { quotaWord } from './quotas/labels.js';
import { refreshAll } from './refresh.js';
import { initSettingsPage, isSettingsPage } from './settings/page.js';
import {
  State,
  getCurrentProvider,
  shouldShowCyclesTable,
  shouldShowOverviewTable,
  shouldShowSessionsTable,
} from './state.js';
import { handleTableSort } from './tables/actions.js';
import { setupTableControls } from './tables/controls.js';
import { fetchCycles, renderCyclesTable } from './tables/cycles.js';
import { fetchCycleOverview, setupOverviewControls } from './tables/overview.js';
import { fetchSessions, renderSessionsTable } from './tables/sessions.js';
import { initTimezoneBadge, refreshTimezoneSensitiveText } from './time/picker.js';
import { startCountdowns } from './ui/counters.js';
import { rememberQuotaGridHeight } from './ui/grid.js';
import { initLayoutToggle, initTheme } from './ui/theme.js';
import { applyUpdate, checkForUpdate } from './update.js';

document.addEventListener('orbitrun:account-change', refreshAll);
document.addEventListener('orbitrun:insights-change', fetchDeepInsights);

window.addEventListener("orbitrun:language", refreshTimezoneSensitiveText);
// Redraw the raw snapshots already on screen instead of making new provider
// requests (or waiting for the next 2-minute poll) on an in-place language switch.
window.addEventListener('orbitrun:language', () => {
  const provider = getCurrentProvider();
  if (State.lastInsightView && State.lastInsightView.requestProvider === provider &&
      !requestAccountChanged(provider, State.lastInsightView.requestAccount) && State.insightsRange === State.lastInsightView.requestRange) {
    const cards = document.getElementById('insights-cards');
    if (cards) renderSingleInsightView(provider,State.lastInsightView.data, document.getElementById('insights-stats'), cards);
  }
  if (provider !== 'codex') return;
  if (State.lastCodexView && !requestAccountChanged(provider, State.lastCodexView.account)) {
    const p = State.lastCodexView.payload, q = filterCodexQuotasForPlan(p.quotas, State.codexPlanType);
    renderCodexQuotaCards(q,'quota-grid-codex',State.codexPlanType,p.usageSourceNote,p);
    q.forEach(updateCodexCard); updateCodexSessionHeaders(); syncCodexAutoStartBadges();
  }
  if (State.chart) {
    for (const ds of State.chart.data.datasets) if (ds.orbitQuota) ds.label = quotaWord(codexDisplayNames[ds.orbitQuota] || ds.orbitQuota);
    State.chart.update('none');
  }
});
window.addEventListener("orbitrun:language", () => {
  renderAPIIntegrationsHealth();
  renderAPIIntegrationsCards();
  renderAPIIntegrationsInsights();
  if (getCurrentProvider() === 'api-integrations' && State.chart) renderAPIIntegrationsChart();
  if (getCurrentProvider() === 'both' && (State.allProvidersCurrent || State.allProvidersInsights || State.allProvidersHistory)) {
    renderAllProvidersView();
  }
});

// ── Init ──

document.addEventListener('DOMContentLoaded', async () => {
  // Register service worker for PWA + push (all pages)
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register(BASE_PATH + '/sw.js').catch(error => reportDashboardError('registerServiceWorker', error));
  }

  // Settings page has its own initialization
  if (isSettingsPage()) {
    initTheme();
    initLayoutToggle();
    await initSettingsPage();
    return;
  }

  // Preload provider settings (toggles like codex auto_start_5h/7d) on every
  // dashboard view so live UI indicators (e.g. Auto-start badge) can read them
  // without depending on a prior visit to /settings.
  try {
    const d = await getSettingsData();
    if (d) {
      State.providerSettings = d.provider_settings || {};
      State.providerEnvDefaults = d.provider_env_defaults || {};
    }
  } catch (_) { reportDashboardError('loadDashboardSettings', _); }
  // Redirect to saved default provider if no explicit provider in URL
  // Only when multiple providers are available (tabs exist)
  const urlParams = new URLSearchParams(window.location.search);
  const providerNav = document.getElementById('provider-nav');
  if (!urlParams.has('provider') && providerNav) {
    const savedProvider = loadDefaultProvider();
    if (savedProvider) {
      const availableProviders = [...providerNav.querySelectorAll('.provider-tab[data-provider]')].map(t => t.dataset.provider);
      // Only redirect if saved provider is available and different from server default
      if (availableProviders.includes(savedProvider) && savedProvider !== providerNav.dataset.defaultProvider) {
        window.location.href = `${BASE_PATH}/?provider=${savedProvider}`;
        return;
      }
    }
  }

  // Load persisted state (localStorage only - no API calls before auth check)
  loadHiddenQuotas();
  loadCodexAccount();
  if (getCurrentProvider() === 'codex') {
    await loadCodexProfiles();
  } else {
    updateCodexProfileTabsVisibility();
  }
  initCodexProfileTabs();

  loadMiniMaxAccount();
  if (getCurrentProvider() === 'minimax') {
    await loadMiniMaxAccounts();
  } else {
    updateMiniMaxAccountTabsVisibility();
  }
  initMiniMaxAccountTabs();

  loadAlibabaAccount();
  if (getCurrentProvider() === 'alibaba') {
    await loadAlibabaAccounts();
  } else {
    updateAlibabaAccountTabsVisibility();
  }
  initAlibabaAccountTabs();
  if (getCurrentProvider() === 'anthropic') {
    await loadAnthropicAccounts();
  }
  initAnthropicAccountMenu();
  rememberQuotaGridHeight();
  loadAPIIntegrationsPreferences();

  initTheme();
  initLayoutToggle();
  await initTimezoneBadge();
  setupProviderSelector();
  setupZenmuxUsage();
  setupRangeSelector();
  setupAPIIntegrationsMetricSelector();
  setupCycleFilters();
  setupPasswordToggle();
  setupTableControls();
  initCollapsibleSections();
  await setupOverviewControls();
  setupHeaderActions();
  setupCardModals();
  initNotificationCenter();

  if (document.getElementById('usage-chart') || document.getElementById('both-view') || document.getElementById('all-providers-container')) {
    initChart();

    // Critical path: fetch above-fold data in parallel
    Promise.all([
      loadHiddenInsights(),
      // The reserved card height (see rememberQuotaGridHeight) only holds
      // until the first current-data read settles: a provider with nothing to
      // show must not keep an empty block.
      fetchCurrent().finally(() => {
        document.querySelectorAll('.quota-grid').forEach(g => g.classList.add('quota-grid-settled'));
      }),
      fetchDeepInsights(),
      fetchHistory('6h'),
    ]);

    // Preload providers whose history tables should appear immediately.
    const activeProvider = getCurrentProvider();
    const eagerHistoryProviders = new Set(['antigravity', 'minimax', 'gemini', 'cursor']);
    if (eagerHistoryProviders.has(activeProvider)) {
      if (shouldShowCyclesTable(activeProvider)) {
        _lazyLoaded.add('.cycles-section');
        fetchCycles();
      }
      if (shouldShowSessionsTable(activeProvider)) {
        _lazyLoaded.add('.sessions-section');
        fetchSessions();
      }
      if (shouldShowOverviewTable(activeProvider)) {
        _lazyLoaded.add('.cycle-overview-section');
        fetchCycleOverview();
      }
    }

    // Hide cycle overview section entirely for Gemini
    const overviewSection = document.querySelector('.cycle-overview-section');
    if (overviewSection) {
      overviewSection.style.display = activeProvider === 'gemini' ? 'none' : '';
    }

    // Below-fold: lazy-load when sections scroll into view
    if (shouldShowCyclesTable(activeProvider)) {
      lazyLoadOnVisible('.cycles-section', () => fetchCycles());
    }
    if (shouldShowOverviewTable(activeProvider)) {
      lazyLoadOnVisible('.cycle-overview-section', () => fetchCycleOverview());
    }
    if (shouldShowSessionsTable(activeProvider)) {
      lazyLoadOnVisible('.sessions-section', () => fetchSessions());
    }

    startCountdowns();
    startAutoRefresh();

    // Check for updates on load and every 60 minutes
    checkForUpdate();
    setInterval(checkForUpdate, 3600000);

    // Update button click handler
    const updateBtn = document.getElementById('update-btn');
    if (updateBtn) {
      updateBtn.addEventListener('click', applyUpdate);
    }

    // Update sessions table header for "both" mode
    const provider = getCurrentProvider();
    if (provider === 'both') {
      const sessionsHead = document.querySelector('#sessions-table thead tr');
      if (sessionsHead) {
        renderMarkup(sessionsHead, `
          <th data-sort-key="provider" role="button" tabindex="0">Provider <span class="sort-arrow"></span></th>
          <th data-sort-key="id" role="button" tabindex="0">Session <span class="sort-arrow"></span></th>
          <th data-sort-key="start" role="button" tabindex="0">Started <span class="sort-arrow"></span></th>
          <th data-sort-key="end" role="button" tabindex="0">Ended <span class="sort-arrow"></span></th>
          <th data-sort-key="duration" role="button" tabindex="0">Duration <span class="sort-arrow"></span></th>
          <th data-sort-key="snapshots" role="button" tabindex="0">Snapshots <span class="sort-arrow"></span></th>
        `);
      }
      // Update cycles table for "both" - add provider column
      const cyclesHead = document.querySelector('#cycles-table thead tr');
      if (cyclesHead) {
        renderMarkup(cyclesHead, `
          <th data-sort-key="provider" role="button" tabindex="0">Provider <span class="sort-arrow"></span></th>
          <th data-sort-key="id" role="button" tabindex="0">Cycle <span class="sort-arrow"></span></th>
          <th data-sort-key="start" role="button" tabindex="0">Start <span class="sort-arrow"></span></th>
          <th data-sort-key="end" role="button" tabindex="0">End <span class="sort-arrow"></span></th>
          <th data-sort-key="duration" role="button" tabindex="0">Duration <span class="sort-arrow"></span></th>
          <th data-sort-key="peak" role="button" tabindex="0">Peak <span class="sort-arrow"></span></th>
          <th data-sort-key="total" role="button" tabindex="0">Total <span class="sort-arrow"></span></th>
          <th data-sort-key="rate" role="button" tabindex="0">Rate <span class="sort-arrow"></span></th>
        `);
      }
      // Re-attach sort event listeners (headers were replaced, losing original listeners)
      document.querySelectorAll('#cycles-table th[data-sort-key]').forEach(th => {
        th.addEventListener('click', () => handleTableSort('cycles', th, renderCyclesTable));
        th.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleTableSort('cycles', th, renderCyclesTable); } });
      });
      document.querySelectorAll('#sessions-table th[data-sort-key]').forEach(th => {
        th.addEventListener('click', () => handleTableSort('sessions', th, renderSessionsTable));
        th.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleTableSort('sessions', th, renderSessionsTable); } });
      });
    }
  }

});

window.addEventListener('orbitrun:platforms', () => {
  if (getCurrentProvider() === 'both') renderAllProvidersView();
  if (window.OrbitPlatforms?.needsTabs() && document.querySelector('.orbit-workspace')?.dataset.orbitView === 'quota') {
    location.reload();
  }
});
