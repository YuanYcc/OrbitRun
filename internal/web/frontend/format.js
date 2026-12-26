import { quotaWord } from './quotas/labels.js';

export function formatBytes(value) {
  const bytes = Number(value || 0);
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB'];
  let size = bytes;
  let unit = 0;
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024;
    unit += 1;
  }
  return `${size >= 10 || unit === 0 ? Math.round(size) : size.toFixed(1)} ${units[unit]}`;
}

// ── Utilities ──

export function formatDuration(seconds) {
  if (seconds < 0) return quotaWord('Resetting...');
  if (seconds < 60) return window.slT?.('quota.term.lessMinute', undefined, '< 1m') || '< 1m';
  const v = Math.floor(seconds),
    d = Math.floor(v / 86400),
    h = Math.floor(v / 3600) % 24,
    m = Math.floor(v / 60) % 60;
  const part = (n, unit) =>
    new Intl.NumberFormat(window.slLang?.() || 'en', { style: 'unit', unit, unitDisplay: 'narrow' }).format(
      n,
    );
  return d
    ? part(d, 'day') + ' ' + part(h, 'hour')
    : h
      ? part(h, 'hour') + ' ' + part(m, 'minute')
      : part(m, 'minute') + ' ' + part(v % 60, 'second');
}
export function formatDurationMins(minutes) {
  return formatDuration(Math.round(minutes * 60));
}
export function formatNumber(num) {
  return Number(num).toLocaleString('en-US', { maximumFractionDigits: 1 });
}

export function formatCurrencyUSD(num) {
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: 'USD',
    minimumFractionDigits: num < 1 ? 4 : 2,
    maximumFractionDigits: num < 1 ? 4 : 2,
  }).format(num || 0);
}

export function toTitleCase(value) {
  return String(value || '')
    .replaceAll('_', ' ')
    .trim()
    .split(/\s+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1).toLowerCase())
    .join(' ');
}
