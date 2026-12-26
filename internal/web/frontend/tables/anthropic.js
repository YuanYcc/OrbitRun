import { escapeHTML, renderMarkup } from '../dom.js';
import { anthropicDisplayNames } from '../quotas/anthropic.js';
import { State } from '../state.js';

// ── Anthropic Session Table Header Updates ──

export function updateAnthropicSessionHeaders() {
  const quotas = State.anthropicSessionQuotas;
  if (!quotas || quotas.length === 0) return;

  for (let i = 0; i < 3; i++) {
    const el = document.getElementById(`anth-session-col-${i}`);
    if (el && quotas[i]) {
      const shortName = anthropicDisplayNames[quotas[i]] || quotas[i];
      // Remove trailing " Limit" for compact table headers
      const label = escapeHTML(shortName.replace(/ Limit$/, ''));
      renderMarkup(el, `${label} % <span class="sort-arrow"></span>`);
    }
  }
}

// Get the display label for Anthropic session column by positional index (0, 1, 2)
export function getAnthropicSessionLabel(idx) {
  const quotas = State.anthropicSessionQuotas;
  if (quotas && quotas[idx]) {
    const name = anthropicDisplayNames[quotas[idx]] || quotas[idx];
    return name.replace(/ Limit$/, '');
  }
  // Fallback labels if quota data hasn't loaded yet
  const fallbacks = ['5-Hour', 'Weekly', 'Weekly Sonnet'];
  return fallbacks[idx] || `Quota ${idx + 1}`;
}
