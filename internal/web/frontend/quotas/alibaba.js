// ── Alibaba Token Plan Card Rendering ──
// Percent-window provider: 5-Hour, Weekly and Monthly utilization, scoped per account.
export const alibabaQuotaOrder = ['five_hour', 'weekly', 'monthly'];
export const alibabaDisplayNames = {
  five_hour: '5-Hour',
  weekly: 'Weekly',
  monthly: 'Monthly'
};
export const alibabaChartColorMap = {
  five_hour: { border: '#FF6A00', bg: 'rgba(255, 106, 0, 0.08)' },
  weekly: { border: '#3B82F6', bg: 'rgba(59, 130, 246, 0.08)' },
  monthly: { border: '#10b981', bg: 'rgba(16, 185, 129, 0.08)' }
};
export const alibabaChartColorFallback = [
  { border: '#a855f7', bg: 'rgba(168, 85, 247, 0.08)' },
  { border: '#ec4899', bg: 'rgba(236, 72, 153, 0.08)' }
];
