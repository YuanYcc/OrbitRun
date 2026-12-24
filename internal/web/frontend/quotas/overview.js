import { anthropicQuotaLabel, isAnthropicPerModelWeekly } from './anthropic.js';
import { minimaxDisplayNames } from './labels.js';

// ── Renewal Categories for Cycle Overview ──

export const renewalCategories = {
  anthropic: [
    { label: '5-Hour', groupBy: 'five_hour' },
    { label: 'Weekly All', groupBy: 'seven_day' },
    { label: 'Weekly Sonnet', groupBy: 'seven_day_sonnet' },
    { label: 'Extra', groupBy: 'extra_usage' }
  ],
  synthetic: [
    { label: 'Subscription', groupBy: 'subscription' },
    { label: 'Tool Calls', groupBy: 'toolcall' }
  ],
  zai: [
    { label: 'Tokens', groupBy: 'tokens' },
    { label: 'Time', groupBy: 'time' }
  ],
  copilot: [
    { label: 'Premium', groupBy: 'premium_interactions' },
    { label: 'Chat', groupBy: 'chat' },
    { label: 'Completions', groupBy: 'completions' }
  ],
  codex: [
    { label: '5-Hour', groupBy: 'five_hour' },
    { label: 'Weekly All', groupBy: 'seven_day' },
    { label: 'Review Requests', groupBy: 'code_review' }
  ],
  antigravity: [
    { label: 'Claude+GPT', groupBy: 'antigravity_claude_gpt' },
    { label: 'Gemini', groupBy: 'antigravity_gemini' }
  ],
  minimax: [
    { label: '5-Hour', groupBy: 'coding_plan' },
    { label: 'Weekly', groupBy: 'weekly_all' }
  ],
  openrouter: [
    { label: 'Credits', groupBy: 'credits' }
  ],
  moonshot: [
    { label: 'Balance', groupBy: 'balance' }
  ],
  deepseek: [
    { label: 'Balance', groupBy: 'balance' }
  ],
  grok: [
    { label: 'Credits', groupBy: 'credits' }
  ],
  gemini: [],
  cursor: [
    { label: 'Total Usage', groupBy: 'total_usage' },
    { label: 'Auto + Composer', groupBy: 'auto_usage' },
    { label: 'API Usage', groupBy: 'api_usage' },
    { label: 'Credits', groupBy: 'credits' },
    { label: 'On-Demand', groupBy: 'on_demand' }
  ],
  mistral: [ {key:'api_included',label:'Included API',groupBy:'api_included'}, {key:'vibe_included',label:'Included Vibe Code',groupBy:'vibe_included'} ],
  opencode: [
    { label: '5-Hour', groupBy: 'five_hour' },
    { label: 'Weekly', groupBy: 'weekly' },
    { label: 'Monthly', groupBy: 'monthly' }
  ],
  ollama: [
    { label: 'Session', groupBy: 'session' },
    { label: 'Weekly', groupBy: 'weekly' },
    { label: 'Monthly', groupBy: 'monthly' }
  ],
  muse: [
    { label: '5h Prompts', groupBy: 'window_5h' },
    { label: 'Weekly', groupBy: 'weekly' }
  ],
  commandcode: [
    { label: '5-Hour', groupBy: 'five_hour' },
    { label: 'Weekly', groupBy: 'weekly' },
    { label: 'Monthly', groupBy: 'monthly' }
  ],
  alibaba: [
    { label: '5-Hour', groupBy: 'five_hour' },
    { label: 'Weekly', groupBy: 'weekly' },
    { label: 'Monthly', groupBy: 'monthly' }
  ]
};

const overviewQuotaDisplayNames = {
  subscription: 'Subscription',
  toolcall: 'Tool Calls',
  tokens: 'Tokens',
  time: 'Time',
  five_hour: '5-Hour', // Default for Anthropic
  seven_day: 'Weekly All',
  code_review: 'Review Requests',
  seven_day_sonnet: 'Weekly Sonnet',
  monthly_limit: 'Monthly',
  monthly: 'Monthly',
  extra_usage: 'Extra',
  premium_interactions: 'Premium',
  chat: 'Chat',
  completions: 'Completions',
  coding_plan: 'Coding',
  antigravity_claude_gpt: 'Claude + GPT Quota',
  antigravity_gemini: 'Gemini Quota',
  antigravity_gemini_pro: 'Gemini Quota',
  antigravity_gemini_flash: 'Gemini Quota',
  credits: 'Credits',
  total_usage: 'Total Usage',
  auto_usage: 'Auto + Composer',
  api_usage: 'API Usage',
  on_demand: 'On-Demand'
};

// Provider-specific display name overrides
const providerQuotaDisplayOverrides = {
  codex: {
    five_hour: '5-Hour Limit'
  },
  minimax: {
    coding_plan: 'Coding'
  },
  gemini: {
    'pro': 'Gemini Pro',
    'flash': 'Gemini Flash',
    'flash_lite': 'Gemini Flash Lite',
  },
  ollama: {
    session: 'Session Usage',
    weekly: 'Weekly Usage',
    monthly: 'Monthly Included Usage'
  },
  muse: {
    window_5h: '5h Prompts',
    weekly: 'Weekly'
  },
  commandcode: {
    five_hour: '5-Hour Credits',
    weekly: 'Weekly Credits',
    monthly: 'Monthly Credits'
  },
  alibaba: {
    five_hour: '5-Hour',
    weekly: 'Weekly',
    monthly: 'Monthly'
  },
  moonshot: {
    available_balance: 'Available',
    voucher_balance: 'Voucher',
    cash_balance: 'Cash'
  },
  deepseek: {
    total_balance: 'Total Balance',
    granted_balance: 'Granted',
    topped_up_balance: 'Topped Up'
  }
};

// Get quota display name with provider context
export function getQuotaDisplayName(quotaKey, provider) {
  // Check for provider-specific override
  if (provider && providerQuotaDisplayOverrides[provider]) {
    const override = providerQuotaDisplayOverrides[provider][quotaKey];
    if (override) return override;
  }
  if (isAnthropicPerModelWeekly(quotaKey)) return anthropicQuotaLabel(quotaKey);
  if (provider === 'minimax') {
    if (minimaxDisplayNames[quotaKey]) return minimaxDisplayNames[quotaKey];
    // A pool the map does not know is named after its first model.
    const weekly = /^wkly_(.+)$/.exec(quotaKey);
    if (weekly) return `Weekly ${minimaxDisplayNames[weekly[1]] || weekly[1]}`;
  }
  // Fall back to generic display name
  return overviewQuotaDisplayNames[quotaKey] || quotaKey;
};
