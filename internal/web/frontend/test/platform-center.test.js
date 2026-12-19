// SPDX-License-Identifier: AGPL-3.0-only
import { describe, expect, it } from 'vitest';
import {
  project,
  moveVisible,
  detected,
  compactValue,
  filterCatalog,
} from '../platforms/center.js';

const catalog = [
  {
    key: 'anthropic',
    agent: 'claude-code',
    name: 'Claude Code',
    configured: true,
  },
  { key: 'codex', agent: 'codex', name: 'Codex CLI', pinned: true },
  { key: 'kimi', agent: 'kimi', name: 'Kimi Code', hidden: true },
  {
    key: 'cursor',
    agent: 'cursor',
    name: 'Cursor',
    trashed: true,
    pinned: true,
  },
  { key: 'gemini', agent: 'gemini', name: 'Gemini CLI' },
  { key: 'moonshot', name: 'Moonshot' },
];
const rows = catalog
  .filter((p) => p.agent)
  .map((p) => ({ id: p.agent, provider: p.key }));
describe('platform center', () => {
  it('projects the same provider preferences on agent rows and multi-account cards', () => {
    expect(project(rows, catalog).map((r) => r.id)).toEqual([
      'codex',
      'claude-code',
      'gemini',
    ]);
    const cards = [
      { provider: 'kimi' },
      { provider: 'moonshot' },
      { provider: 'cursor' },
      { provider: 'codex', id: 1 },
      { provider: 'codex', id: 2 },
    ];
    expect(project(cards, catalog)).toEqual([cards[3], cards[4], cards[1]]);
  });
  it('leaves hidden slots and pin boundaries alone when reordering', () => {
    expect(moveVisible(rows, catalog, 'claude-code', 1)).toEqual([
      'gemini',
      'codex',
      'kimi',
      'cursor',
      'claude-code',
    ]);
    expect(moveVisible(rows, catalog, 'codex', 1)).toBeNull();
    expect(moveVisible(rows, catalog, 'kimi', 1)).toBeNull();
  });
  it('filters by tool name, provider alias and archive status', () => {
    expect(filterCatalog(catalog, 'active', 'ANTHROPIC')).toEqual([catalog[0]]);
    expect(filterCatalog(catalog, 'trash', ' cur ')).toEqual([catalog[3]]);
    expect(filterCatalog(catalog, 'hidden', '')).toEqual([catalog[2]]);
    expect(filterCatalog(catalog, 'active', 'cursor')).toEqual([]);
  });
  it('does not label unavailable accounts as detected or assume a balance', () => {
    expect(detected(catalog[0], {})).toBe(true);
    expect(detected(catalog[1], { status: 'unavailable' })).toBe(false);
    expect(detected(catalog[1], { installation: { detected: true } })).toBe(
      true,
    );
    expect(compactValue({ pct: 0, fresh: true })).toBe('0%');
    expect(compactValue({ pct: 99.567, fresh: true })).toBe('99.57%');
    for (const reading of [
      {},
      { pct: 95, fresh: false },
      { pct: 101, fresh: true },
      { pct: null, fresh: true },
    ])
      expect(compactValue(reading)).toBe('–');
  });
});
