import { buildFixedDatasetsForRows } from '../charts/datasets.js';
import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { statusConfig } from '../quotas/labels.js';
import { State } from '../state.js';
import { peakChipHTML } from '../ui/peak.js';

// ── Balance providers (Moonshot, DeepSeek) ──
// These report a remaining balance with no limit, so their cards show the
// amount instead of a utilization bar.
const balanceProviderFields = {
  moonshot: [
    { key: 'available', historyKey: 'available_balance', label: 'Available', primary: true },
    { key: 'voucher', historyKey: 'voucher_balance', label: 'Voucher' },
    { key: 'cash', historyKey: 'cash_balance', label: 'Cash' }
  ],
  deepseek: [
    { key: 'total', historyKey: 'total_balance', label: 'Total Balance', primary: true },
    { key: 'granted', historyKey: 'granted_balance', label: 'Granted' },
    { key: 'toppedUp', historyKey: 'topped_up_balance', label: 'Topped Up' }
  ]
};
const balanceChartColors = [
  { border: '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' },
  { border: '#F59E0B', bg: 'rgba(245, 158, 11, 0.06)' },
  { border: '#3B82F6', bg: 'rgba(59, 130, 246, 0.06)' }
];

export function isBalanceProvider(provider) {
  return Object.prototype.hasOwnProperty.call(balanceProviderFields, provider);
}

// Moonshot does not report a currency, so its amounts are shown bare.
export function formatBalanceAmount(value, currency) {
  const amount = Number(value || 0).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  if (currency === 'USD') return '$' + amount;
  if (currency === 'CNY') return '\u00A5' + amount;
  return currency ? `${amount} ${currency}` : amount;
}

export function renderBalanceCards(provider, balance, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;
  // Before the first poll the API returns a zero placeholder with no status;
  // show that as "no data" rather than a healthy zero balance.
  if (!balance || !balance.status) {
    renderMarkup(container, '<p class="empty-state">No balance data yet</p>');
    return;
  }
  State.balanceCurrency = balance.currency || '';
  const fields = balanceProviderFields[provider] || [];
  if (container.querySelectorAll('.balance-card').length !== fields.length) {
    const icon = '<line x1="12" y1="1" x2="12" y2="23"/><path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"/>';
    renderMarkup(container, fields.map((field, i) => `<article class="quota-card balance-card" data-quota="${escapeHTML(field.historyKey)}" data-provider="${escapeHTML(provider)}" style="animation-delay: ${i * 60}ms">
      <header class="card-header">
        <div class="quota-title-block">
          <h2 class="quota-title">
            <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
            ${escapeHTML(field.label)}
          </h2>
          ${field.primary ? peakChipHTML(provider) : ''}
        </div>
      </header>
      <div class="progress-stats">
        <span class="usage-percent" data-balance-amount></span>
        <span class="usage-fraction" data-balance-detail></span>
      </div>
      ${field.primary ? `<footer class="card-footer">
        <span class="status-badge" data-balance-status></span>
      </footer>` : ''}
    </article>`).join(''));
  }
  updateBalanceCards(provider, balance, container);
}

function updateBalanceCards(provider, balance, container) {
  const currency = balance.currency || '';
  const rate = Number(balance.rate || 0);
  const cards = container.querySelectorAll('.balance-card');
  (balanceProviderFields[provider] || []).forEach((field, i) => {
    const card = cards[i];
    if (!card) return;
    card.querySelector('[data-balance-amount]').textContent = formatBalanceAmount(balance[field.key], currency);
    card.querySelector('[data-balance-detail]').textContent = field.primary && rate > 0
      ? `Spending ${formatBalanceAmount(rate, currency)}/h`
      : '';
    const statusEl = card.querySelector('[data-balance-status]');
    if (statusEl) {
      const status = balance.status || 'healthy';
      const statusCfg = statusConfig[status] || statusConfig.healthy;
      statusEl.setAttribute('data-status', status);
      renderStatus(statusEl, statusCfg.icon, statusCfg.label);
    }
  });
}

export function buildBalanceDatasets(provider, rows, range) {
  const fields = balanceProviderFields[provider] || [];
  const datasets = buildFixedDatasetsForRows(rows, range, fields.map((field, i) => ({
    label: field.label,
    key: field.historyKey,
    color: balanceChartColors[i % balanceChartColors.length].border,
    bg: balanceChartColors[i % balanceChartColors.length].bg
  })));
  datasets.forEach((ds, i) => { ds.hidden = State.hiddenQuotas.has(fields[i].historyKey); });
  return datasets;
}
