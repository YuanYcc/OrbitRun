// SPDX-License-Identifier: AGPL-3.0-only
import { readFileSync } from 'node:fs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { renderMarkup } from '../dom.js';
import { filterAgents, upcomingResets, resetCalendar, initPlanner } from '../platforms/reset-planner.js';

const now = Date.parse('2026-12-29T20:30:00Z');
const stamp = minutes => new Date(now + minutes * 60000).toISOString();
const reading = (key, minutes, pct = 60) => ({
  key, pct, fresh: true, observedAt: stamp(-5), resetsAt: stamp(minutes),
});
const agents = [
  { id: 'codex', name: 'Codex CLI', provider: 'codex', bucket: 'below',
    windows: [reading('five_hour', 12, 0), reading('seven_day', 1440)] },
  { id: 'claude-code', name: 'Claude Code', provider: 'anthropic', bucket: 'enough',
    windows: [reading('five_hour', 6), reading('seven_day', 3000)] },
  { id: 'dsh', name: 'DeepSeek Harness', bucket: 'na', windows: [] },
  { id: 'gemini', name: 'Gemini CLI', bucket: 'unknown', windows: [] },
];

describe('agent planner', () => {
  it('intersects tool search with quota status while retaining the chosen order', () => {
    expect(filterAgents(agents, 'all', ' cli ')).toEqual([agents[0], agents[3]]);
    expect(filterAgents(agents, 'enough', 'ANThro')).toEqual([agents[1]]);
    expect(filterAgents(agents, 'below', 'claude-code')).toEqual([]);
    expect(filterAgents(agents, 'na', '')).toEqual([agents[2]]);
    expect(filterAgents(agents, 'unknown', '')).toEqual([agents[3]]);
  });

  it('orders each window separately across midnight, including zero and the horizon boundary', () => {
    const resets = upcomingResets(agents, now, 24);
    expect(resets.map(r => [r.id, r.key, r.pct])).toEqual([
      ['claude-code', 'five_hour', 60], ['codex', 'five_hour', 0], ['codex', 'seven_day', 60],
    ]);
    expect(upcomingResets(agents, now, 168)).toHaveLength(4);
    expect(agents[0].id).toBe('codex');
  });

  it('never extrapolates a missing, stale, invalid or elapsed window from its sibling', () => {
    for (const delta of [
      {fresh: false}, {pct: null}, {pct: -1}, {pct: 101}, {pct: NaN},
      {observedAt: stamp(-16)}, {observedAt: stamp(1)}, {observedAt: undefined},
      {resetsAt: 'bad'}, {resetsAt: stamp(-1)}, {resetsAt: stamp(0)},
    ]) {
      const windows = [{...reading('five_hour', 2), ...delta}, reading('seven_day', 10)];
      expect(upcomingResets([{...agents[0], windows}], now, 24).map(r => r.key)).toEqual(['seven_day']);
    }
    expect(upcomingResets(agents, now + 11 * 60000, 24)).toEqual([]);
  });

  it('exports unique transparent UTC calendar events without balances or account metadata', () => {
    const rows = [{ ...agents[0], name: '名称'.repeat(30) + ',x;z\\test\nATTENDEE:a', account: 'private' }];
    const events = upcomingResets(rows, now, 24);
    const calendar = resetCalendar(events, now, e => e.name + ' / ' + e.key);
    expect(calendar).toContain('DTSTAMP:20261229T203000Z\r\n');
    expect(calendar).toContain('DTSTART:20261229T204200Z\r\n');
    expect(calendar).toContain('DTSTART:20261230T203000Z\r\n');
    expect(calendar).toContain('TRANSP:TRANSPARENT\r\n');
    expect(calendar).not.toMatch(/private|VALARM|\r\nATTENDEE|%/);
    expect(calendar.replaceAll('\r\n ', '')).toContain('\\,x\\;z\\\\test\\nATTENDEE:a');
    expect(new Set(calendar.match(/^UID:.+/gm)).size).toEqual(2);
    expect(calendar.endsWith('END:VCALENDAR\r\n')).toBe(true);
    for (const line of calendar.split('\r\n')) {
      expect(new TextEncoder().encode(line).length).toBeLessThanOrEqual(75);
    }
  });
});

describe('agent planner in the dashboard template', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    document.body.replaceChildren();
  });

  it('keeps the filter across data refreshes, drops expired resets and clears a failed read', () => {
    vi.spyOn(Date, 'now').mockReturnValue(now);
    vi.stubGlobal('slLang', () => 'en');
    vi.stubGlobal('slT', key => key);
    const template = readFileSync('../templates/dashboard.html', 'utf8');
    const monitor = template.slice(
      template.indexOf('<section class="agent-monitor"'),
      template.indexOf('</section>', template.indexOf('id="agent-list"')) + '</section>'.length,
    );
    renderMarkup(document.body, monitor.replace(/\{\{[^}]*\}\}/g, ''));
    const el = selector => document.querySelector(selector);
    renderMarkup(el('#agent-list'), `
      <div class="agent-row"><div data-agent-id="codex"></div></div>
      <div class="agent-row"><div data-agent-id="claude-code"></div></div>`);
    const update = initPlanner(() => null);
    update(agents.slice(0, 2), true);
    el('[data-bucket=below]').click();
    expect(el('#agent-list .agent-row:last-child').hidden).toBe(true);
    expect(el('#reset-download').disabled).toBe(false);
    expect(el('#reset-events').childElementCount).toBe(2);
    Date.now.mockReturnValue(now + 11 * 60000);
    update(agents.slice(0, 2), true);
    expect(el('[data-bucket=below]').getAttribute('aria-pressed')).toBe('true');
    expect(el('#reset-download').disabled).toBe(true);
    expect(el('#reset-events').childElementCount).toBe(0);
    update([]);
    expect(el('#reset-planner').hidden).toBe(true);
    expect(el('#agent-results').hidden).toBe(true);
    expect(el('#agent-compare-summary').classList.contains('visually-hidden')).toBe(false);
  });
});
