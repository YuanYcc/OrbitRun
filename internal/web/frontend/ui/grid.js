import { reportDashboardError } from '../errors.js';

// ── Stable first paint ──
// theme-init.js reserves the quota cards' height from the last visit before
// the first paint (--quota-grid-reserve), so the chart and insights below do
// not jump when the cards arrive. This records that height; the key must match
// theme-init.js: provider from the URL, width in 100px steps.

export function quotaGridHeightKey() {
  const provider = new URLSearchParams(window.location.search).get('provider') || '';
  return `onwatch-grid-h:${provider}:${Math.round(window.innerWidth / 100)}`;
}

export function rememberQuotaGridHeight() {
  const grid = document.querySelector('.quota-grid[data-provider]');
  if (!grid || typeof ResizeObserver !== 'function') return;
  new ResizeObserver(() => {
    if (grid.childElementCount === 0) return;
    const height = Math.round(grid.getBoundingClientRect().height);
    if (height <= 0) return;
    try { localStorage.setItem(quotaGridHeightKey(), String(height)); } catch (e) { reportDashboardError('rememberQuotaGridHeight', e); }
  }).observe(grid);
}
