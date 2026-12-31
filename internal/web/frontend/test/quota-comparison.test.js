// SPDX-License-Identifier: AGPL-3.0-only
import { readFileSync } from 'node:fs';
import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest';
import { renderMarkup } from '../dom.js';
import { createComparison, windowStatus } from '../platforms/quota-comparison.js';

const now = Date.parse('2026-12-29T20:30:00Z');
const stamp = minutes => new Date(now + minutes * 60000).toISOString();
const reading = { key: 'five_hour', pct: 20, fresh: true, observedAt: stamp(-5), resetsAt: stamp(60) };
const rows = ['codex', 'claude-code', 'gemini', 'dsh'].map(id => ({
  id, name: id, windows: id === 'dsh'
    ? [{ key: 'five_hour', na: true }, { key: 'seven_day', na: true }]
    : [reading, { ...reading, key: 'seven_day', resetsAt: stamp(2880) }],
}));

describe('quota window status', () => {
  it('evaluates each window at the threshold and respects the near-empty floor', () => {
    expect(windowStatus(reading, now, 20)).toBe('enough');
    expect(windowStatus(reading, now, 20.1)).toBe('below');
    expect(windowStatus({...reading, pct: 1}, now, 0)).toBe('below');
    expect(windowStatus({...reading, pct: 0}, now, 0)).toBe('empty');
    expect(windowStatus({...reading, resetsAt: undefined}, now, 20)).toBe('noReset');
    expect(windowStatus({...reading, observedAt: stamp(-15)}, now, 20)).toBe('enough');
    expect(windowStatus(reading, now, NaN)).toBe('unchecked');
  });

  it('distinguishes elapsed resets, stale readings, missing data and inapplicable windows', () => {
    for (const [patch, status] of [
      [{ resetsAt: stamp(0) }, 'elapsed'], [{ resetsAt: 'invalid' }, 'invalidTime'],
      [{ resetsAt: '2030' }, 'invalidTime'], [{ resetsAt: '2030-12-04T18:30:00' }, 'invalidTime'],
      [{ observedAt: stamp(-16) }, 'stale'], [{ fresh: false }, 'stale'],
      [{ observedAt: undefined }, 'invalidTime'], [{ observedAt: stamp(1) }, 'invalidTime'],
      [{ pct: NaN }, 'missing'], [{ pct: null }, 'missing'], [{ pct: -1 }, 'missing'],
      [{ pct: 101 }, 'missing'], [{ na: true }, 'na'], [{ unavailable: true }, 'unavailable'],
    ]) expect(windowStatus({...reading, ...patch}, now, 20)).toBe(status);
  });
});

describe('quota comparison', () => {
  const el = id => document.getElementById(id);
  const slots = () => [...el('quota-compare').querySelectorAll('select')];
  const checks = () => [...el('quota-compare').querySelectorAll('input[type=checkbox]')];
  let update, download;
  beforeEach(() => {
    vi.spyOn(Date, 'now').mockReturnValue(now);
    vi.stubGlobal('slLang', () => 'en');
    vi.stubGlobal('slT', key => key);
    const html = readFileSync('../templates/dashboard.html', 'utf8');
    const monitor = html.slice(html.indexOf('<section class="agent-monitor"'), html.indexOf('<div id="agent-list"'));
    renderMarkup(document.body, monitor.replace(/\{\{[^}]*\}\}/g, ''));
    download = vi.fn();
    update = createComparison(() => null, download);
    update(rows, [rows[1], rows[0]]);
    el('quota-compare-open').click();
  });
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    document.body.replaceChildren();
  });

  it('starts from the filtered order, prevents duplicates and exports only chosen resets', () => {
    expect(slots().map(s => s.value)).toEqual(['claude-code', 'codex']);
    expect(slots()[0].querySelector('option[value=codex]').disabled).toBe(true);
    expect(el('quota-compare-export').disabled).toBe(true);
    checks()[1].click();
    checks()[2].click();
    el('quota-compare-count').click();
    expect(slots().map(s => s.value)).toEqual(['claude-code', 'codex', 'gemini']);
    expect(checks().filter(c => c.checked)).toHaveLength(2);
    el('quota-compare-export').click();
    expect(download.mock.calls[0][0].map(e => [e.id, e.key])).toEqual([
      ['codex', 'five_hour'], ['claude-code', 'seven_day'],
    ]);
    slots()[1].value = 'dsh';
    slots()[1].dispatchEvent(new Event('change'));
    expect(checks().filter(c => c.checked)).toHaveLength(1);
    expect(checks()).toHaveLength(4);
    el('quota-compare-all').click();
    expect(checks().every(c => c.checked)).toBe(true);
    el('quota-compare-all').click();
    expect(checks().some(c => c.checked)).toBe(false);
  });

  it('retains focus, discards changed resets and clears the comparison after a failed read', () => {
    checks()[0].click();
    checks()[1].focus();
    update([{ ...rows[1], windows: [{...reading, resetsAt: stamp(61)}, rows[1].windows[1]] }, rows[0]], []);
    expect(checks()[0].checked).toBe(false);
    expect(document.activeElement === checks()[1]).toBe(true);
    expect(el('quota-compare-notice').textContent).toBe('planner.changed');
    update([], []);
    expect(el('quota-compare').open).toBe(false);
    expect(el('quota-compare-open').hidden).toBe(true);
    expect(checks()).toHaveLength(0);
  });

  it('shows the effective cutoff when the configured minimum is below the one percent floor', () => {
    expect(el('quota-compare-rule').textContent).toBe('planner.rule');
    el('agent-min-remaining').value = '0';
    update(rows, rows);
    expect(el('quota-compare-rule').textContent).toBe('planner.floor');
    expect(el('quota-compare-rows').querySelector('i').style.left).toBe('1%');
  });

  it('keeps the native picker mounted during background refresh and clears it if its tool disappears', () => {
    const picker = slots()[0];
    picker.focus();
    update(rows, rows);
    expect(document.activeElement === picker).toBe(true);
    expect(slots()[0] === picker).toBe(true);
    update([rows[0]], [rows[0]]);
    expect(el('quota-compare').open).toBe(false);
    el('quota-compare-open').click();
    expect(slots().map(s => s.value)).toEqual(['codex']);
    expect(el('quota-compare-count').hidden).toBe(true);
  });

  it('does not silently export just the surviving half of a selection', () => {
    const soon = {...rows[0], windows: [{ ...reading, resetsAt: stamp(1) }, rows[0].windows[1]]};
    update([soon, rows[1]], []);
    checks()[2].click();
    checks()[3].click();
    Date.now.mockReturnValue(now + 2 * 60000);
    el('quota-compare-export').click();
    expect(download).not.toHaveBeenCalled();
    expect(checks().filter(c => c.checked)).toHaveLength(1);
    update([soon, rows[1]], []);
    expect(el('quota-compare-notice').textContent).toBe('planner.changed');
    el('quota-compare-export').click();
    expect(download.mock.calls[0][0].map(e => [e.id, e.key])).toEqual([['codex', 'seven_day']]);
  });

  it('rechecks eligibility on export even after the tab slept', () => {
    el('quota-compare-all').click();
    Date.now.mockReturnValue(now + 11 * 60000);
    el('quota-compare-export').click();
    expect(download).not.toHaveBeenCalled();
    expect(checks()).toHaveLength(0);
    expect(el('quota-compare-export').disabled).toBe(true);
    expect(el('quota-compare-notice').textContent).toBe('planner.changed');
  });
});
