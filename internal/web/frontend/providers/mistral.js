import { API_BASE, authFetch } from '../api/http.js';
import { renderMarkup } from '../dom.js';
import { reportDashboardError } from '../errors.js';

// Mistral is tracked differently from other providers, so the settings
// window and a one-time panel on the Mistral page explain it in plain words.
// Both render from this one list so they cannot drift apart.
const MISTRAL_INTRO_DISMISSED_KEY = 'onwatch-mistral-intro-dismissed';
function mistralIntroPoints(where) {
  const manual =
    where === 'settings'
      ? 'choose <strong>Manual cookies</strong> below'
      : "choose <strong>Manual cookies</strong> in Mistral's settings";
  return [
    "<strong>Uses your browser login.</strong> Unlike most providers, Mistral isn't tracked with an API key. OrbitRun reads your usage from the Mistral website using the login saved in your browser. It only reads Mistral's own login cookies, and never saves them.",
    "<strong>On a Mac, you may see a password prompt.</strong> macOS may ask for your Mac password so OrbitRun can read your browser's saved logins. If browser access is denied, right-click the OrbitRun menubar icon and choose <strong>Grant Browser Access</strong>, then pick the folder it suggests. OrbitRun retries after access is granted. You can also use <strong>Retry connection</strong> after signing in or allowing a credential prompt.",
    '<strong>Prefer not to use your browser?</strong> Sign in to Mistral with Firefox, which avoids the password prompt, or ' +
      manual +
      ' and paste your Mistral cookie yourself.',
  ];
}
export function mistralIntroHTML(where) {
  const items = mistralIntroPoints(where)
    .map((p) => `<li>${p}</li>`)
    .join('');
  return `<p class="provider-intro-title">How Mistral tracking works</p><ul class="provider-intro-list">${items}</ul>`;
}
function renderMistralIntro() {
  const panel = document.getElementById('mistral-intro');
  if (!panel || panel.dataset.ready === '1') return;
  panel.dataset.ready = '1';
  let dismissed = false;
  try {
    dismissed = localStorage.getItem(MISTRAL_INTRO_DISMISSED_KEY) === '1';
  } catch (e) {
    reportDashboardError('renderMistralIntro', e);
  }
  if (dismissed) return;
  renderMarkup(
    panel,
    mistralIntroHTML('page') + '<button type="button" class="provider-intro-dismiss">Got it</button>',
  );
  panel.querySelector('.provider-intro-dismiss').addEventListener('click', () => {
    panel.hidden = true;
    try {
      localStorage.setItem(MISTRAL_INTRO_DISMISSED_KEY, '1');
    } catch (e) {
      reportDashboardError('renderMistralIntro', e);
    }
  });
  panel.hidden = false;
}
export const mistralDisplayNames = {
  api_included: 'Included API usage',
  vibe_included: 'Included Vibe Code usage',
};
export const mistralChartColors = {
  api_included: { border: '#ff7000', bg: 'rgba(255,112,0,.08)' },
  vibe_included: { border: '#f5b400', bg: 'rgba(245,180,0,.08)' },
};
export function mistralMoney(value, currency) {
  if (value == null || !Number.isFinite(value)) return 'Unavailable';
  try {
    return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(value);
  } catch {
    return value.toFixed(2) + ' ' + (currency || '');
  }
}
let mistralRecovery = null;
let mistralConnectionData = null;
function renderMistralConnection(data) {
  const element = document.getElementById('mistral-connection-status');
  if (!element) return;
  if (!window.MistralRecovery) {
    element.textContent = data.connection?.message || '';
    return;
  }
  mistralConnectionData = data;
  if (!mistralRecovery) {
    mistralRecovery = new window.MistralRecovery({
      root: element,
      endpoint: `${API_BASE}/api/mistral/retry`,
      refresh: async (signal) => {
        const response = await authFetch(`${API_BASE}/api/current?provider=mistral`, { signal });
        if (!response.ok) throw new Error('Mistral status unavailable');
        const fresh = await response.json();
        renderMistralCards(fresh);
        return fresh.connection;
      },
      render: () => {
        renderMarkup(
          element,
          mistralRecovery.markup(mistralConnectionData.connection, mistralConnectionData.status),
        );
      },
    });
  }
  renderMarkup(element, mistralRecovery.markup(data.connection, data.status));
}
export function renderMistralCards(data) {
  renderMistralIntro();
  const container = document.getElementById('quota-grid-mistral');
  if (!container) return;
  container.replaceChildren();
  const add = (title, value, detail, footer, pct, name) => {
    const card = document.createElement('article');
    card.className = 'quota-card';
    card.dataset.provider = 'mistral';
    if (name) {
      card.dataset.quota = name;
      card.tabIndex = 0;
      card.setAttribute('role', 'button');
    }
    const h = document.createElement('h2');
    h.className = 'quota-title';
    h.textContent = title;
    card.append(h);
    const v = document.createElement('p');
    v.className = 'usage-percent';
    v.textContent = value;
    card.append(v);
    const d = document.createElement('p');
    d.className = 'usage-fraction';
    d.textContent = detail;
    card.append(d);
    if (Number.isFinite(pct)) {
      const bar = document.createElement('div');
      bar.className = 'progress-bar';
      bar.setAttribute('role', 'progressbar');
      bar.setAttribute('aria-valuemin', '0');
      bar.setAttribute('aria-valuemax', '100');
      bar.setAttribute('aria-valuenow', String(Math.min(100, pct)));
      const fill = document.createElement('div');
      fill.className = 'progress-fill';
      fill.style.width = Math.max(0, Math.min(100, pct)) + '%';
      bar.append(fill);
      card.append(bar);
    }
    const f = document.createElement('p');
    f.className = 'reset-time';
    f.textContent = footer;
    card.append(f);
    container.append(card);
  };
  for (const name of ['api_included', 'vibe_included']) {
    const q = (data.quotas || []).find((q) => q.name === name);
    if (!q) {
      add(mistralDisplayNames[name], 'Unavailable', 'Waiting for allowance data', '', null, name);
      continue;
    }
    const pct = q.cardPercent ?? q.utilization;
    add(
      mistralDisplayNames[name],
      pct.toFixed(1) + '%',
      q.percentOnly
        ? 'Allowance amount unavailable'
        : mistralMoney(q.used, q.currency) +
            ' / ' +
            mistralMoney(q.limit, q.currency) +
            ' · ' +
            mistralMoney(q.remaining, q.currency) +
            ' remaining',
      (q.isStale ? 'Stale · ' : '') +
        'Updated ' +
        new Date(q.lastUpdatedAt).toLocaleString() +
        (q.resetsAt ? ' · Resets ' + new Date(q.resetsAt).toLocaleDateString() : ''),
      pct,
      name,
    );
  }
  const b = data.billing || {};
  if (data.showBilling !== false) {
    add(
      'Pay-as-you-go spend',
      mistralMoney(b.amount, b.currency),
      b.amount == null
        ? 'Mistral has not returned a reliable spend amount.'
        : new Date(b.periodStart).toLocaleDateString() + ' - ' + new Date(b.periodEnd).toLocaleDateString(),
      b.capturedAt && b.amount != null
        ? (b.status === 'stale' ? 'Stale · ' : '') + 'Updated ' + new Date(b.capturedAt).toLocaleString()
        : 'You can hide PAYG in Settings > Providers > Mistral.',
      null,
    );
  }
  renderMistralConnection(data);
}
