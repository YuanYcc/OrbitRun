import { API_BASE, authFetch } from '../api/http.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { State } from '../state.js';

// Built-in dashboard tab titles (must match server defaultProviderTabLabel).
export const DEFAULT_PROVIDER_TAB_LABELS = {
  synthetic: 'Synthetic',
  zai: 'Z.ai',
  anthropic: 'Anthropic',
  copilot: 'Copilot',
  codex: 'Codex',
  antigravity: 'Antigravity',
  minimax: 'MiniMax',
  openrouter: 'OpenRouter',
  gemini: 'Gemini',
  cursor: 'Cursor',
  grok: 'Grok',
  kimi: 'Kimi',
  mistral: 'Mistral',
  opencode: 'OpenCode Go',
  ollama: 'Ollama',
  muse: 'Muse',
  commandcode: 'Command Code',
  zenmux: 'Zenmux',
  alibaba: 'Alibaba',
  moonshot: 'Moonshot',
  deepseek: 'DeepSeek',
  'api-integrations': 'API Integrations',
  both: 'All',
};

function defaultProviderTabLabel(key) {
  if (!key) return '';
  if (DEFAULT_PROVIDER_TAB_LABELS[key]) return DEFAULT_PROVIDER_TAB_LABELS[key];
  return key.charAt(0).toUpperCase() + key.slice(1);
}

function isDashboardSpecialTab(key) {
  return key === 'both' || key === 'api-integrations';
}

function mergeDashboardProviderOrder(preferred, available) {
  const avail = Array.isArray(available) ? available.filter(Boolean) : [];
  const availSet = new Set(avail);
  const seen = new Set();
  const regular = [];
  const specials = [];
  const pushKey = (key) => {
    const k = String(key || '').trim().toLowerCase();
    if (!k || !availSet.has(k) || seen.has(k)) return;
    seen.add(k);
    if (isDashboardSpecialTab(k)) specials.push(k);
    else regular.push(k);
  };
  (Array.isArray(preferred) ? preferred : []).forEach(pushKey);
  // Newly available providers (e.g. Grok) join before special tabs.
  avail.forEach(pushKey);
  const specialOrder = ['api-integrations', 'both'];
  const orderedSpecials = [];
  specialOrder.forEach((k) => {
    if (specials.includes(k)) orderedSpecials.push(k);
  });
  specials.forEach((k) => {
    if (!orderedSpecials.includes(k)) orderedSpecials.push(k);
  });
  return regular.concat(orderedSpecials);
}

async function fetchDashboardTabOrderProviders() {
  // Only providers that appear as dashboard tabs (Dashboard toggle on).
  let providers = [];
  try {
    const res = await authFetch(`${API_BASE}/api/providers/status`);
    if (res.ok) {
      const data = await res.json();
      providers = Array.isArray(data.providers) ? data.providers : [];
    }
  } catch (e) {
    providers = [];
  }

  // Also honor in-memory toggles from this settings session (before full reload).
  const visMap = State.providerVisibility && typeof State.providerVisibility === 'object'
    ? State.providerVisibility
    : {};

  const items = providers
    .filter((p) => p && p.key)
    .filter((p) => {
      const local = visMap[p.key];
      if (local && typeof local === 'object' && Object.prototype.hasOwnProperty.call(local, 'dashboard')) {
        return local.dashboard !== false;
      }
      return p.dashboardVisible !== false;
    })
    .map((p) => ({
      key: p.key,
      defaultName: p.name || defaultProviderTabLabel(p.key),
      meta: 'Shown as a dashboard tab',
      dashboardVisible: true,
    }));

  // Special dashboard-only tabs (not in provider status list as first-class).
  if (State.apiIntegrationsVisibility?.dashboard !== false) {
    const already = items.some((i) => i.key === 'api-integrations');
    if (!already) {
      items.push({
        key: 'api-integrations',
        defaultName: defaultProviderTabLabel('api-integrations'),
        meta: 'Dashboard tools tab',
        dashboardVisible: true,
      });
    }
  }
  // "All" tab only when more than one real provider tab is visible.
  const realCount = items.filter((i) => i.key !== 'api-integrations' && i.key !== 'both').length;
  if (realCount > 1) {
    items.push({
      key: 'both',
      defaultName: defaultProviderTabLabel('both'),
      meta: 'Combined multi-provider view',
      dashboardVisible: true,
    });
  }
  return items;
}

export async function populateDashboardTabOrder() {
  const list = document.getElementById('dashboard-tab-order');
  if (!list) return;

  const providers = await fetchDashboardTabOrderProviders();
  if (providers.length === 0) {
    renderMarkup(list, '<li class="dashboard-tab-order-item dashboard-tab-order-empty"><span class="dashboard-tab-order-key">No providers available</span></li>');
    State.dashboardProvidersOrder = [];
    return;
  }

  const order = mergeDashboardProviderOrder(
    State.dashboardProvidersOrder,
    providers.map((p) => p.key),
  );
  State.dashboardProvidersOrder = order;
  const labels = State.dashboardProviderLabels && typeof State.dashboardProviderLabels === 'object'
    ? State.dashboardProviderLabels
    : {};
  const byKey = new Map(providers.map((p) => [p.key, p]));
  const ordered = order.map((key) => byKey.get(key)).filter(Boolean);

  const arrowUp = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 19V5M5 12l7-7 7 7"/></svg>';
  const arrowDown = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 5v14M19 12l-7 7-7-7"/></svg>';

  const pencilIcon = '<svg class="dashboard-tab-rename-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg>';

  renderMarkup(list, ordered.map((provider, index) => {
    const custom = labels[provider.key] || '';
    const placeholder = provider.defaultName || defaultProviderTabLabel(provider.key);
    const canUp = index > 0;
    const canDown = index < ordered.length - 1;
    return `
    <li class="dashboard-tab-order-item" draggable="true" tabindex="0" data-provider="${escapeHTML(provider.key)}">
      <div class="menubar-order-handle" aria-hidden="true" title="Drag to reorder"><span></span><span></span><span></span></div>
      <div class="dashboard-tab-order-fields">
        <span class="dashboard-tab-order-key">
          <span class="dashboard-tab-order-default">${escapeHTML(placeholder)}</span>
          <code class="dashboard-tab-order-id">${escapeHTML(provider.key)}</code>
        </span>
        <label class="dashboard-tab-rename">
          ${pencilIcon}
          <input type="text" class="dashboard-tab-order-label" data-provider="${escapeHTML(provider.key)}"
            maxlength="48" value="${escapeHTML(custom)}"
            placeholder="${escapeHTML(placeholder)}"
            title="Rename the ${escapeHTML(placeholder)} tab (leave blank for the default name)"
            aria-label="Rename tab for ${escapeHTML(placeholder)} (leave blank for default)">
        </label>
      </div>
      <div class="dashboard-tab-order-move">
        <button type="button" data-dashboard-move="up" data-provider="${escapeHTML(provider.key)}" ${canUp ? '' : 'disabled'} aria-label="Move ${escapeHTML(placeholder)} up" title="Move up">${arrowUp}</button>
        <button type="button" data-dashboard-move="down" data-provider="${escapeHTML(provider.key)}" ${canDown ? '' : 'disabled'} aria-label="Move ${escapeHTML(placeholder)} down" title="Move down">${arrowDown}</button>
      </div>
    </li>`;
  }).join(''));

  // Drag-and-drop
  list.querySelectorAll('.dashboard-tab-order-item').forEach((item) => {
    item.addEventListener('dragstart', () => {
      item.classList.add('dragging');
    });
    item.addEventListener('dragend', () => {
      item.classList.remove('dragging');
      syncDashboardTabOrderFromDOM();
      // Refresh move button disabled state without full re-render (preserves inputs).
      refreshDashboardTabMoveButtons();
    });
    // Don't start drag when editing the label input.
    const input = item.querySelector('.dashboard-tab-order-label');
    if (input) {
      input.addEventListener('mousedown', (e) => e.stopPropagation());
      input.addEventListener('pointerdown', (e) => e.stopPropagation());
      input.addEventListener('input', () => {
        const key = input.dataset.provider;
        if (!key) return;
        if (!State.dashboardProviderLabels || typeof State.dashboardProviderLabels !== 'object') {
          State.dashboardProviderLabels = {};
        }
        const val = (input.value || '').trim();
        if (!val || val === defaultProviderTabLabel(key)) {
          delete State.dashboardProviderLabels[key];
        } else {
          State.dashboardProviderLabels[key] = val.slice(0, 48);
        }
      });
    }
  });

  list.querySelectorAll('button[data-dashboard-move]').forEach((button) => {
    button.addEventListener('click', () => {
      const key = button.getAttribute('data-provider') || '';
      const dir = button.getAttribute('data-dashboard-move') || '';
      if (!key || !dir) return;
      moveDashboardTabItem(key, dir === 'up' ? -1 : 1);
    });
  });

  // Avoid stacking multiple dragover handlers on re-populate.
  if (!list.dataset.dragBound) {
    list.dataset.dragBound = '1';
    list.addEventListener('dragover', (event) => {
      event.preventDefault();
      const dragging = list.querySelector('.dashboard-tab-order-item.dragging');
      if (!dragging) return;
      const after = getDashboardTabDragAfterElement(list, event.clientY);
      if (!after) {
        list.appendChild(dragging);
      } else if (after !== dragging) {
        list.insertBefore(dragging, after);
      }
    }, { passive: false });
  }

  syncDashboardTabOrderFromDOM();
}

function getDashboardTabDragAfterElement(container, y) {
  const items = [...container.querySelectorAll('.dashboard-tab-order-item:not(.dragging)')];
  return items.reduce((closest, child) => {
    const box = child.getBoundingClientRect();
    const offset = y - box.top - box.height / 2;
    if (offset < 0 && offset > closest.offset) {
      return { offset, element: child };
    }
    return closest;
  }, { offset: Number.NEGATIVE_INFINITY, element: null }).element;
}

export function syncDashboardTabOrderFromDOM() {
  const list = document.getElementById('dashboard-tab-order');
  if (!list) return;
  State.dashboardProvidersOrder = [...list.querySelectorAll('.dashboard-tab-order-item[data-provider]')]
    .map((item) => item.dataset.provider)
    .filter(Boolean);

  const labels = {};
  list.querySelectorAll('.dashboard-tab-order-label[data-provider]').forEach((input) => {
    const key = input.dataset.provider;
    if (!key) return;
    const val = (input.value || '').trim();
    if (!val) return;
    if (val === defaultProviderTabLabel(key)) return;
    labels[key] = val.slice(0, 48);
  });
  State.dashboardProviderLabels = labels;
}

function refreshDashboardTabMoveButtons() {
  const list = document.getElementById('dashboard-tab-order');
  if (!list) return;
  const items = [...list.querySelectorAll('.dashboard-tab-order-item[data-provider]')];
  items.forEach((item, index) => {
    const up = item.querySelector('button[data-dashboard-move="up"]');
    const down = item.querySelector('button[data-dashboard-move="down"]');
    if (up) up.disabled = index === 0;
    if (down) down.disabled = index === items.length - 1;
  });
}

function moveDashboardTabItem(providerKey, delta) {
  const list = document.getElementById('dashboard-tab-order');
  if (!list) return;
  const items = [...list.querySelectorAll('.dashboard-tab-order-item[data-provider]')];
  const index = items.findIndex((el) => el.dataset.provider === providerKey);
  if (index < 0) return;
  const next = index + delta;
  if (next < 0 || next >= items.length) return;
  const el = items[index];
  if (delta < 0) {
    list.insertBefore(el, items[next]);
  } else {
    list.insertBefore(items[next], el);
  }
  syncDashboardTabOrderFromDOM();
  refreshDashboardTabMoveButtons();
}
