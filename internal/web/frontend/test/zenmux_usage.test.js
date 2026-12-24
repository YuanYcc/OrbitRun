// @vitest-environment node
import assert from 'node:assert/strict';
import { afterEach, it, vi } from 'vitest';

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.resetModules();
});

it('TestZenmuxUsageRendering', async () => {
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

  const { zenmuxEndpointRowsHTML, zenmuxUsageBucketLabel, zenmuxUsageNumber, zenmuxUsageRowsHTML } =
    await import('../providers/zenmux.js');

  assert.equal(zenmuxUsageNumber(null), 'Unknown');
  assert.equal(zenmuxUsageNumber('0'), '0');
  assert.equal(zenmuxUsageNumber('9007199254740993'), '9,007,199,254,740,993');
  assert.equal(zenmuxUsageBucketLabel('202609031215'), '2026-09-03 12:15');
  let html = zenmuxUsageRowsHTML([
    { bizTime: '2026090312', modelSlug: 'x/<img>', tokens: null, requestCounts: '0' },
  ]);
  assert(html.includes('x/&lt;img&gt;'));
  assert(!html.includes('x/<img>'));
  assert(html.includes('Unknown'));
  assert(html.includes('>0<'));
  let endpoints = zenmuxEndpointRowsHTML([
    { endpointSlug: 'edge', requestCounts: '0', tokens: null, medianLatency: '12.5', medianThroughput: null },
  ]);
  assert(endpoints.includes('edge'));
  assert(endpoints.includes('Unknown'));
  assert(endpoints.includes('12.5'));
});

it('TestZenmuxUsageModelViewAndEndpoints', async () => {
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

  const { zenmuxEndpointRowsHTML, zenmuxFractionPercent, zenmuxGroupUsage, zenmuxUsageRowsHTML } =
    await import('../providers/zenmux.js');

  const rows = [
    { modelSlug: 'large', bizTime: '2026090112', requestCounts: '9007199254740993', tokens: '0.2' },
    { modelSlug: 'large', bizTime: '2026090113', requestCounts: '0.25', tokens: '0.1' },
    {
      modelSlug: 'less',
      bizTime: '2026090112',
      requestCounts: '9007199254740992',
      tokens: '999999999999999999999',
    },
    { modelSlug: 'unknown', bizTime: '2026090112', requestCounts: '1', tokens: '0' },
    { modelSlug: 'unknown', bizTime: '2026090113', requestCounts: null, tokens: null },
    { modelSlug: 'zero', bizTime: '2026090112', requestCounts: '0', tokens: '0' },
  ];
  assert(!zenmuxUsageRowsHTML(rows, 'model').includes('Time bucket'));
  const grouped = zenmuxGroupUsage(rows);
  assert.deepEqual(
    grouped.map((r) => r.modelSlug),
    ['large', 'less', 'zero', 'unknown'],
  );
  assert.equal(grouped[0].requestCounts, '9007199254740993.25');
  assert.equal(grouped[0].tokens, '0.3');
  assert.equal(grouped[3].requestCounts, null);
  assert.equal(grouped[3].tokens, null);
  const html = zenmuxUsageRowsHTML(grouped, 'model');
  assert(!html.includes('Time bucket'));
  assert(html.includes('9,007,199,254,740,993.25'));
  const intervals = zenmuxUsageRowsHTML(rows, 'interval');
  assert(intervals.includes('Time bucket'));
  assert(intervals.includes('2026-09-01 12:00'));
  const endpoint = {
    endpointSlug: 'edge/<img>',
    requestCounts: '0',
    tokens: null,
    medianLatency: '12.5',
    medianThroughput: null,
    requestRatio: '0',
  };
  let detail = zenmuxEndpointRowsHTML([endpoint], {
    mainEndpointSlug: 'edge/<img>',
    fastestEndpointSlug: 'edge/<img>',
    uptime: '0',
  });
  assert(detail.includes('edge/&lt;img&gt;'));
  assert(!detail.includes('edge/<img>'));
  assert(detail.includes('Main'));
  assert(detail.includes('Fastest'));
  assert(detail.includes('Success rate'));
  assert(detail.includes('0%'));
  assert(detail.includes('12.5'));
  detail = zenmuxEndpointRowsHTML([{ ...endpoint, requestRatio: null }], { uptime: null });
  assert(!detail.includes('Success rate'));
  assert(!detail.includes('Main'));
  assert(detail.includes('Unknown'));
  assert.equal(zenmuxFractionPercent('0.875'), '87.5%');
  assert.equal(zenmuxFractionPercent('1.01'), 'Unknown');
});

it('TestZenmuxUsageModelOrderAndRenderedValues', async () => {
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

  const { zenmuxGroupUsage, zenmuxUsageRowsHTML } = await import('../providers/zenmux.js');

  const rows = [
    { modelSlug: 'zeta', requestCounts: '7', tokens: '9007199254740993' },
    { modelSlug: 'beta', requestCounts: '7', tokens: '9007199254740992' },
    { modelSlug: 'delta', requestCounts: '3', tokens: '9007199254740992' },
    { modelSlug: 'alpha', requestCounts: '7', tokens: '9007199254740993' },
    { modelSlug: 'delta', requestCounts: '4', tokens: '1' },
  ];
  const html = zenmuxUsageRowsHTML(zenmuxGroupUsage(rows), 'model');
  const rendered = [...html.matchAll(/<tr><td>(.*?)<\/td><td>(.*?)<\/td><td>(.*?)<\/td><\/tr>/g)].map(
    (match) => match.slice(1),
  );
  assert.deepEqual(rendered, [
    ['alpha', '7', '9,007,199,254,740,993'],
    ['delta', '7', '9,007,199,254,740,993'],
    ['zeta', '7', '9,007,199,254,740,993'],
    ['beta', '7', '9,007,199,254,740,992'],
  ]);
});
