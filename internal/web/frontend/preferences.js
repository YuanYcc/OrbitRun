import { reportDashboardError } from './errors.js';
import { State } from './state.js';

// ── Persistence ──

export function loadHiddenQuotas() {
  try {
    const stored = localStorage.getItem('onwatch-hidden-quotas');
    if (stored) {
      State.hiddenQuotas = new Set(JSON.parse(stored));
    }
  } catch (e) {
    // silent - localStorage read failure is non-critical
    State.hiddenQuotas = new Set();
  }
}

// ── Provider Persistence ──

export function loadDefaultProvider() {
  try {
    return localStorage.getItem('onwatch-default-provider') || '';
  } catch (e) {
    return '';
  }
}

export function saveDefaultProvider(provider) {
  try {
    localStorage.setItem('onwatch-default-provider', provider);
  } catch (e) {
    reportDashboardError('saveDefaultProvider', e);
  }
}
