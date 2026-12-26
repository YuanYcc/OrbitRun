import { fetchAccountsOverview, syncAccountsOverviewLayout } from './accounts/overview.js';
import { providerParam } from './accounts/params.js';
import { API_BASE, authFetch } from './api/http.js';
import { requestAccountChanged, requestAccountFor } from './charts/status.js';
import { renderAllProvidersView } from './combined/view.js';
import { reportDashboardError } from './errors.js';
import { renderAPIIntegrationsCards, renderAPIIntegrationsHealth } from './integrations/health.js';
import { renderAPIIntegrationsInsights } from './integrations/insights.js';
import {
  alibabaCanRenderPayload,
  alibabaQuotaSetsMatch,
  alibabaShowReadError,
  renderAlibabaQuotaCards,
  updateAlibabaCard,
} from './providers/alibaba.js';
import { renderAnthropicQuotaCards, updateAnthropicCard } from './providers/anthropic.js';
import {
  renderAntigravityQuotaCards,
  updateAntigravityCard,
  updateAntigravitySourceBadge,
} from './providers/antigravity.js';
import { isBalanceProvider, renderBalanceCards } from './providers/balance.js';
import { fetchCodexUsage } from './providers/codex-usage.js';
import { commandCodeQuotaSetsMatch, renderCommandCodeQuotaCards, updateCommandCodeCard } from './providers/command-code.js';
import { renderCopilotQuotaCards, updateCopilotCard } from './providers/copilot.js';
import { renderCursorQuotaCards } from './providers/cursor.js';
import { renderGeminiQuotaCards, updateGeminiCard } from './providers/gemini.js';
import { renderGrokQuotaCards, updateGrokQuotaCards } from './providers/grok.js';
import { renderKimiQuotaCards, updateKimiQuotaCards } from './providers/kimi.js';
import { renderMiniMaxQuotaCards, updateMiniMaxCard } from './providers/minimax.js';
import { renderMistralCards } from './providers/mistral.js';
import { museQuotaSetsMatch, renderMuseQuotaCards, updateMuseCard } from './providers/muse.js';
import {
  ollamaQuotaSetsMatch,
  renderOllamaModelBreakdown,
  renderOllamaQuotaCards,
  updateOllamaCard,
} from './providers/ollama.js';
import { openCodeQuotaSetsMatch, renderOpenCodeQuotaCards, updateOpenCodeCard } from './providers/opencode.js';
import { renderOpenRouterCard, updateOpenRouterCard } from './providers/openrouter.js';
import { updateCard } from './providers/standard.js';
import { renderZenmuxCards } from './providers/zenmux.js';
import { sortQuotaKeysForProvider } from './quotas/order.js';
import { State, getCurrentProvider, isAccountsOverviewMode } from './state.js';
import { updateAnthropicSessionHeaders } from './tables/anthropic.js';
import { setLastUpdated } from './time/format.js';

export async function fetchCurrent() {
  const requestProvider = getCurrentProvider();
  const requestAccount = requestAccountFor(requestProvider);
  const requestSeq = (State.currentRequestSeq || 0) + 1;
  State.currentRequestSeq = requestSeq;

  syncAccountsOverviewLayout();
  if (isAccountsOverviewMode(requestProvider)) {
    await fetchAccountsOverview(requestProvider, requestSeq);
    return;
  }

  try {
    if (requestProvider === 'api-integrations') {
      const [currentRes, healthRes] = await Promise.all([
        authFetch(`${API_BASE}/api/api-integrations/current`),
        authFetch(`${API_BASE}/api/api-integrations/health`)
      ]);
      if (!currentRes.ok || !healthRes.ok) throw new Error('Failed to fetch API integrations');
      const [currentData, healthData] = await Promise.all([currentRes.json(), healthRes.json()]);

      requestAnimationFrame(() => {
        if (State.currentRequestSeq !== requestSeq) return;
        if (getCurrentProvider() !== requestProvider) return;
        State.apiIntegrationsCurrent = currentData;
        State.apiIntegrationsHealth = healthData;
        renderAPIIntegrationsCards();
        renderAPIIntegrationsHealth();
        renderAPIIntegrationsInsights();

        setLastUpdated();
        const statusDot = document.getElementById('status-dot');
        if (statusDot) statusDot.classList.remove('stale');
      });
      return;
    }

    const res = await authFetch(`${API_BASE}/api/current?${providerParam()}`);
    if (!res.ok) throw new Error('Failed to fetch');
    const data = await res.json();

    let apiIntegrationsCurrentData = null;
    let apiIntegrationsHealthData = null;
    if (requestProvider === 'both' && State.apiIntegrationsVisibility?.dashboard !== false) {
      try {
        const [apiIntegrationsCurrentRes, apiIntegrationsHealthRes] = await Promise.all([
          authFetch(`${API_BASE}/api/api-integrations/current`),
          authFetch(`${API_BASE}/api/api-integrations/health`)
        ]);
        if (apiIntegrationsCurrentRes.ok) apiIntegrationsCurrentData = await apiIntegrationsCurrentRes.json();
        if (apiIntegrationsHealthRes.ok) apiIntegrationsHealthData = await apiIntegrationsHealthRes.json();
      } catch (e) {
        reportDashboardError('fetchCurrent', e);
      }
    }

    requestAnimationFrame(() => {
      if (State.currentRequestSeq !== requestSeq) return;
      if (getCurrentProvider() !== requestProvider) return;
      if (requestAccountChanged(requestProvider, requestAccount)) return;

      const provider = requestProvider;
      if (provider === 'both') {
        if (apiIntegrationsCurrentData || apiIntegrationsHealthData) {
          data.apiIntegrations = { current: apiIntegrationsCurrentData || {}, health: apiIntegrationsHealthData || null };
          State.apiIntegrationsCurrent = apiIntegrationsCurrentData || {};
          State.apiIntegrationsHealth = apiIntegrationsHealthData || null;
        }
        State.allProvidersCurrent = data;
        renderAllProvidersView();
      } else if (provider === 'copilot') {
        // Copilot response: { capturedAt: ..., quotas: [...] }
        if (data.quotas) {
          const container = document.getElementById('quota-grid-copilot');
          if (container && container.children.length === 0) {
            renderCopilotQuotaCards(data.quotas, 'quota-grid-copilot');
          }
          data.quotas.forEach(q => updateCopilotCard(q));
        }
      } else if (provider === 'anthropic') {
        // Anthropic response: { capturedAt: ..., quotas: [...] }
        if (data.quotas) {
          const container = document.getElementById('quota-grid-anthropic');
          // Rebuild when the set of quotas changed: another Claude login was
          // picked, or a plan quota (Weekly Fable) appeared or went away.
          // Updating in place would keep the old account's cards.
          const rendered = container ? [...container.querySelectorAll('.quota-card[data-quota]')].map(c => c.dataset.quota).sort().join(',') : '';
          const incoming = data.quotas.map(q => q.name).sort().join(',');
          if (container && (container.children.length === 0 || rendered !== incoming)) {
            renderAnthropicQuotaCards(data.quotas, 'quota-grid-anthropic');
          }
          data.quotas.forEach(q => updateAnthropicCard(q));
          // Store quota names for session table headers using Anthropic display order.
          if (State.anthropicSessionQuotas.length === 0) {
            State.anthropicSessionQuotas = sortQuotaKeysForProvider(data.quotas.map(q => q.name), 'anthropic').slice(0, 3);
            updateAnthropicSessionHeaders();
          }
        }
      } else if (provider === 'codex') {
        fetchCodexUsage({ mode: 'codex', data });
      } else if (provider === 'antigravity') {
        // Antigravity response: { capturedAt: ..., quotas: [...], source: 'cli'|'ide' }
        if (data.quotas) {
          const container = document.getElementById('quota-grid-antigravity');
          // The card set (count and ids) changes when the source switches between
          // IDE groups and CLI buckets, so re-render whenever the ids don't match.
          const existingIds = container ? [...container.children].map(c => c.dataset.quota).join(',') : '';
          const incomingIds = data.quotas.map(q => q.modelId).join(',');
          if (container && (container.children.length === 0 || existingIds !== incomingIds)) {
            renderAntigravityQuotaCards(data.quotas, 'quota-grid-antigravity');
          }
          data.quotas.forEach(q => updateAntigravityCard(q));
          updateAntigravitySourceBadge(data.source);
        }
      } else if (provider === 'minimax') {
        if (data.quotas) {
          const container = document.getElementById('quota-grid-minimax');
          // Force a fresh render when leaving the all-accounts overview (the grid
          // still holds overview cards, whose count can coincidentally match).
          const hasOverviewCards = container && container.querySelector('.account-overview-card');
          if (container && (hasOverviewCards || container.children.length !== data.quotas.length || container.children.length === 0)) {
            renderMiniMaxQuotaCards(data.quotas, 'quota-grid-minimax');
          } else {
            data.quotas.forEach(q => updateMiniMaxCard(q));
          }
        }
      } else if (provider === 'gemini') {
        if (data.quotas) {
          const container = document.getElementById('quota-grid-gemini');
          if (container && container.children.length === 0) {
            renderGeminiQuotaCards(data.quotas, 'quota-grid-gemini');
          }
          data.quotas.forEach(q => updateGeminiCard(q));
        }
      } else if (provider === 'cursor') {
        if (data.quotas) {
          renderCursorQuotaCards(data.quotas || [], 'quota-grid-cursor', data.credentialWritesPending);
        }
      } else if (provider === 'openrouter') {
        if (data.credits) {
          const container = document.getElementById('quota-grid-openrouter');
          if (container && container.children.length === 0) {
            renderOpenRouterCard(data.credits, 'quota-grid-openrouter');
          } else {
            updateOpenRouterCard(data.credits);
          }
        }
      } else if (provider === 'grok') {
        const container = document.getElementById('quota-grid-grok');
        if (container) {
          if (container.children.length === 0) {
            renderGrokQuotaCards(data.quotas || [], 'quota-grid-grok');
          } else {
            updateGrokQuotaCards(data.quotas || [], 'quota-grid-grok');
          }
        }
      } else if (provider === 'kimi') {
        const container = document.getElementById('quota-grid-kimi');
        if (container) {
          if (container.children.length === 0) {
            renderKimiQuotaCards(data.quotas || [], 'quota-grid-kimi');
          } else {
            updateKimiQuotaCards(data.quotas || [], 'quota-grid-kimi');
          }
        }
      } else if (provider === 'mistral') {
        renderMistralCards(data);
      } else if (provider === 'opencode') {
        if (data.quotas) {
          const container = document.getElementById('quota-grid-opencode');
          if (container && !openCodeQuotaSetsMatch(container, data.quotas)) {
            renderOpenCodeQuotaCards(data.quotas, 'quota-grid-opencode');
          }
          if (Array.isArray(data.quotas) && data.quotas.length > 0) {
            data.quotas.forEach(q => updateOpenCodeCard(q));
          }
        }

      } else if (provider === 'ollama') {
        if (data.quotas) {
          const container = document.getElementById('quota-grid-ollama');
          if (container && !ollamaQuotaSetsMatch(container, data.quotas)) {
            renderOllamaQuotaCards(data.quotas, 'quota-grid-ollama');
          }
          if (Array.isArray(data.quotas) && data.quotas.length > 0) {
            data.quotas.forEach(q => updateOllamaCard(q));
          }
        }
        renderOllamaModelBreakdown(data.models || [], 'ollama-model-breakdown', data.modelsRange);

      } else if (provider === 'muse') {
        if (data.quotas) {
          const container = document.getElementById('quota-grid-muse');
          if (container && !museQuotaSetsMatch(container, data.quotas)) {
            renderMuseQuotaCards(data.quotas, 'quota-grid-muse');
          }
          if (Array.isArray(data.quotas) && data.quotas.length > 0) {
            data.quotas.forEach(q => updateMuseCard(q));
          }
          // Polling pauses while a muse CLI is live so the probe cannot
          // rate-limit that session. Surface it as a hover tooltip and a
          // styling hook rather than inline text.
          if (container) {
            if (data.cliActive) {
              container.dataset.cliPaused = 'true';
              container.title = data.pausedReason || 'Paused: a live muse CLI is running.';
            } else {
              delete container.dataset.cliPaused;
              container.removeAttribute('title');
            }
          }
        }

      } else if (provider === 'zenmux') {
        renderZenmuxCards(data, 'quota-grid-zenmux');
      } else if (provider === 'commandcode') {
        if (data.quotas) {
          const container = document.getElementById('quota-grid-commandcode');
          if (container && !commandCodeQuotaSetsMatch(container, data.quotas)) {
            renderCommandCodeQuotaCards(data.quotas, 'quota-grid-commandcode');
          }
          if (Array.isArray(data.quotas) && data.quotas.length > 0) {
            data.quotas.forEach(q => updateCommandCodeCard(q));
          }
        }
      } else if (provider === 'alibaba') {
        // A failed storage read (readOK false) leaves whatever was rendered in
        // place: never blank the grid on a refresh error. On the very first
        // load there is nothing to keep, so say the read failed instead of
        // leaving a silent empty panel. The empty state is only for a
        // successful read with no data.
        if (alibabaCanRenderPayload(data)) {
          const container = document.getElementById('quota-grid-alibaba');
          if (container && !alibabaQuotaSetsMatch(container, data.quotas)) {
            renderAlibabaQuotaCards(data.quotas, 'quota-grid-alibaba');
          }
          if (Array.isArray(data.quotas) && data.quotas.length > 0) {
            data.quotas.forEach(q => updateAlibabaCard(q));
          }
        } else if (data && data.readOK === false) {
          alibabaShowReadError('quota-grid-alibaba');
        }

      } else if (isBalanceProvider(provider)) {
        renderBalanceCards(provider, data.balance, `quota-grid-${provider}`);

      } else if (provider === 'zai') {
        updateCard('tokensLimit', data.tokensLimit);
        updateCard('timeLimit', data.timeLimit);
        updateCard('toolCalls', data.toolCalls);
      } else {
        updateCard('subscription', data.subscription);
        updateCard('search', data.search);
        updateCard('toolCalls', data.toolCalls);
      }

      setLastUpdated();

      const statusDot = document.getElementById('status-dot');
      if (statusDot) statusDot.classList.remove('stale');

    });
  } catch (err) {
    // fetch error - cards show fallback state
    if (State.currentRequestSeq !== requestSeq) return;
    const statusDot = document.getElementById('status-dot');
    if (statusDot) statusDot.classList.add('stale');
  }
}
