import { API_BASE, authFetch } from '../api/http.js';
import { getSettingsData, invalidateSettingsData } from '../api/settings.js';
import { renderAllProvidersView } from '../combined/view.js';
import { reportDashboardError } from '../errors.js';
import { State, getCurrentProvider } from '../state.js';

// ── Insight Visibility (DB-persisted) ──

// Cross-provider insight correlation map (mirrors backend)
const insightCorrelations = [
  ['cycle_utilization', 'token_budget'],
  ['tool_share', 'tool_breakdown'],
  ['trend', 'trend_24h'],
  ['weekly_pace', 'usage_7d'],
];

// Expand a set of hidden keys with all correlated keys
export function expandCorrelatedKeys(keys) {
  const expanded = new Set(keys);
  for (const group of insightCorrelations) {
    if (group.some(k => expanded.has(k))) {
      group.forEach(k => expanded.add(k));
    }
  }
  return expanded;
}

// Get all correlated keys for a given key (returns array including the key itself)
function getCorrelatedKeys(key) {
  const related = [key];
  for (const group of insightCorrelations) {
    if (group.includes(key)) {
      group.forEach(k => { if (!related.includes(k)) related.push(k); });
    }
  }
  return related;
}

export async function loadHiddenInsights() {
  try {
    const data = await getSettingsData();
    if (data) {
      if (data.hidden_insights && Array.isArray(data.hidden_insights)) {
        State.hiddenInsights = new Set(data.hidden_insights);
      }
      if (data.provider_visibility && typeof data.provider_visibility === 'object') {
        State.providerVisibility = data.provider_visibility;
      } else {
        State.providerVisibility = {};
      }
      if (data.api_integrations_visibility && typeof data.api_integrations_visibility === 'object') {
        State.apiIntegrationsVisibility = data.api_integrations_visibility;
      } else {
        State.apiIntegrationsVisibility = { dashboard: true };
      }

      if (getCurrentProvider() === 'both' && (State.allProvidersCurrent || State.allProvidersInsights || State.allProvidersHistory)) {
        renderAllProvidersView();
      }
    }
  } catch (e) {
    reportDashboardError('loadHiddenInsights', e);
  }
}

export async function saveHiddenInsights() {
  try {
    invalidateSettingsData();
    await authFetch(`${API_BASE}/api/settings`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ hidden_insights: [...State.hiddenInsights] })
    });
  } catch (e) {
    reportDashboardError('saveHiddenInsights', e);
  }
}

export async function toggleInsightVisibility(key) {
  const related = getCorrelatedKeys(key);
  const isHidden = State.hiddenInsights.has(key);
  related.forEach(k => {
    if (isHidden) State.hiddenInsights.delete(k);
    else State.hiddenInsights.add(k);
  });
  await saveHiddenInsights();
  document.dispatchEvent(new Event('orbitrun:insights-change')); // Re-fetch (backend will filter)
}
