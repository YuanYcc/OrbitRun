// Codex chart colors keyed by quota name
export const codexChartColorMap = {
  five_hour: { border: '#0EA5E9', bg: 'rgba(14, 165, 233, 0.08)' },
  seven_day: { border: '#22C55E', bg: 'rgba(34, 197, 94, 0.08)' },
  code_review: { border: '#F59E0B', bg: 'rgba(245, 158, 11, 0.08)' }
};
export const codexChartColorFallback = [
  { border: '#F97316', bg: 'rgba(249, 115, 22, 0.08)' },
  { border: '#A855F7', bg: 'rgba(168, 85, 247, 0.08)' }
];

// Copilot quota icons (mapped by key)
export const copilotQuotaIcons = {
  premium_interactions: '<path d="M12 2L2 7l10 5 10-5-10-5zM2 17l10 5 10-5M2 12l10 5 10-5"/>', // layers
  chat: '<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>', // message-square
  completions: '<polyline points="20 6 9 17 4 12"/>' // check
};

// Copilot chart colors keyed by quota name
export const copilotChartColorMap = {
  premium_interactions: { border: '#6e40c9', bg: 'rgba(110, 64, 201, 0.08)' }, // GitHub purple
  chat:                 { border: '#2ea043', bg: 'rgba(46, 160, 67, 0.08)' },  // GitHub green
  completions:          { border: '#58a6ff', bg: 'rgba(88, 166, 255, 0.08)' }  // GitHub blue
};
export const copilotChartColorFallback = [
  { border: '#f78166', bg: 'rgba(247, 129, 102, 0.08)' },
  { border: '#a371f7', bg: 'rgba(163, 113, 247, 0.08)' }
];

export const antigravityChartColorMap = {
  antigravity_claude_gpt: { border: '#D97757', bg: 'rgba(217, 119, 87, 0.08)' },
  antigravity_gemini: { border: '#10B981', bg: 'rgba(16, 185, 129, 0.08)' },
  // Legacy Pro/Flash keys (pre shared-pool) map to the same color
  antigravity_gemini_pro: { border: '#10B981', bg: 'rgba(16, 185, 129, 0.08)' },
  antigravity_gemini_flash: { border: '#10B981', bg: 'rgba(16, 185, 129, 0.08)' },
  // agy CLI bucket rows (weekly + 5h per group)
  'gemini-weekly': { border: '#10B981', bg: 'rgba(16, 185, 129, 0.08)' },
  'gemini-5h': { border: '#34D399', bg: 'rgba(52, 211, 153, 0.08)' },
  '3p-weekly': { border: '#D97757', bg: 'rgba(217, 119, 87, 0.08)' },
  '3p-5h': { border: '#E8A38C', bg: 'rgba(232, 163, 140, 0.08)' },
};
export const antigravityChartColorFallback = [
  { border: '#F59E0B', bg: 'rgba(245, 158, 11, 0.08)' },
  { border: '#8B5CF6', bg: 'rgba(139, 92, 246, 0.08)' },
];

export const minimaxChartColorMap = {
  'Coding': { border: '#F97316', bg: 'rgba(249, 115, 22, 0.08)' },
  'Image': { border: '#8B5CF6', bg: 'rgba(139, 92, 246, 0.08)' },
  'Music': { border: '#EC4899', bg: 'rgba(236, 72, 153, 0.08)' },
  'Speech': { border: '#14B8A6', bg: 'rgba(20, 184, 166, 0.08)' },
};
export const minimaxChartColorFallback = [
  { border: '#F7DC6F', bg: 'rgba(247, 220, 111, 0.08)' },
  { border: '#BB8FCE', bg: 'rgba(187, 143, 206, 0.08)' },
];

export const geminiChartColorMap = {
  'pro': { border: '#4285F4', bg: 'rgba(66, 133, 244, 0.08)' },
  'flash': { border: '#34A853', bg: 'rgba(52, 168, 83, 0.08)' },
  'flash_lite': { border: '#FBBC04', bg: 'rgba(251, 188, 4, 0.08)' },
};

export const cursorChartColorMap = {
  'total_usage': { border: '#6366f1', bg: 'rgba(99, 102, 241, 0.08)' },
  'auto_usage': { border: '#8b5cf6', bg: 'rgba(139, 92, 246, 0.08)' },
  'api_usage': { border: '#a78bfa', bg: 'rgba(167, 139, 250, 0.08)' },
  'credits': { border: '#10b981', bg: 'rgba(16, 185, 129, 0.08)' },
  'on_demand': { border: '#f59e0b', bg: 'rgba(245, 158, 11, 0.08)' },
};
export const cursorChartColorFallback = [
  { border: '#6366f1', bg: 'rgba(99, 102, 241, 0.08)' },
  { border: '#8b5cf6', bg: 'rgba(139, 92, 246, 0.08)' },
  { border: '#a78bfa', bg: 'rgba(167, 139, 250, 0.08)' },
  { border: '#10b981', bg: 'rgba(16, 185, 129, 0.08)' },
  { border: '#f59e0b', bg: 'rgba(245, 158, 11, 0.08)' },
  { border: '#ef4444', bg: 'rgba(239, 68, 68, 0.08)' },
];

export const geminiChartColorFallback = [
  { border: '#4285F4', bg: 'rgba(66, 133, 244, 0.08)' },
  { border: '#34A853', bg: 'rgba(52, 168, 83, 0.08)' },
  { border: '#FBBC04', bg: 'rgba(251, 188, 4, 0.08)' },
  { border: '#EA4335', bg: 'rgba(234, 67, 53, 0.08)' },
  { border: '#8AB4F8', bg: 'rgba(138, 180, 248, 0.08)' },
  { border: '#81C995', bg: 'rgba(129, 201, 149, 0.08)' },
];
