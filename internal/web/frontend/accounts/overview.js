import { switchAlibabaAccount } from './alibaba.js';
import { switchCodexProfile } from './codex.js';
import { switchMiniMaxAccount } from './minimax.js';
import { API_BASE, authFetch } from '../api/http.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { codexAutoStartBadge, codexUsageSourceNoteHTML, formatCodexPlan } from '../providers/codex.js';
import { alibabaDisplayNames } from '../quotas/alibaba.js';
import { codexDisplayNames, filterCodexQuotasForPlan } from '../quotas/codex.js';
import { State, getCurrentProvider, isAccountsOverviewMode } from '../state.js';
import { formatResetTime, setLastUpdated } from '../time/format.js';

// ── Multi-account "All accounts" overview (Codex / MiniMax) ──

// Toggle the body class that hides per-account detail sections (insights,
// sessions, cycles, overview) while the aggregate overview is showing.
export function syncAccountsOverviewLayout() {
  const on = isAccountsOverviewMode();
  document.body.classList.toggle('accounts-overview-mode', on);
  if (!on) {
    const toggle = document.getElementById('account-window-toggle');
    if (toggle) toggle.remove();
  }
}

// MiniMax quota labels mirror Anthropic's naming: "5h Limit" / "Weekly Limit".
// Multiple non-general model pools keep the model name to stay unambiguous.
function minimaxWindowLabel(q) {
  const isWeekly = q.isWeekly || /^(wkly|weekly)_/.test(q.name || '');
  const base = isWeekly ? 'Weekly Limit' : '5h Limit';
  const model = String(q.name || '').replace(/^(wkly|weekly)_/, '');
  return (model && model !== 'general') ? `${base} (${model})` : base;
}

// Normalize an account's quotas into compact {label, percent, status, resetAt}
// rows, keeping only the windows the account actually reports.
function accountOverviewQuotas(provider, account) {
  if (provider === 'minimax') {
    return (account.quotas || []).map(q => ({
      label: minimaxWindowLabel(q),
      quotaName: q.name || null,
      percent: typeof q.usagePercent === 'number' ? q.usagePercent : 0,
      status: q.status || 'healthy',
      resetAt: q.resetAt || null,
    }));
  }
  if (provider === 'alibaba') {
    return (account.quotas || []).map(q => ({
      label: q.displayName || alibabaDisplayNames[q.name] || q.name,
      quotaName: q.name || null,
      percent: typeof q.cardPercent === 'number' ? q.cardPercent : (q.utilization || 0),
      status: q.status || 'healthy',
      resetAt: q.resetsAt || null,
    }));
  }
  const visible = filterCodexQuotasForPlan(account.quotas || [], account.planType);
  return visible.map(q => ({
    label: q.displayName || codexDisplayNames[q.name] || q.name,
    quotaName: q.name,
    percent: typeof q.cardPercent === 'number' ? q.cardPercent : (q.utilization || 0),
    status: q.status || 'healthy',
    resetAt: q.resetsAt || null,
  }));
}

// Build the HTML for a single compact account summary card.
export function accountOverviewCardHTML(provider, account, idx) {
  const accountId = account.accountId || account.id || idx + 1;
  const accountName = account.accountName || account.name || `Account ${accountId}`;
  const badge = provider === 'codex' && (account.planLabel || account.planType)
    ? formatCodexPlan(account.planType, account.planLabel) : '';
  const rows = accountOverviewQuotas(provider, account);
  const quotaHTML = rows.length === 0
    ? '<p class="empty-state">No quota data yet.</p>'
    : rows.map(r => {
        const pct = Math.max(0, Math.min(100, r.percent)).toFixed(1);
        const reset = r.resetAt ? formatResetTime(r.resetAt) : '';
        // Surface the Auto-start indicator for Codex windows here too, so the
        // multi-account overview (the default Codex tab) shows it.
        const startBadge = provider === 'codex' ? codexAutoStartBadge(r.quotaName) : '';
        return `<div class="account-overview-quota" data-quota="${escapeHTML(r.quotaName || '')}">
          <div class="aoq-top">
            <span class="aoq-label">${escapeHTML(r.label)}${startBadge}</span>
            <span class="aoq-pct">${pct}%</span>
          </div>
          <div class="progress-bar" role="progressbar" aria-valuenow="${Math.round(r.percent)}" aria-valuemin="0" aria-valuemax="100">
            <div class="progress-fill" style="width: ${pct}%" data-status="${escapeHTML(r.status)}"></div>
          </div>
          ${reset ? `<div class="aoq-reset" data-reset-at="${escapeHTML(r.resetAt)}">${escapeHTML(reset)}</div>` : ''}
        </div>`;
      }).join('');

  return `<article class="account-overview-card" data-account-id="${escapeHTML(accountId)}" data-provider="${escapeHTML(provider)}" role="button" tabindex="0" aria-label="Open ${escapeHTML(accountName)} details">
    <header class="account-overview-header">
      <span class="account-overview-name">${escapeHTML(accountName)}</span>
      ${badge ? `<span class="account-overview-badge">${escapeHTML(badge)}</span>` : ''}
    </header>
    ${provider === 'codex' ? codexUsageSourceNoteHTML(account.usageSourceNote) : ''}
    <div class="account-overview-quotas">${quotaHTML}</div>
    <span class="account-overview-cta">View details &rarr;</span>
  </article>`;
}

// Build one compact, clickable summary card per account in the provider grid.
function renderAccountsOverview(provider, accounts) {
  const container = document.getElementById(`quota-grid-${provider}`);
  if (!container) return;

  if (!Array.isArray(accounts) || accounts.length === 0) {
    renderMarkup(container, '<p class="empty-state">No account usage found yet.</p>');
    return;
  }

  renderMarkup(container, accounts.map((account, idx) => accountOverviewCardHTML(provider, account, idx)).join(''));

  const drill = (accountId) => {
    if (provider === 'minimax') switchMiniMaxAccount(accountId);
    else if (provider === 'alibaba') switchAlibabaAccount(accountId);
    else switchCodexProfile(accountId);
  };
  container.querySelectorAll('.account-overview-card').forEach(card => {
    const accountId = parseInt(card.dataset.accountId, 10);
    card.addEventListener('click', () => drill(accountId));
    card.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); drill(accountId); }
    });
  });
}

// Fetch all accounts for a provider and render the overview cards.
export async function fetchAccountsOverview(provider, requestSeq) {
  const endpoint = provider === 'minimax'
    ? `${API_BASE}/api/minimax/accounts/usage`
    : (provider === 'alibaba'
      ? `${API_BASE}/api/alibaba/accounts/usage`
      : `${API_BASE}/api/codex/accounts/usage`);
  try {
    const res = await authFetch(endpoint);
    if (!res.ok) throw new Error('Failed to fetch account usage');
    const data = await res.json();
    const accounts = Array.isArray(data.accounts) ? data.accounts : [];

    requestAnimationFrame(() => {
      if (State.currentRequestSeq !== requestSeq) return;
      if (getCurrentProvider() !== provider) return;
      if (!isAccountsOverviewMode(provider)) return;
      State.accountsOverview = { provider, accounts };
      renderAccountsOverview(provider, accounts);
      setLastUpdated();
      const statusDot = document.getElementById('status-dot');
      if (statusDot) statusDot.classList.remove('stale');
    });
  } catch (err) {
    if (State.currentRequestSeq !== requestSeq) return;
    const statusDot = document.getElementById('status-dot');
    if (statusDot) statusDot.classList.add('stale');
  }
}
