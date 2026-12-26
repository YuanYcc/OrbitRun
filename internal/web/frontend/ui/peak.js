// ── Anthropic Dynamic Card Rendering ──

// ── Peak/off-peak chips ──
// The schedule itself lives in peak-hours.js, shared with the menubar. These
// three providers serve the DeepSeek models the schedule applies to.

const peakProviderMeta = {
  commandcode: { provider: 'commandcode', model_note: 'Command Code DeepSeek models', pricing: 'peak $0.30 / $1.20' },
  opencode: { provider: 'opencode', model_note: 'DeepSeek V4.1 Flash / V4 Pro' },
  deepseek: { provider: 'deepseek' }
};

export function peakMetaForProvider(provider) {
  return peakProviderMeta[provider] || null;
}

export function peakChipHTML(provider) {
  const meta = peakMetaForProvider(provider);
  if (!meta || !window.OnWatchPeak) return '';
  return window.OnWatchPeak.peakChipMarkup(meta);
}
