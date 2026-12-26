// ── Ollama Cloud Card Rendering ──
export const ollamaQuotaOrder = ['session', 'weekly', 'monthly'];
export const ollamaDisplayNames = {
  session: 'Session Usage',
  weekly: 'Weekly Usage',
  monthly: 'Monthly Included Usage'
};
export const ollamaChartColorMap = {
  session: { border: '#2563eb', bg: 'rgba(37, 99, 235, 0.08)' },
  weekly: { border: '#9333ea', bg: 'rgba(147, 51, 234, 0.08)' },
  monthly: { border: '#0D9488', bg: 'rgba(13, 148, 136, 0.08)' }
};
export const ollamaChartColorFallback = [
  { border: '#2563eb', bg: 'rgba(37, 99, 235, 0.08)' },
  { border: '#9333ea', bg: 'rgba(147, 51, 234, 0.08)' }
];
