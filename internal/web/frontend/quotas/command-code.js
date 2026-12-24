// ── Command Code Card Rendering ──
export const commandCodeQuotaOrder = ['five_hour', 'weekly', 'monthly'];
export const commandCodeDisplayNames = {
  five_hour: '5-Hour Credits',
  weekly: 'Weekly Credits',
  monthly: 'Monthly Credits'
};
export const commandCodeChartColorMap = {
  five_hour: { border: '#f97316', bg: 'rgba(249, 115, 22, 0.08)' },
  weekly: { border: '#8b5cf6', bg: 'rgba(139, 92, 246, 0.08)' },
  monthly: { border: '#10b981', bg: 'rgba(16, 185, 129, 0.08)' }
};
export const commandCodeChartColorFallback = [
  { border: '#0ea5e9', bg: 'rgba(14, 165, 233, 0.08)' },
  { border: '#ec4899', bg: 'rgba(236, 72, 153, 0.08)' }
];
