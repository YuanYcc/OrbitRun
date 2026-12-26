import { API_BASE, authFetch } from '../api/http.js';
import { reportDashboardError } from '../errors.js';
import {
  createAlibabaProviderSection,
  createCodexProviderSection,
  createMiniMaxProviderSection,
} from './accounts.js';
import { createAPIIntegrationsToggleRow, createProviderToggleRow } from './toggles.js';
import { State } from '../state.js';

export async function populateProviderToggles(visibility) {
  const container = document.getElementById('provider-toggles');
  if (!container) return;
  const baseVisibility = visibility && typeof visibility === 'object' ? visibility : {};
  if (!State.providerVisibility || typeof State.providerVisibility !== 'object') {
    State.providerVisibility = {};
  }
  Object.assign(State.providerVisibility, baseVisibility);

  container.textContent = '';

  let providers = [];
  try {
    const res = await authFetch(`${API_BASE}/api/providers/status`);
    if (res.ok) {
      const data = await res.json();
      providers = Array.isArray(data.providers) ? data.providers : [];
    }
  } catch (e) {
    reportDashboardError('populateProviderToggles', e);
  }

  if (providers.length === 0) {
    providers = [
      { key: 'anthropic', name: 'Anthropic', description: 'Claude Code usage tracking', configured: false, autoDetectable: true, pollingEnabled: true, dashboardVisible: true, isPolling: false },
      { key: 'synthetic', name: 'Synthetic', description: 'Synthetic API quota monitoring', configured: false, autoDetectable: false, pollingEnabled: true, dashboardVisible: true, isPolling: false },
      { key: 'zai', name: 'Z.ai', description: 'Z.ai API usage tracking', configured: false, autoDetectable: false, pollingEnabled: true, dashboardVisible: true, isPolling: false },
      { key: 'copilot', name: 'Copilot', description: 'GitHub Copilot premium request tracking', configured: false, autoDetectable: false, pollingEnabled: true, dashboardVisible: true, isPolling: false },
      { key: 'codex', name: 'Codex', description: 'OpenAI Codex usage tracking', configured: false, autoDetectable: true, pollingEnabled: true, dashboardVisible: true, isPolling: false },
      { key: 'antigravity', name: 'Antigravity', description: 'Antigravity model usage tracking', configured: false, autoDetectable: true, pollingEnabled: true, dashboardVisible: true, isPolling: false },
      { key: 'minimax', name: 'MiniMax', description: 'MiniMax Coding Plan usage tracking', configured: false, autoDetectable: false, pollingEnabled: true, dashboardVisible: true, isPolling: false },
      { key: 'gemini', name: 'Gemini', description: 'Google Gemini CLI quota tracking', configured: false, autoDetectable: true, pollingEnabled: true, dashboardVisible: true, isPolling: false },
    ];
  }

  let apiIntegrationsHealth = null;
  try {
    const res = await authFetch(`${API_BASE}/api/api-integrations/health`);
    if (res.ok) {
      apiIntegrationsHealth = await res.json();
      State.apiIntegrationsHealth = apiIntegrationsHealth;
    }
  } catch (e) {
    reportDashboardError('populateProviderToggles', e);
  }

  const providerByKey = new Map(providers.map(p => [p.key, p]));
  const codexStatus = providerByKey.get('codex') || null;
  const minimaxStatus = providerByKey.get('minimax') || null;
  const alibabaStatus = providerByKey.get('alibaba') || null;

  // Providers that are not set up yet are not actionable here, and there are
  // usually more of them than configured ones, so they collapse into a
  // disclosure at the end of the list rather than burying the live providers.
  const unconfiguredGroup = document.createElement('details');
  unconfiguredGroup.className = 'provider-unconfigured';
  let unconfiguredCount = 0;

  providers
    .filter(p => p.key !== 'codex' && p.key !== 'minimax' && p.key !== 'alibaba')
    .forEach((p) => {
      const vis = baseVisibility[p.key] || {
        polling: p.pollingEnabled !== false,
        dashboard: p.dashboardVisible !== false
      };
      const configured = p.configured !== false;
      const row = createProviderToggleRow({
        key: p.key,
        name: p.name,
        desc: p.description,
        vis,
        configured,
        autoDetectable: !!p.autoDetectable,
        isPolling: !!p.isPolling
      });
      // Auto-detectable providers can start reporting without being configured,
      // so treat anything currently polling as live.
      if (configured || p.isPolling) {
        container.appendChild(row);
      } else {
        unconfiguredGroup.appendChild(row);
        unconfiguredCount += 1;
      }
    });

  // Codex: always ONE card with sub-profiles listed inside
  let codexSection = null;
  try {
    const res = await authFetch(`${API_BASE}/api/codex/profiles`);
    if (res.ok) {
      const data = await res.json();
      const profiles = Array.isArray(data.profiles) ? data.profiles : [];
      codexSection = createCodexProviderSection(profiles, codexStatus, baseVisibility);
    }
  } catch (e) {
    reportDashboardError('populateProviderToggles', e);
  }

  if (codexSection) {
    container.appendChild(codexSection);
  } else {
    // fallback single row
    const fallbackCodex = codexStatus || {
      key: 'codex',
      name: 'Codex',
      description: 'OpenAI Codex usage tracking',
      configured: false,
      autoDetectable: true,
      pollingEnabled: true,
      dashboardVisible: true,
      isPolling: false
    };
    const vis = baseVisibility.codex || {
      polling: fallbackCodex.pollingEnabled !== false,
      dashboard: fallbackCodex.dashboardVisible !== false
    };
    container.appendChild(createProviderToggleRow({
      key: 'codex',
      name: fallbackCodex.name || 'Codex',
      desc: fallbackCodex.description || 'OpenAI Codex usage tracking',
      vis,
      configured: fallbackCodex.configured !== false,
      autoDetectable: !!fallbackCodex.autoDetectable,
      isPolling: !!fallbackCodex.isPolling
    }));
  }

  // MiniMax: similar to Codex - ONE card with sub-accounts listed inside
  let minimaxSection = null;
  try {
    const res = await authFetch(`${API_BASE}/api/minimax/accounts`);
    if (res.ok) {
      const data = await res.json();
      const accounts = Array.isArray(data.accounts) ? data.accounts : [];
      minimaxSection = createMiniMaxProviderSection(accounts, minimaxStatus, baseVisibility);
    }
  } catch (e) {
    reportDashboardError('populateProviderToggles', e);
  }

  if (minimaxSection) {
    container.appendChild(minimaxSection);
  } else {
    const fallbackMinimax = minimaxStatus || {
      key: 'minimax',
      name: 'MiniMax',
      description: 'MiniMax Coding Plan usage tracking',
      configured: false,
      autoDetectable: false,
      pollingEnabled: true,
      dashboardVisible: true,
      isPolling: false
    };
    const vis = baseVisibility.minimax || {
      polling: fallbackMinimax.pollingEnabled !== false,
      dashboard: fallbackMinimax.dashboardVisible !== false
    };
    container.appendChild(createProviderToggleRow({
      key: 'minimax',
      name: fallbackMinimax.name || 'MiniMax',
      desc: fallbackMinimax.description || 'MiniMax Coding Plan usage tracking',
      vis,
      configured: fallbackMinimax.configured !== false,
      autoDetectable: false,
      isPolling: !!fallbackMinimax.isPolling
    }));
  }

  // Alibaba (multi-account, like MiniMax) - ONE card with sub-accounts listed inside
  let alibabaSection = null;
  try {
    const res = await authFetch(`${API_BASE}/api/alibaba/accounts`);
    if (res.ok) {
      const data = await res.json();
      const accounts = Array.isArray(data.accounts) ? data.accounts : [];
      alibabaSection = createAlibabaProviderSection(accounts, alibabaStatus, baseVisibility);
    }
  } catch (e) {
    reportDashboardError('populateProviderToggles', e);
  }

  if (alibabaSection) {
    container.appendChild(alibabaSection);
  } else {
    const fallbackAlibaba = alibabaStatus || {
      key: 'alibaba',
      name: 'Alibaba Token Plan',
      description: 'Alibaba Token Plan usage tracking',
      configured: false,
      autoDetectable: false,
      pollingEnabled: true,
      dashboardVisible: true,
      isPolling: false
    };
    const vis = baseVisibility.alibaba || {
      polling: fallbackAlibaba.pollingEnabled !== false,
      dashboard: fallbackAlibaba.dashboardVisible !== false
    };
    container.appendChild(createProviderToggleRow({
      key: 'alibaba',
      name: fallbackAlibaba.name || 'Alibaba Token Plan',
      desc: fallbackAlibaba.description || 'Alibaba Token Plan usage tracking',
      vis,
      configured: fallbackAlibaba.configured !== false,
      autoDetectable: false,
      isPolling: !!fallbackAlibaba.isPolling
    }));
  }

  container.appendChild(createAPIIntegrationsToggleRow(State.apiIntegrationsVisibility || { dashboard: true }, apiIntegrationsHealth));

  if (unconfiguredCount > 0) {
    const summary = document.createElement('summary');
    summary.textContent = `Not configured (${unconfiguredCount})`;
    unconfiguredGroup.prepend(summary);
    container.appendChild(unconfiguredGroup);
  }
}
