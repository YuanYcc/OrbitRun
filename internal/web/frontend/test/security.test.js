import { escapeHTML, renderStatus } from '../dom.js';
import { renderNotificationItem } from '../notifications.js';
import { createAlibabaProviderSection, createMiniMaxProviderSection } from '../settings/accounts.js';
import { createProviderToggleRow } from '../settings/toggles.js';
import { State } from '../state.js';
import { renderSessionsTable } from '../tables/sessions.js';
import { afterEach, expect, it, vi } from 'vitest';

const input = '" data-injected="true"><i data-injected="true">A&B</i>';
afterEach(() => {
  document.body.replaceChildren();
  vi.restoreAllMocks();
});

it('treats alert identifiers, severity and content as data', () => {
  const root = document.createElement('div');
  root.append(renderNotificationItem({
    id: input, severity: input, message: input, title: input, provider: input, createdAt: new Date(),
  }));
  expect(root.querySelector('[data-injected]')).toBeNull();
  expect(root.querySelector('.notification-item').dataset.alertId).toBe(input);
  expect(root.querySelector('.notification-item-message').textContent).toBe(input);
});

it('keeps provider keys in the original attribute and escapes names once', () => {
  const row = createProviderToggleRow({ key: input, name: input, desc: input, vis: {} });
  expect(row.querySelector('[data-injected]')).toBeNull();
  expect(row.querySelector('input').dataset.provider).toBe(input);
  expect(row.querySelector('.settings-toggle-label').textContent).toContain(input);
});

it('preserves session IDs as data and rejects non-numeric counts as markup', () => {
  document.body.innerHTML = '<table><tbody id="sessions-tbody"></tbody></table>';
  State.allSessionsData = [{
    id: input, startedAt: '2026-01-01T00:00:00Z', endedAt: '2026-01-01T01:00:00Z',
    snapshotCount: input, maxSubRequests: input, maxSearchRequests: 0, maxToolRequests: 0,
  }];
  renderSessionsTable();
  expect(document.querySelector('[data-injected]')).toBeNull();
  expect(document.querySelector('.session-row').dataset.sessionId).toBe(input);
});

it('escapes all attribute delimiters', () => {
  expect(escapeHTML('a&<>"\'')).toBe('a&amp;&lt;&gt;&quot;&#39;');
  expect(escapeHTML(0)).toBe('0');
  expect(escapeHTML(null)).toBe('');
});

it.each([
  ['Alibaba', createAlibabaProviderSection],
  ['MiniMax', createMiniMaxProviderSection],
])('escapes %s account labels and regions exactly once', (provider, create) => {
  const root = create([{ id: input, name: input, region: input }, { id: 2, name: 'Work' }], null, {});
  expect(root.querySelector('[data-injected]')).toBeNull();
  expect(root.textContent).toContain(provider + ' account: ' + input + ' (' + input + ')');
});

it('keeps the path and translated status in separate DOM nodes', () => {
  const target = document.createElement('div');
  renderStatus(target, input, input);
  expect(target.querySelector('path').getAttribute('d')).toBe(input);
  expect(target.querySelector('[data-injected]')).toBeNull();
  expect(target.textContent).toBe(input);
});
