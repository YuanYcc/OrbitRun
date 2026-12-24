import { escapeHTML, renderMarkup } from '../dom.js';
import { quotaWord } from './labels.js';
import { sortQuotaEntriesForProvider } from './order.js';
import { State } from '../state.js';

export const codexDisplayNames = {
  five_hour: '5-Hour Limit',
  seven_day: 'Weekly All-Model',
  code_review: 'Review Requests'
};

const codexSessionLabels = {
  sub: '5-Hour Limit',
  search: 'Weekly All-Model'
};

export function getCodexSessionLabel(index) {
  const names = State.codexQuotaNames || [];
  const key = names[index];
  if (key) {
    return quotaWord(codexDisplayNames[key] || key);
  }
  return quotaWord(index === 0 ? codexSessionLabels.sub : codexSessionLabels.search);
}

export function updateCodexSessionHeaders() {
  for (let i = 0; i < 2; i++) {
    const el = document.getElementById(`codex-session-col-${i}`);
    if (!el) continue;
    const label = escapeHTML(getCodexSessionLabel(i).replace(/ Limit$/, ''));
    renderMarkup(el, `${label} <span class="sort-arrow"></span>`);
  }
}

export function normalizeCodexPlanType(planType) {
  return typeof planType === 'string' ? planType.trim().toLowerCase() : '';
}

export function isCodexFreePlan(planType) {
  return normalizeCodexPlanType(planType) === 'free';
}

function codexVisibleQuotaNames(planType) {
  return isCodexFreePlan(planType)
    ? ['seven_day', 'code_review']
    : ['five_hour', 'seven_day', 'code_review'];
}

export function setCodexPlanType(planType) {
  const normalized = normalizeCodexPlanType(planType);
  if (!normalized) return false;
  const changed = State.codexPlanType !== normalized;
  State.codexPlanType = normalized;
  return changed;
}

export function filterCodexQuotasForPlan(quotas, planType) {
  if (!Array.isArray(quotas)) return [];
  const preferred = new Set(codexVisibleQuotaNames(planType));
  let filtered = quotas
    .filter(q => q && q.name && preferred.has(q.name));

  if (filtered.length === 0) {
    if (isCodexFreePlan(planType)) {
      // Free plans should never render five_hour even if backend reports it.
      filtered = quotas.filter(q => q && q.name && q.name !== 'five_hour');
    } else {
      filtered = quotas.filter(q => q && q.name);
    }
  }

  return sortQuotaEntriesForProvider(filtered, 'codex');
}
