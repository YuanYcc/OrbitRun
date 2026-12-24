// @vitest-environment node
import assert from 'node:assert/strict';
import { afterEach, it, vi } from 'vitest';

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.resetModules();
});

it('TestZenmuxCardsModeStatusAndReset', async () => {
  const document = {
    getElementById: () => null,
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    documentElement: {},
  };
  const window = {
    addEventListener: () => {},
    location: {},
    matchMedia: () => ({ matches: false, addEventListener: () => {} }),
  };
  const localStorage = { getItem: () => null, setItem: () => {} };
  const sessionStorage = localStorage;
  const navigator = {};

  vi.stubGlobal('document', document);
  vi.stubGlobal('window', window);
  vi.stubGlobal('localStorage', localStorage);
  vi.stubGlobal('sessionStorage', sessionStorage);
  vi.stubGlobal('navigator', navigator);

  const { normalizeBothQuotas } = await import('../combined/entries.js');
  const { renderProviderKPIHTML } = await import('../combined/summary.js');
  const { zenmuxCardsHTML } = await import('../providers/zenmux.js');

  const future = new Date(Date.now() + 3600000).toISOString();
  const past = new Date(Date.now() - 3600000).toISOString();
  const rows = [
    { name: 'five_hour', utilization: 92, cardPercent: 8, cardLabel: 'Remaining', resetsAt: future },
    { name: 'weekly', resetsAt: past },
    { name: 'monthly', limit: 42 },
  ];
  for (const html of [
    zenmuxCardsHTML(rows),
    renderProviderKPIHTML(normalizeBothQuotas('zenmux', { quotas: rows }), 'zenmux'),
  ]) {
    assert(html.includes('8.0%'));
    assert(html.includes('Remaining'));
    assert(html.includes('data-status="critical"'));
    assert(html.includes('class="reset-time"'));
    assert(html.includes('data-reset-at="' + future + '"'));
    assert(html.includes('class="countdown zenmux-countdown"'));
    assert(!html.includes('data-reset-at="' + past + '"'));
    assert(!html.includes('id="countdown-zenmux'));
  }
});

it('TestZenmuxDashboardRendersKnownAndUnknownValues', async () => {
  const document = {
    getElementById: () => null,
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    documentElement: {},
  };
  const window = {
    addEventListener: () => {},
    location: {},
    matchMedia: () => ({ matches: false, addEventListener: () => {} }),
  };
  const localStorage = { getItem: () => null, setItem: () => {} };
  const sessionStorage = localStorage;
  const navigator = {};

  vi.stubGlobal('document', document);
  vi.stubGlobal('window', window);
  vi.stubGlobal('localStorage', localStorage);
  vi.stubGlobal('sessionStorage', sessionStorage);
  vi.stubGlobal('navigator', navigator);

  const { buildProviderCardDatasets } = await import('../combined/datasets.js');
  const { normalizeBothQuotas } = await import('../combined/entries.js');
  const { renderProviderKPIHTML } = await import('../combined/summary.js');
  const { zenmuxCardsHTML, zenmuxHistoryDatasets } = await import('../providers/zenmux.js');

  const rows = [
    {
      name: 'five_hour',
      displayName: '5-Hour Flows',
      utilization: 0,
      used: 0,
      limit: 800,
      remainingResets: 0,
      usedValueUsd: 1.88,
      maxValueUsd: 26.27,
    },
    { name: 'weekly', displayName: '7-Day Flows', used: null, limit: null },
    { name: 'monthly', displayName: 'Monthly Flow Limit', limit: 34560 },
  ];
  const html = zenmuxCardsHTML(rows);
  assert(html.includes('0.0%'));
  assert(html.includes('Early resets remaining: 0'));
  assert(html.includes('Usage unavailable'));
  assert(html.includes('34,560 flows'));
  assert(html.includes('Used value: $1.88'));
  assert(html.includes('Limit value: $26.27'));
  assert(!html.includes('NaN'));
  assert(!html.includes('monthly reset'));
  const charts = zenmuxHistoryDatasets(
    [
      {
        capturedAt: '2026-11-01T00:00:00Z',
        quotas: [{ name: 'five_hour', utilization: 0 }, { name: 'weekly' }],
      },
      { capturedAt: '2026-11-01T00:01:00Z', quotas: [{ name: 'five_hour' }] },
    ],
    '6h',
  );
  assert.equal(charts.length, 1);
  assert.equal(charts[0].data[0].y, 0);
  assert.equal(charts[0].data[1].y, null);
  assert.equal(charts[0].spanGaps, false);
  const bothQuotas = normalizeBothQuotas('zenmux', { quotas: rows });
  const bothHTML = renderProviderKPIHTML(bothQuotas, 'zenmux');
  assert(bothHTML.includes('Usage unavailable'));
  assert(!bothHTML.includes('NaN'));
  assert(bothHTML.includes('0.0%'));
  const bothCharts = buildProviderCardDatasets(
    'zenmux',
    [
      {
        capturedAt: '2026-11-01T00:00:00Z',
        quotas: [{ name: 'five_hour', utilization: 0 }, { name: 'weekly' }],
      },
    ],
    '6h',
  );
  assert.equal(bothCharts.length, 1);
  assert.equal(bothCharts[0].data[0].y, 0);
});
