import { openAntigravityModal } from '../providers/antigravity.js';
import { openCopilotModal } from '../providers/copilot.js';
import { closeProviderSettingsModal, openProviderSettingsModal } from '../settings/provider-dialog.js';
import { State } from '../state.js';
import { closeModal, openModal } from '../ui/detail.js';
import { hideDetailModal, showDetailModal } from '../ui/modal.js';
// Every .modal-overlay is shown by clearing [hidden]; style.css keys its
// visibility off .modal-overlay:not([hidden]). A regressed opener that only adds
// a class (the Copilot and Antigravity modals used to) leaves the overlay at
// opacity 0. These tests drive the openers and the shared open/close path.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

function modalDom() {
  document.body.innerHTML = `
    <button id="opener">open</button>
    <div class="modal-overlay" id="detail-modal" hidden>
      <div class="modal-content">
        <button class="modal-close" id="modal-close">x</button>
        <h2 id="modal-title"></h2>
        <div id="modal-body"></div>
      </div>
    </div>
    <div class="modal-overlay" id="provider-settings-modal" hidden>
      <div class="modal-content">
        <h2 id="provider-settings-title"></h2>
        <button class="modal-close" id="provider-settings-close">x</button>
        <div id="provider-settings-body"></div>
        <div id="provider-settings-feedback" hidden></div>
      </div>
    </div>`;
}

const antigravityQuota = {
  displayName: 'Gemini Pro',
  label: 'Gemini Pro',
  percent: 20,
  remainingPercent: 80,
  status: 'healthy',
  timeUntilResetSeconds: 3600,
};

beforeEach(() => {
  // The openers fire chart/cycles requests; a failed response short-circuits them.
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => ({ ok: false, status: 500, json: async () => ({}) })),
  );
  modalDom();
  document.getElementById('opener').focus();
});

afterEach(() => {
  // Close through the real path so the remembered opener does not leak.
  hideDetailModal(document.getElementById('detail-modal'));
  hideDetailModal(document.getElementById('provider-settings-modal'));
  document.body.innerHTML = '';
  State.currentQuotas = {};
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('recent quota cycles', () => {
  beforeEach(() => {
    vi.stubGlobal('Chart', undefined);
    State.currentQuotas.subscription = {
      percent: 25, usage: 25, limit: 100, timeUntilResetSeconds: 3600,
    };
  });

  const tbody = () => document.getElementById('modal-cycles-tbody');

  it('computes completed and active rates and treats identifiers as text', async () => {
    const cycle = {
      id: '<b>42</b>', cycleStart: '2026-01-01T00:00:00Z', cycleEnd: '2026-01-01T02:00:00Z',
      peakRequests: 54, totalDelta: 24,
    };
    const active = { ...cycle, id: 43, cycleEnd: null };
    vi.spyOn(Date, 'now').mockReturnValue(Date.parse('2026-01-01T01:00:00Z'));
    fetch.mockResolvedValue({ ok: true, json: async () => [active, cycle, cycle, cycle, cycle, cycle] });
    openModal('subscription');
    await vi.waitFor(() => expect(tbody().querySelectorAll('tr')).toHaveLength(5));
    const [first, second] = tbody().querySelectorAll('tr');
    expect(first.querySelector('.badge').textContent).toBe('Active');
    expect(first.lastElementChild.textContent).toBe('24/hr');
    expect(second.querySelector('b')).toBeNull();
    expect([...second.children].map(cell => cell.textContent)).toEqual([
      '#<b>42</b>', '2h 0m', '54', '24', '12/hr',
    ]);
  });

  it('does not let the first modal overwrite the next modal after a late response', async () => {
    let resolve;
    fetch.mockReturnValueOnce(new Promise(done => { resolve = done; }));
    openModal('subscription');
    const earlier = tbody();
    fetch.mockResolvedValueOnce({ ok: true, json: async () => [] });
    openModal('subscription');
    await vi.waitFor(() => expect(tbody().textContent).toBe('No cycles yet.'));
    resolve({ ok: true, json: async () => [{ id: 1, cycleStart: 'bad', totalDelta: 1 }] });
    await vi.waitFor(() => expect(earlier.querySelector('td:last-child').textContent).toBe('-'));
    expect(tbody().textContent).toBe('No cycles yet.');
  });

  it('replaces the loading row after a failed cycle request', async () => {
    vi.spyOn(console, 'warn').mockImplementation(() => {});
    openModal('subscription');
    await vi.waitFor(() => expect(tbody().textContent).toBe('Could not load cycles.'));
  });
});

describe('quota detail modal', () => {
  it('reveals the Copilot modal by clearing hidden and focuses its close button', () => {
    State.currentQuotas['copilot-premium_requests'] = {
      displayName: 'Premium Requests',
      unlimited: false,
      percent: 10,
      limit: 100,
      remaining: 90,
      status: 'healthy',
      timeUntilResetSeconds: 3600,
    };

    openCopilotModal('premium_requests');

    expect(document.getElementById('detail-modal').hidden).toBe(false);
    expect(document.activeElement).toBe(document.getElementById('modal-close'));
  });

  it('reveals the Antigravity modal by clearing hidden', () => {
    State.currentQuotas['antigravity-gemini-pro'] = antigravityQuota;

    openAntigravityModal('gemini-pro');

    expect(document.getElementById('detail-modal').hidden).toBe(false);
    expect(document.activeElement).toBe(document.getElementById('modal-close'));
  });

  it('opens the Gemini modal from Gemini state and fetches Gemini data', () => {
    State.currentQuotas['gemini-pro'] = { ...antigravityQuota, modelId: 'pro' };

    openAntigravityModal('pro', 'gemini');

    expect(document.getElementById('detail-modal').hidden).toBe(false);
    expect(document.getElementById('modal-title').textContent).toBe('Gemini Pro');
    const urls = fetch.mock.calls.map(([url]) => String(url));
    expect(urls.some(u => u.includes('/api/history?') && u.includes('provider=gemini'))).toBe(true);
    expect(urls.some(u => u.includes('provider=antigravity'))).toBe(false);
  });

  it('closes by setting hidden and hands focus back to the opener', () => {
    const modal = document.getElementById('detail-modal');
    showDetailModal(modal);
    expect(document.activeElement).toBe(document.getElementById('modal-close'));

    closeModal();

    expect(modal.hidden).toBe(true);
    expect(document.activeElement).toBe(document.getElementById('opener'));
  });

  it('returns focus to the re-rendered card when auto-refresh replaced the opener', () => {
    const markup = '<article class="quota-card" data-quota="premium_requests" data-provider="copilot" tabindex="0">card</article>';
    const grid = document.createElement('div');
    grid.innerHTML = markup;
    document.body.append(grid);
    grid.firstElementChild.focus();
    const modal = document.getElementById('detail-modal');
    showDetailModal(modal);

    // A refresh rebuilds the card grid while the modal is open.
    grid.innerHTML = markup;
    closeModal();

    expect(document.activeElement).toBe(grid.firstElementChild);
  });

  it('matches the replaced opener on provider as well as quota', () => {
    const grid = document.createElement('div');
    grid.innerHTML = '<article data-quota="weekly" data-provider="codex" tabindex="0">codex</article>';
    document.body.append(grid);
    grid.firstElementChild.focus();
    const modal = document.getElementById('detail-modal');
    showDetailModal(modal);

    grid.innerHTML = '<article data-quota="weekly" data-provider="anthropic" tabindex="0">anthropic</article>'
      + '<article data-quota="weekly" data-provider="codex" tabindex="0">codex</article>';
    closeModal();

    expect(document.activeElement).toBe(grid.lastElementChild);
  });

  it('leaves focus alone when asked to close a modal that is not open', () => {
    const other = document.createElement('button');
    document.body.append(other);
    other.focus();

    closeModal();

    expect(document.activeElement).toBe(other);
  });
});

describe('provider settings modal', () => {
  it('opens through the shared path and closes back to the opener', async () => {
    const modal = document.getElementById('provider-settings-modal');

    await openProviderSettingsModal('anthropic');

    expect(modal.hidden).toBe(false);
    expect(document.activeElement).toBe(document.getElementById('provider-settings-close'));

    closeProviderSettingsModal();

    expect(modal.hidden).toBe(true);
    expect(document.activeElement).toBe(document.getElementById('opener'));
  });

  it('does not move focus when an open modal is shown again', async () => {
    const modal = document.getElementById('provider-settings-modal');
    await openProviderSettingsModal('anthropic');
    const field = modal.querySelector('#provider-settings-body select, #provider-settings-body input');
    expect(field).not.toBeNull();
    field.focus();

    showDetailModal(modal);

    expect(document.activeElement).toBe(field);
    closeProviderSettingsModal();
    expect(document.activeElement).toBe(document.getElementById('opener'));
  });

  it('pulls focus back into the dialog when a re-render removed the focused field', async () => {
    const modal = document.getElementById('provider-settings-modal');
    await openProviderSettingsModal('anthropic');
    const field = modal.querySelector('#provider-settings-body select, #provider-settings-body input');
    field.focus();

    // The settings modal re-renders its body and shows itself again.
    await openProviderSettingsModal('anthropic');

    expect(document.activeElement).toBe(document.getElementById('provider-settings-close'));
  });
});
