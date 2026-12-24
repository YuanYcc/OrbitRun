// Anthropic display names (mirrors backend anthropicDisplayNames)
export const anthropicDisplayNames = {
  five_hour: '5-Hour Limit',
  seven_day: 'Weekly All-Model',
  seven_day_sonnet: 'Weekly Sonnet',
  monthly_limit: 'Monthly Limit',
  extra_usage: 'Extra Usage'
};

// Per-model weekly buckets (limits[].kind=weekly_scoped) are keyed dynamically
// by model, so their label is derived from the key rather than listed above.
// Mirrors AnthropicDisplayName / anthropicScopedModelLabel in the backend.
const ANTHROPIC_SCOPED_QUOTA_PREFIX = 'seven_day_scoped_';

export function isAnthropicScopedQuota(key) {
  return typeof key === 'string' &&
    key.startsWith(ANTHROPIC_SCOPED_QUOTA_PREFIX) &&
    key.length > ANTHROPIC_SCOPED_QUOTA_PREFIX.length;
}

// A weekly bucket scoped to one model, by either route: promoted from limits[]
// (seven_day_scoped_*) or reported straight from the statusline under a name we
// have no entry for (seven_day_*). Mirrors IsAnthropicPerModelWeekly in Go.
export function isAnthropicPerModelWeekly(key) {
  if (isAnthropicScopedQuota(key)) return true;
  if (typeof key !== 'string' || anthropicDisplayNames[key]) return false;
  return key.startsWith('seven_day_') && key.length > 'seven_day_'.length;
}

function anthropicModelWords(slug) {
  return slug
    .split('_')
    .filter(Boolean)
    .map(w => w.charAt(0).toUpperCase() + w.slice(1))
    .join(' ');
}

export function anthropicQuotaLabel(key) {
  if (anthropicDisplayNames[key]) return anthropicDisplayNames[key];
  let slug = null;
  if (isAnthropicScopedQuota(key)) {
    slug = key.slice(ANTHROPIC_SCOPED_QUOTA_PREFIX.length);
  } else if (isAnthropicPerModelWeekly(key)) {
    slug = key.slice('seven_day_'.length);
  }
  if (slug === null) return key;
  const model = anthropicModelWords(slug);
  return model ? `Weekly ${model}` : key;
}

// Anthropic quota icons (mapped by key)
export const anthropicQuotaIcons = {
  five_hour: '<circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>',       // clock
  seven_day: '<rect x="3" y="4" width="18" height="18" rx="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/>', // calendar
  seven_day_sonnet: '<path d="M12 2L2 7l10 5 10-5-10-5zM2 17l10 5 10-5M2 12l10 5 10-5"/>', // layers
  monthly_limit: '<rect x="2" y="7" width="20" height="14" rx="2" ry="2"/><path d="M16 21V5a2 2 0 0 0-2-2h-4a2 2 0 0 0-2 2v16"/>', // briefcase
  extra_usage: '<path d="M21.21 15.89A10 10 0 1 1 8 2.83"/><path d="M22 12A10 10 0 0 0 12 2v10z"/>' // pie-chart
};

// Anthropic chart colors keyed by quota name (stable regardless of which quotas exist)
export const anthropicChartColorMap = {
  five_hour:        { border: '#D97757', bg: 'rgba(217, 119, 87, 0.08)' },   // coral
  seven_day:        { border: '#10B981', bg: 'rgba(16, 185, 129, 0.08)' },   // emerald
  seven_day_sonnet: { border: '#3B82F6', bg: 'rgba(59, 130, 246, 0.08)' },   // blue
  monthly_limit:    { border: '#A855F7', bg: 'rgba(168, 85, 247, 0.08)' },   // violet
  extra_usage:      { border: '#F59E0B', bg: 'rgba(245, 158, 11, 0.08)' }    // amber
};
// Per-model weekly buckets (Weekly Fable, ...) land here. Pink first: teal
// reads as the emerald Weekly All-Model line beside it.
export const anthropicChartColorFallback = [
  { border: '#EC4899', bg: 'rgba(236, 72, 153, 0.08)' },
  { border: '#84CC16', bg: 'rgba(132, 204, 22, 0.08)' },
  { border: '#14B8A6', bg: 'rgba(20, 184, 166, 0.08)' }
];
