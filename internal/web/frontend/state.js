// ── Provider State ──
export function getCurrentProvider() {
  const bothView = document.getElementById('both-view') || document.getElementById('all-providers-container');
  if (bothView) return 'both';
  const apiIntegrationsDashboard = document.getElementById('api-integrations-dashboard');
  if (apiIntegrationsDashboard) return 'api-integrations';
  const anthropicGrid = document.getElementById('quota-grid-anthropic');
  if (anthropicGrid) return 'anthropic';
  const copilotGrid = document.getElementById('quota-grid-copilot');
  if (copilotGrid) return 'copilot';
  const codexGrid = document.getElementById('quota-grid-codex')
    || document.getElementById('codex-accounts-container-both')
    || document.getElementById('codex-accounts-container');
  if (codexGrid) return 'codex';
  const antigravityGrid = document.getElementById('quota-grid-antigravity');
  if (antigravityGrid) return 'antigravity';
  const minimaxGrid = document.getElementById('quota-grid-minimax');
  if (minimaxGrid) return 'minimax';
  const openrouterGrid = document.getElementById('quota-grid-openrouter');
  if (openrouterGrid) return 'openrouter';
  const geminiGrid = document.getElementById('quota-grid-gemini');
  if (geminiGrid) return 'gemini';
  const cursorGrid = document.getElementById('quota-grid-cursor');
  if (cursorGrid) return 'cursor';
  const grokGrid = document.getElementById('quota-grid-grok');
  if (grokGrid) return 'grok';
  const kimiGrid = document.getElementById('quota-grid-kimi');
  if (kimiGrid) return 'kimi';
  if (document.getElementById('quota-grid-mistral')) return 'mistral';
  const opencodeGrid = document.getElementById('quota-grid-opencode');
  if (opencodeGrid) return 'opencode';
  const ollamaGrid = document.getElementById('quota-grid-ollama');
  if (ollamaGrid) return 'ollama';
  const museGrid = document.getElementById('quota-grid-muse');
  if (museGrid) return 'muse';
  if (document.getElementById('quota-grid-zenmux')) return 'zenmux';
  const commandCodeGrid = document.getElementById('quota-grid-commandcode');
  if (commandCodeGrid) return 'commandcode';
  const alibabaGrid = document.getElementById('quota-grid-alibaba');
  if (alibabaGrid) return 'alibaba';
  const moonshotGrid = document.getElementById('quota-grid-moonshot');
  if (moonshotGrid) return 'moonshot';
  const deepseekGrid = document.getElementById('quota-grid-deepseek');
  if (deepseekGrid) return 'deepseek';
  const grid = document.getElementById('quota-grid');
  return (grid && grid.dataset.provider) || 'synthetic';
}

// True when a multi-account provider tab is showing the aggregate "All accounts"
// overview rather than a single selected account. Per-account detail sections
// (sessions/cycles/overview/insights) do not apply in this mode.
export function isAccountsOverviewMode(provider = getCurrentProvider()) {
  return (provider === 'codex' && State.codexAccount === 'all') ||
         (provider === 'minimax' && State.minimaxAccount === 'all') ||
         (provider === 'alibaba' && State.alibabaAccount === 'all');
}

// Anthropic sessions are recorded for the System default login only.
export function isNonDefaultAnthropicAccount(provider = getCurrentProvider()) {
  if (provider !== 'anthropic' || !State.anthropicAccount) return false;
  const account = (State.anthropicAccounts || []).find(a => a.accountId === State.anthropicAccount);
  return Boolean(account && !account.isDefault);
}

export function shouldShowSessionsTable(provider = getCurrentProvider()) {
  return provider !== 'both' && provider !== 'cursor' && provider !== 'zenmux' && provider !== 'api-integrations' && !isAccountsOverviewMode(provider)
    && !isNonDefaultAnthropicAccount(provider);
  // grok (like synthetic/codex/etc) shows sessions
}

export function shouldShowCyclesTable(provider = getCurrentProvider()) {
  return provider !== 'both' && provider !== 'zenmux' && provider !== 'api-integrations';
}

export function shouldShowOverviewTable(provider = getCurrentProvider()) {
  return provider !== 'both' && provider !== 'gemini' && provider !== 'zenmux' && provider !== 'api-integrations';
}

export function getBothViewProviders() {
  const tabs = document.querySelectorAll('#provider-tabs .provider-tab[data-provider]');
  if (tabs.length > 0) {
    return [...tabs]
      .map(el => el.dataset.provider)
      .filter((provider) => provider && provider !== 'both');
  }
  return [];
}

// ── Dashboard State ──
export const State = {
  lastCodexView: null,
  lastInsightView: null,
  activeTimezone: '',
  chart: null,
  providerCharts: {},
  modalChart: null,
  countdownInterval: null,
  refreshInterval: null,
  peakTickInterval: null,
  currentQuotas: {},
  // Table data caches
  allCyclesData: [],
  allSessionsData: [],
  // Cycles table state
  cyclesSort: { key: null, dir: 'desc' },
  cyclesPage: 1,
  cyclesPageSize: 10,
  cyclesRange: 259200000,   // 3 days in ms (default)
  cyclesBucket: 2,          // Polling history grouping bucket in minutes
  cyclesQuotaNames: [],     // dynamic quota column names
  // Sessions table state
  sessionsSort: { key: null, dir: 'desc' },
  sessionsPage: 1,
  sessionsPageSize: 10,
  // Expanded session
  expandedSessionId: null,
  // Dynamic Y-axis max (preserved across theme changes)
  chartYMax: 100,
  // Hidden quota datasets (persisted in localStorage)
  hiddenQuotas: new Set(),
  // Hidden insight keys (persisted in DB via settings API)
  hiddenInsights: new Set(),
  // Insights time range (1d / 7d / 30d)
  insightsRange: '7d',
  // Anthropic session column names (sorted, max 3 - mirrors backend positional mapping)
  anthropicSessionQuotas: [],
  // Cycle Overview state
  allOverviewData: [],
  overviewQuotaNames: [],
  overviewGroupBy: null,
  overviewSort: { key: null, dir: 'desc' },
  overviewPage: 1,
  overviewPageSize: 10,
  // Codex profile selection (multi-account beta)
  codexAccount: 1,
  codexProfiles: [],
  codexPlanType: '',
  codexQuotaNames: [],
  // Anthropic account (Claude login) shown on the Anthropic page; null is the
  // System default.
  anthropicAccount: null,
  anthropicAccounts: [],
  allProvidersCurrent: null,
  allProvidersInsights: null,
  allProvidersHistory: null,
  providerVisibility: {},
  providerSettings: {},
  providerEnvDefaults: {},
  // Dashboard header tab order + custom display names (Settings → Providers)
  dashboardProvidersOrder: [],
  dashboardProviderLabels: {},
  menubarCapabilities: null,
  menubarProviderOrder: [],
  menubarProviders: [],
  menubarVisibleProviders: [],
  menubarStatusDisplay: { mode: 'multi_provider', selected_quotas: [] },
  currentRequestSeq: 0,
  insightsRequestSeq: 0,
  historyRequestSeq: 0,
  cyclesRequestSeq: 0,
  sessionsRequestSeq: 0,
  overviewRequestSeq: 0,
  apiIntegrationsCurrent: null,
  apiIntegrationsHistory: null,
  apiIntegrationsHealth: null,
  apiIntegrationsVisibility: { dashboard: true },
  apiIntegrationsSelectedMetric: 'tokenPerCall',
  apiIntegrationsActiveWindow: '8d',
};
