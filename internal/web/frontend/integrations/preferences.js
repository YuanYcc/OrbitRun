import { reportDashboardError } from '../errors.js';
import { State } from '../state.js';

const apiIntegrationsMetricOptions = new Set([
  'tokenPerCall',
  'requestCount',
  'accumulatedTokens',
  'totalCostUsd',
  'totalTokens',
]);

export function normalizeAPIIntegrationsMetric(metric) {
  const value = String(metric || '').trim();
  return apiIntegrationsMetricOptions.has(value) ? value : 'tokenPerCall';
}

export function loadAPIIntegrationsPreferences() {
  try {
    const metric = localStorage.getItem('onwatch-api-integrations-metric');
    State.apiIntegrationsSelectedMetric = normalizeAPIIntegrationsMetric(metric);
    const activeWindow = localStorage.getItem('onwatch-api-integrations-active-window');
    // Only accept a window the selector offers: the "Active Integrations (...)"
    // label prints this value while parseAPIIntegrationsWindow falls back to 8d.
    if (API_INTEGRATIONS_ACTIVE_WINDOWS.includes(activeWindow)) {
      State.apiIntegrationsActiveWindow = activeWindow;
    }
  } catch (e) {
    reportDashboardError('loadAPIIntegrationsPreferences', e);
  }
}

export function saveAPIIntegrationsMetric(metric) {
  try {
    localStorage.setItem('onwatch-api-integrations-metric', normalizeAPIIntegrationsMetric(metric));
  } catch (e) {
    reportDashboardError('saveAPIIntegrationsMetric', e);
  }
}

export function saveAPIIntegrationsActiveWindow(value) {
  try {
    localStorage.setItem('onwatch-api-integrations-active-window', value);
  } catch (e) {
    reportDashboardError('saveAPIIntegrationsActiveWindow', e);
  }
}

const API_INTEGRATIONS_ACTIVE_WINDOWS = ['24h', '3d', '8d', '30d'];

export function parseAPIIntegrationsWindow(value = State.apiIntegrationsActiveWindow) {
  switch (value) {
    case '24h':
      return 24 * 60 * 60 * 1000;
    case '3d':
      return 3 * 24 * 60 * 60 * 1000;
    case '30d':
      return 30 * 24 * 60 * 60 * 1000;
    case '8d':
    default:
      return 8 * 24 * 60 * 60 * 1000;
  }
}
