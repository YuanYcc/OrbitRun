import { bothProviderNames } from '../combined/names.js';
import { toTitleCase } from '../format.js';
import { State, getCurrentProvider } from '../state.js';

// historyBodyError reports why a successful HTTP response still cannot be
// charted. An empty array is a real empty range, not an error.
export function historyBodyError(provider, data) {
  if (data == null || typeof data !== 'object') return 'invalid body';
  if (data.error) return String(data.error);
  if (provider === 'both') {
    return Array.isArray(data) ? 'invalid body' : '';
  }
  if (provider === 'antigravity') {
    if (Array.isArray(data) || (!Array.isArray(data.labels) && !Array.isArray(data.datasets))) return 'invalid body';
    return '';
  }
  return Array.isArray(data) ? '' : 'invalid body';
}

export function warnHistoryFailure(provider, range, reason, status) {
  console.warn('[OrbitRun] history fetch failed', { provider, range, status, reason });
}

// ── Chart staleness ──
// A failed history fetch keeps the lines already drawn. That is only honest
// while the drawn lines belong to the provider, account and range now selected.
// Anything else gets an amber hollow dot so the old data is visibly stale.

// requestAccountFor is the account a request is made for, for providers whose
// page shows one account at a time. A response that arrives after the user
// switched account is dropped (requestAccountChanged) rather than drawn under
// the new account's name.
export function requestAccountFor(provider) {
  if (provider === 'codex') return State.codexAccount;
  if (provider === 'anthropic') return State.anthropicAccount;
  return null;
}

export function requestAccountChanged(provider, account) {
  if (provider !== 'codex' && provider !== 'anthropic') return false;
  return requestAccountFor(provider) !== account;
}

function chartAccountKey(provider) {
  if (provider === 'codex') return State.codexAccount == null ? null : State.codexAccount;
  if (provider === 'anthropic') return State.anthropicAccount == null ? null : State.anthropicAccount;
  if (provider === 'minimax') return State.minimaxAccount == null ? null : State.minimaxAccount;
  if (provider === 'alibaba') return State.alibabaAccount == null ? null : State.alibabaAccount;
  return null;
}

export function chartAccountLabel(provider) {
  return chartAccountLabelFor(provider, chartAccountKey(provider));
}

// chartAccountLabelFor names an explicit account id, for failures that belong
// to a different account than the one the chart still shows.
function chartAccountLabelFor(provider, account) {
  if (account == null || account === 'all') return account === 'all' ? 'All accounts' : '';
  if (provider === 'anthropic') {
    const login = (State.anthropicAccounts || []).find(a => String(a.accountId) === String(account));
    return (login && login.label) || `Account ${account}`;
  }
  const list = provider === 'codex'
    ? (State.codexProfiles || [])
    : (provider === 'minimax' ? (State.minimaxAccounts || []) : (provider === 'alibaba' ? (State.alibabaAccounts || []) : []));
  const match = list.find(item => String(item.id) === String(account));
  if (match) return match.name || match.accountName || `Account ${account}`;
  return `Account ${account}`;
}

function chartProviderLabel(provider) {
  return bothProviderNames[provider] || toTitleCase(provider);
}

export function chartStaleMark() {
  const existing = document.getElementById('chart-stale-dot');
  if (existing) return existing;
  const host = document.querySelector('.chart-section .chart-controls')
    || document.querySelector('.chart-section .section-header')
    || document.querySelector('.chart-container');
  if (!host || typeof document.createElement !== 'function') return null;
  const mark = document.createElement('span');
  mark.id = 'chart-stale-dot';
  mark.className = 'chart-stale-dot';
  mark.setAttribute('role', 'img');
  host.appendChild(mark);
  return mark;
}

function clearChartStale() {
  const mark = document.getElementById('chart-stale-dot');
  if (!mark) return;
  mark.classList.remove('stale');
  mark.removeAttribute('title');
  mark.removeAttribute('aria-label');
}

function markChartStale(reason) {
  if (!reason) return;
  const mark = chartStaleMark();
  if (!mark) return;
  mark.classList.add('stale');
  mark.setAttribute('title', reason);
  mark.setAttribute('aria-label', reason);
}
// The rendered key lives on the chart itself, so destroying the chart also
// drops the claim that its lines match the current selection.
export function recordChartRendered(provider, range) {
  if (!State.chart) return;
  State.chart.renderKey = {
    provider,
    account: chartAccountKey(provider),
    accountLabel: chartAccountLabel(provider),
    range,
    lastSuccessAt: Date.now(),
  };
  clearChartStale();
}

export function historyRequestIsCurrent(provider, account, range, seq) {
  if (State.historyRequestSeq !== seq) return false;
  if (getCurrentProvider() !== provider) return false;
  if (requestAccountChanged(provider, account)) return false;
  if (State.currentRange !== range) return false;
  return true;
}

// historyAgeLabel renders the age of retained chart data at minute granularity,
// so it grows smoothly instead of jumping in whole-day steps.
export function historyAgeLabel(epochMs) {
  const seconds = Math.max(0, (Date.now() - epochMs) / 1000);
  if (seconds < 60) return 'just now';
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ago`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)}h ago`;
  return `${Math.floor(seconds / 86400)}d ago`;
}

// markHistoryFailureStale keeps the drawn lines but marks them stale whenever
// the request that failed is still the current one. Currentness is judged
// against the account the request was made for, not the account the chart
// still shows: after an account switch the request is current and the retained
// lines are not. A mismatch between the drawn lines and the selection is extra
// context; the age of the retained data is the primary reason. Failures from
// obsolete requests never touch the mark.
export function markHistoryFailureStale(provider, range, seq, requestAccount) {
  const rendered = State.chart && State.chart.renderKey;
  if (!rendered) return;
  const failedAccount = requestAccount != null ? requestAccount : chartAccountKey(provider);
  if (seq != null && !historyRequestIsCurrent(provider, failedAccount, range, seq)) return;
  let reason = '';
  if (rendered.provider !== provider) {
    reason = `Showing ${chartProviderLabel(rendered.provider)} data - ${chartProviderLabel(provider)} failed to load`;
  } else if (String(rendered.account == null ? '' : rendered.account) !== String(failedAccount == null ? '' : failedAccount)) {
    const shownLabel = rendered.accountLabel || 'previous account';
    const failedLabel = chartAccountLabelFor(provider, failedAccount) || 'selected account';
    reason = `Showing ${shownLabel} data - ${failedLabel} failed to load`;
  } else if (rendered.range !== range) {
    reason = `Showing ${rendered.range} data - ${range} failed to load`;
  }
  const age = rendered.lastSuccessAt ? historyAgeLabel(rendered.lastSuccessAt) : '';
  if (!reason) {
    markChartStale(age ? `Last updated ${age} - refresh failed` : 'Refresh failed');
    return;
  }
  markChartStale(age ? `${reason} (last updated ${age})` : reason);
}
