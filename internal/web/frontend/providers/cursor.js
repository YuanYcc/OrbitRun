import { normalizeBothQuotas } from '../combined/entries.js';
import { renderProviderKPIHTML } from '../combined/summary.js';
import { renderMarkup } from '../dom.js';

export function renderCursorQuotaCards(quotas, containerId, credentialWritesPending = false) {
  const container = document.getElementById(containerId);
  if (!container) return;

  if (!Array.isArray(quotas) || quotas.length === 0) {
    renderMarkup(container, '<p class="empty-state">No Cursor data available</p>');
    return;
  }

  renderMarkup(container, renderProviderKPIHTML(normalizeBothQuotas('cursor', { quotas, credentialWritesPending }), 'cursor'));
}
