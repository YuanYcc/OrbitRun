import { alibabaQuotaOrder } from './alibaba.js';
import { isAnthropicScopedQuota } from './anthropic.js';
import { commandCodeQuotaOrder } from './command-code.js';
import { museQuotaOrder } from './muse.js';
import { ollamaQuotaOrder } from './ollama.js';
import { opencodeQuotaOrder } from './opencode.js';

const anthropicQuotaOrder = ['five_hour', 'seven_day', 'seven_day_sonnet', 'monthly_limit', 'extra_usage'];
const codexQuotaOrder = ['five_hour', 'seven_day', 'code_review'];
const cursorQuotaOrder = ['total_usage', 'auto_usage', 'api_usage', 'credits', 'on_demand'];

function quotaOrderForProvider(provider) {
  if (provider === 'anthropic') return anthropicQuotaOrder;
  if (provider === 'codex') return codexQuotaOrder;
  if (provider === 'cursor') return cursorQuotaOrder;
  if (provider === 'mistral') return ['api_included', 'vibe_included'];
  if (provider === 'opencode') return opencodeQuotaOrder;
  if (provider === 'ollama') return ollamaQuotaOrder;
  if (provider === 'muse') return museQuotaOrder;
  if (provider === 'commandcode') return commandCodeQuotaOrder;
  if (provider === 'alibaba') return alibabaQuotaOrder;
  return [];
}

export function sortQuotaKeysForProvider(keys, provider) {
  const sorted = Array.isArray(keys) ? [...keys] : Array.from(keys || []);
  const preferred = quotaOrderForProvider(provider);
  if (preferred.length === 0) {
    return sorted.sort();
  }
  const rank = new Map(preferred.map((name, index) => [name, index]));
  // Dynamic per-model weekly quotas rank just after Weekly Sonnet instead of
  // falling to the tail - one of them is often the binding limit.
  const rankOf = (key) => {
    if (rank.has(key)) return rank.get(key);
    if (provider === 'anthropic' && isAnthropicScopedQuota(key)) {
      return (rank.has('seven_day_sonnet') ? rank.get('seven_day_sonnet') : 0) + 0.5;
    }
    return Number.MAX_SAFE_INTEGER;
  };
  return sorted.sort((left, right) => {
    const leftRank = rankOf(left);
    const rightRank = rankOf(right);
    if (leftRank !== rightRank) return leftRank - rightRank;
    return String(left).localeCompare(String(right));
  });
}

export function sortQuotaEntriesForProvider(quotas, provider) {
  if (!Array.isArray(quotas)) return [];
  const preferred = quotaOrderForProvider(provider);
  if (preferred.length === 0) return [...quotas];
  return sortItemsByPreference(quotas, preferred, (quota) => quota && quota.name);
}

export function sortItemsByPreference(items, preferredKeys, valueSelector) {
  if (!Array.isArray(items) || items.length === 0) return [];
  const order = new Map(preferredKeys.map((value, index) => [value, index]));
  return [...items].sort((a, b) => {
    const aValue = valueSelector(a);
    const bValue = valueSelector(b);
    const aRank = order.has(aValue) ? order.get(aValue) : Number.MAX_SAFE_INTEGER;
    const bRank = order.has(bValue) ? order.get(bValue) : Number.MAX_SAFE_INTEGER;
    if (aRank !== bRank) return aRank - bRank;
    return 0;
  });
}
