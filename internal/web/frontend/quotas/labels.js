import { State } from '../state.js';

const quotaTerms = new Map(
  [
    '5-Hour Limit',
    'Weekly All-Model',
    'Review Requests',
    'Weekly Sonnet',
    'Monthly Limit',
    'Extra Usage',
    'Utilization',
    'Remaining',
    'Used',
    'Healthy',
    'Warning',
    'Danger',
    'Critical',
    'Live',
    'just now',
    'Resetting...',
    'Credits Used',
    'Quota Used',
    'Quota Remaining',
    'Usage',
  ].map((k) => [k.toLowerCase(), k]),
);
export function quotaWord(s) {
  if (typeof s !== 'string') return s;
  const canonical = quotaTerms.get(s.trim().toLowerCase()) || s;
  return window.slT ? window.slT('quota.term.' + canonical, undefined, s) : s;
}
// Translate only known accounting labels; never transform an alias, prompt, or quota value.
function quotaAge(seconds) {
  if (seconds < 60) return quotaWord('just now');
  const divisor = seconds < 3600 ? 60 : seconds < 86400 ? 3600 : 86400;
  return new Intl.RelativeTimeFormat(window.slLang?.() || 'en', { numeric: 'always', style: 'short' }).format(
    -Math.floor(seconds / divisor),
    divisor === 60 ? 'minute' : divisor === 3600 ? 'hour' : 'day',
  );
}

export const statusConfig = {
  healthy: {
    get label() {
      return quotaWord('Healthy');
    },
    icon: 'M20 6L9 17l-5-5',
  },
  warning: {
    get label() {
      return quotaWord('Warning');
    },
    icon: 'M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0zM12 9v4M12 17h.01',
  },
  danger: {
    get label() {
      return quotaWord('Danger');
    },
    icon: 'M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0zM12 9v4M12 17h.01',
  },
  critical: {
    get label() {
      return quotaWord('Critical');
    },
    icon: 'M12 9v4M12 17h.01M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z',
  },
};

export const quotaNames = {
  subscription: 'Subscription Quota',
  search: 'Search (Hourly)',
  toolCalls: 'Tool Call Discounts',
  coding_plan: 'Coding',
};

// freshnessLabel returns a human-readable label for per-quota data freshness.
export function freshnessLabel(quota) {
  const age = quota.ageSeconds || 0;
  const src = quota.source === 'statusline' ? 'Live' : 'API';
  return quotaWord(src) + ' · ' + quotaAge(age);
}

// Z.ai card headings depend on the plan: credit-based accounts report
// "5-Hour Credits" / "Weekly Credits" where the legacy coding plan reports
// "Time Limit" / "Tokens Limit" (issue #122). Chart legends, modals and the
// quota list reuse whatever the current payload called the card so the whole
// page agrees.
export function zaiQuotaLabel(quotaKey, fallback) {
  const name = State.currentQuotas && State.currentQuotas[quotaKey] && State.currentQuotas[quotaKey].name;
  return name || fallback;
}

// ── Copilot display names (mirrors backend CopilotDisplayName) ──
export const copilotDisplayNames = {
  premium_interactions: 'Premium Requests',
  chat: 'Chat',
  completions: 'Completions',
};

export const minimaxDisplayNames = {
  Coding: 'Coding',
  Image: 'Image',
  Music: 'Music',
  Speech: 'Speech',
  'Weekly Coding': 'Weekly Coding',
  'Weekly Image': 'Weekly Image',
  'Weekly Music': 'Weekly Music',
  'Weekly Speech': 'Weekly Speech',
  weekly_Coding: 'Weekly Coding',
  weekly_Image: 'Weekly Image',
  weekly_Music: 'Weekly Music',
  weekly_Speech: 'Weekly Speech',
  // The cards and logging history key weekly pools as "wkly_" + pool name.
  wkly_Coding: 'Weekly Coding',
  wkly_Image: 'Weekly Image',
  wkly_Music: 'Weekly Music',
  wkly_Speech: 'Weekly Speech',
};

export const geminiDisplayNames = {
  pro: 'Gemini Pro',
  flash: 'Gemini Flash',
  flash_lite: 'Gemini Flash Lite',
};

export const cursorDisplayNames = {
  total_usage: 'Total Usage',
  auto_usage: 'Auto + Composer',
  api_usage: 'API Usage',
  credits: 'Credits',
  on_demand: 'On-Demand',
};
