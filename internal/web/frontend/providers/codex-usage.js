import { API_BASE, authFetch } from '../api/http.js';
import { requestAccountFor } from '../charts/status.js';
import { reportDashboardError } from '../errors.js';
import {
  codexResetCreditsKey,
  codexResetCreditsKeyFromData,
  renderCodexAccountSections,
  renderCodexQuotaCards,
  syncCodexAutoStartBadges,
  updateCodexCard,
} from './codex.js';
import { filterCodexQuotasForPlan, setCodexPlanType, updateCodexSessionHeaders } from '../quotas/codex.js';
import { State, getCurrentProvider } from '../state.js';
import { syncCodexOverviewControls } from '../tables/overview.js';

export async function fetchCodexUsage(options = {}) {
  const mode = options.mode || getCurrentProvider();
  let payload = options.data || null;

  try {
    if (mode === 'both') {
      let accounts = [];
      if (Array.isArray(payload)) {
        accounts = payload;
      } else if (payload && Array.isArray(payload.accounts)) {
        accounts = payload.accounts;
      } else {
        const res = await authFetch(`${API_BASE}/api/codex/accounts/usage`);
        if (!res.ok) throw new Error('Failed to fetch Codex account usage');
        const data = await res.json();
        accounts = Array.isArray(data.accounts) ? data.accounts : [];
      }
      renderCodexAccountSections(accounts);
      syncCodexAutoStartBadges();
      return;
    }

    if (!payload || !Array.isArray(payload.quotas)) {
      const accountID = State.codexAccount || 1;
      const res = await authFetch(`${API_BASE}/api/codex/usage?account=${encodeURIComponent(accountID)}`);
      if (!res.ok) throw new Error('Failed to fetch Codex usage');
      payload = await res.json();
    }

    const planChanged = setCodexPlanType(payload.planType);

    const visibleQuotas = filterCodexQuotasForPlan(payload.quotas, State.codexPlanType);
    State.lastCodexView = {payload, account: requestAccountFor('codex')};
    const nextQuotaNames = visibleQuotas.map(q => q.name);
    const prevQuotaNames = Array.isArray(State.codexQuotaNames) ? State.codexQuotaNames : [];
    const quotaNamesChanged = nextQuotaNames.length !== prevQuotaNames.length ||
      nextQuotaNames.some((name, idx) => name !== prevQuotaNames[idx]);
    if (quotaNamesChanged) {
      State.codexQuotaNames = nextQuotaNames;
    }
    if (planChanged || quotaNamesChanged) {
      syncCodexOverviewControls();
    }
    if (quotaNamesChanged) {
      updateCodexSessionHeaders();
    }

    const container = document.getElementById('quota-grid-codex');
    if (!container) return;

    const renderedCount = container.querySelectorAll('.quota-card.codex-card').length;
    const sourceNote = payload.usageSourceNote || '';
    const sourceNoteChanged = (container.querySelector('.codex-usage-source-note')?.textContent || '') !== sourceNote;
    const pausedChanged = (container.querySelector('.codex-paused-dot') != null) !== Boolean(payload.paused);
    const staleChanged = (container.querySelector('.quota-card.stale-card') != null) !== Boolean(payload.isStale);
    const resetsChanged = codexResetCreditsKey(container) !== codexResetCreditsKeyFromData(payload.resetCredits);
    if (container.children.length === 0 || renderedCount !== visibleQuotas.length || planChanged || quotaNamesChanged || sourceNoteChanged || pausedChanged || staleChanged || resetsChanged) {
      renderCodexQuotaCards(visibleQuotas, 'quota-grid-codex', State.codexPlanType, payload.usageSourceNote, payload);
    }

    visibleQuotas.forEach(q => updateCodexCard(q));
    // Ensure the Auto-start badge matches settings even when cards were rendered
    // before provider settings loaded (only in-place value updates run after).
    syncCodexAutoStartBadges();
  } catch (err) {
    reportDashboardError('fetchCodexUsage', err);
  }
}
