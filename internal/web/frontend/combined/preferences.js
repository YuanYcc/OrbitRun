import { reportDashboardError } from '../errors.js';
import { State } from '../state.js';

export function sanitizeProviderCardKey(value) {
  return String(value || '')
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

export function loadProviderCardCollapseState() {
  try {
    const raw = localStorage.getItem('onwatch-provider-card-collapsed');
    return raw ? JSON.parse(raw) : {};
  } catch (e) {
    return {};
  }
}

export function saveProviderCardCollapseState(state) {
  try {
    localStorage.setItem('onwatch-provider-card-collapsed', JSON.stringify(state));
  } catch (e) {
    reportDashboardError('saveProviderCardCollapseState', e);
  }
}

export function isProviderTelemetryEnabled(provider, accountID) {
  const visibility = State.providerVisibility && typeof State.providerVisibility === 'object'
    ? State.providerVisibility
    : {};

  if ((provider === 'codex' || provider === 'minimax' || provider === 'alibaba') && accountID != null) {
    const accountKey = `${provider}:${accountID}`;
    const accountVis = visibility[accountKey];
    if (accountVis && typeof accountVis === 'object' && accountVis.polling === false) {
      return false;
    }
  }

  const providerVis = visibility[provider];
  if (providerVis && typeof providerVis === 'object' && providerVis.polling === false) {
    return false;
  }
  return true;
}
