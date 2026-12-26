import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { afterEach, it, vi } from 'vitest';
import { renderProviderKPIHTML } from '../combined/summary.js';
import { renderBalanceCards } from '../providers/balance.js';

afterEach(() => {
  vi.useRealTimers();
  document.body.replaceChildren();
  delete window.OnWatchPeak;
});

it('TestCursorCredentialWritePendingDot', () => {
  const quota = { name: 'total_usage', cardPercent: 25, credentialWritesPending: true };
  let html = renderProviderKPIHTML([quota], 'cursor');
  assert.ok(html.includes('cursor-credential-write-dot'), html);
  assert.ok(html.includes('title="Credential writes pending - OAuth refresh blocked"'), html);
  assert.ok(html.includes('25.0%'), 'last-known quota must remain visible');
  quota.credentialWritesPending = false;
  html = renderProviderKPIHTML([quota], 'cursor');
  assert.ok(!html.includes('cursor-credential-write-dot'), html);
});

it('TestDashboardPeakChipRendering', () => {
  window.OnWatchPeak = createRequire(import.meta.url)('../../static/peak-hours.js');
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2026-10-22T07:50:00Z'));
  // Both view KPI cards.
  let kpi = renderProviderKPIHTML([{ name: 'five_hour', cardPercent: 20, status: 'healthy' }], 'commandcode');
  assert.ok(kpi.includes('Peak till 2h 10m'), kpi);
  assert.ok(kpi.includes('peak-chip-wrap'), kpi);
  assert.ok(kpi.includes('peak $0.30 / $1.20'), kpi);

  kpi = renderProviderKPIHTML([{ name: 'five_hour', cardPercent: 20, status: 'healthy' }], 'opencode');
  assert.ok(kpi.includes('DeepSeek V4.1 Flash / V4 Pro'), kpi);

  kpi = renderProviderKPIHTML([{ name: 'balance', cardPercent: 20, status: 'healthy' }], 'deepseek');
  assert.ok(kpi.includes('peak-chip-wrap'), kpi);

  // Anthropic gets no chip on the both view.
  kpi = renderProviderKPIHTML([{ name: 'five_hour', cardPercent: 20, status: 'healthy' }], 'anthropic');
  assert.ok(!kpi.includes('peak-chip'), kpi);

  // DeepSeek balance card (single tab).
  const container = document.createElement('div');
  container.id = 'quota-grid-deepseek';
  document.body.append(container);
  renderBalanceCards('deepseek', { status: 'healthy', currency: 'USD', total: 4.2 }, 'quota-grid-deepseek');
  assert.ok(container.innerHTML.includes('peak-chip-wrap'), container.innerHTML);
  assert.ok(container.innerHTML.includes('Total Balance'), container.innerHTML);

  vi.setSystemTime(new Date('2026-10-24T12:00:00Z'));
  kpi = renderProviderKPIHTML([{ name: 'five_hour', cardPercent: 20, status: 'healthy' }], 'opencode');
  assert.ok(kpi.includes('Off-peak till 37h'), kpi);
});
