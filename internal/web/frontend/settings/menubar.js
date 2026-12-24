import { API_BASE, authFetch } from '../api/http.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { State } from '../state.js';

async function fetchMenubarProviders() {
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

  if (providers.length === 0) {
    return [];
  }

  const providerByKey = new Map(providers.map(p => [p.key, p]));
  const codexStatus = providerByKey.get('codex') || null;
  const items = providers
    .filter(p => p.key !== 'codex')
    .map(p => ({
      key: p.key,
      name: p.name,
      meta: `${p.pollingEnabled === false ? 'Telemetry Off' : 'Telemetry On'} · ${p.dashboardVisible === false ? 'Hidden from dashboard' : 'Visible in dashboard'}`,
      dashboardVisible: p.dashboardVisible !== false,
    }));

  try {
    const res = await authFetch(`${API_BASE}/api/codex/profiles`);
    if (res.ok) {
      const data = await res.json();
      const profiles = Array.isArray(data.profiles) ? data.profiles : [];
      // Always use account-scoped keys (codex:1) so settings match menubar card
      // IDs. A bare "codex" key used to drop single-account Codex after save
      // (visible_providers filter is exact-match against "codex:N" cards).
      if (profiles.length >= 1) {
        profiles.forEach(profile => {
          const key = `codex:${profile.id}`;
          items.push({
            key,
            name: profiles.length > 1 ? `Codex - ${profile.name}` : (codexStatus?.name || 'Codex'),
            meta: profiles.length > 1
              ? 'Per-account Codex usage'
              : `${codexStatus?.pollingEnabled === false ? 'Telemetry Off' : 'Telemetry On'} · ${codexStatus?.dashboardVisible === false ? 'Hidden from dashboard' : 'Visible in dashboard'}`,
            dashboardVisible: codexStatus ? codexStatus.dashboardVisible !== false : true,
          });
        });
        return items;
      }
    }
  } catch (e) {
    reportDashboardError('fetchMenubarProviders', e);
  }

  if (codexStatus) {
    // Last resort when profiles API is unavailable; backend also accepts bare
    // "codex" as matching any codex:N card.
    items.push({
      key: 'codex',
      name: codexStatus.name || 'Codex',
      meta: `${codexStatus.pollingEnabled === false ? 'Telemetry Off' : 'Telemetry On'} · ${codexStatus.dashboardVisible === false ? 'Hidden from dashboard' : 'Visible in dashboard'}`,
      dashboardVisible: codexStatus.dashboardVisible !== false,
    });
  }

  return items;
}

export async function populateMenubarProviderOrder() {
  const list = document.getElementById('menubar-provider-order');
  if (!list) return;

  const providers = await fetchMenubarProviders();
  State.menubarProviders = providers.slice();
  if (providers.length === 0) {
    renderMarkup(list, '<li class="menubar-order-item"><div class="menubar-order-copy"><span class="menubar-order-name">No providers available</span><span class="menubar-order-meta">Configure providers first to control menubar ordering.</span></div></li>');
    return;
  }

  const order = Array.isArray(State.menubarProviderOrder) ? State.menubarProviderOrder : [];
  const indexByKey = new Map(order.map((key, index) => [key, index]));
  providers.sort((a, b) => {
    const left = indexByKey.has(a.key) ? indexByKey.get(a.key) : Number.MAX_SAFE_INTEGER;
    const right = indexByKey.has(b.key) ? indexByKey.get(b.key) : Number.MAX_SAFE_INTEGER;
    if (left !== right) return left - right;
    return a.name.localeCompare(b.name);
  });
  State.menubarProviderOrder = providers.map(provider => provider.key);

  const knownKeys = new Set(providers.map(provider => provider.key));
  const explicitVisible = Array.isArray(State.menubarVisibleProviders)
    ? State.menubarVisibleProviders.filter((providerKey) => knownKeys.has(providerKey))
    : [];
  const visibleSet = new Set(explicitVisible);
  const showAll = visibleSet.size === 0;

  const tabLabels = State.dashboardProviderLabels && typeof State.dashboardProviderLabels === 'object'
    ? State.dashboardProviderLabels
    : {};
  renderMarkup(list, providers.map(provider => {
    const visible = showAll || visibleSet.has(provider.key);
    // Prefer dashboard tab rename (base key) so menubar settings match tabs.
    const baseKey = String(provider.key || '').split(':')[0];
    const displayName = (tabLabels[baseKey] || tabLabels[provider.key] || provider.name || baseKey);
    return `
    <li class="menubar-order-item ${provider.dashboardVisible ? '' : 'is-disabled'} ${visible ? '' : 'is-hidden'}" draggable="true" tabindex="0" data-provider="${escapeHTML(provider.key)}">
      <div class="menubar-order-handle" aria-hidden="true"><span></span><span></span><span></span></div>
      <div class="menubar-order-copy">
        <span class="menubar-order-name">${escapeHTML(displayName)}</span>
        <span class="menubar-order-meta">${escapeHTML(provider.meta)}</span>
      </div>
      <div class="menubar-order-controls">
        <label class="menubar-order-toggle">
          <input type="checkbox" data-role="menubar-visible" data-provider="${escapeHTML(provider.key)}" ${visible ? 'checked' : ''}>
          <span>${visible ? 'Show' : 'Hide'}</span>
        </label>
      </div>
    </li>
  `;
  }).join(''));

  let dragged = null;
  list.querySelectorAll('.menubar-order-item').forEach(item => {
    item.addEventListener('dragstart', () => {
      dragged = item;
      item.classList.add('dragging');
    });
    item.addEventListener('dragend', () => {
      item.classList.remove('dragging');
      syncMenubarProviderOrder();
    });
  });

  list.querySelectorAll('input[data-role="menubar-visible"]').forEach((input) => {
    input.addEventListener('change', () => {
      const toggles = [...list.querySelectorAll('input[data-role="menubar-visible"]')]
        .filter((toggle) => toggle instanceof HTMLInputElement);

      let visibleProviders = toggles
        .filter((toggle) => toggle.checked)
        .map((toggle) => toggle.dataset.provider)
        .filter(Boolean);

      if (visibleProviders.length === 0 && input instanceof HTMLInputElement) {
        input.checked = true;
        visibleProviders = [input.dataset.provider].filter(Boolean);
      }

      const visibleSet = new Set(visibleProviders);
      list.querySelectorAll('.menubar-order-item[data-provider]').forEach((row) => {
        const rowProvider = row.dataset.provider;
        const rowToggle = row.querySelector('input[data-role="menubar-visible"]');
        if (!rowProvider || !(rowToggle instanceof HTMLInputElement)) return;
        const isVisible = visibleSet.has(rowProvider);
        row.classList.toggle('is-hidden', !isVisible);
        rowToggle.checked = isVisible;
        const label = rowToggle.nextElementSibling;
        if (label) {
          label.textContent = isVisible ? 'Show' : 'Hide';
        }
      });

      if (visibleSet.size === State.menubarProviderOrder.length) {
        State.menubarVisibleProviders = [];
      } else {
        State.menubarVisibleProviders = State.menubarProviderOrder.filter((provider) => visibleSet.has(provider));
      }
    });
  });

  list.addEventListener('dragover', (event) => {
    event.preventDefault();
    const dragging = list.querySelector('.menubar-order-item.dragging');
    if (!dragging) return;
    const afterElement = getMenubarDragAfterElement(list, event.clientY);
    if (!afterElement) {
      list.appendChild(dragging);
    } else if (afterElement !== dragging) {
      list.insertBefore(dragging, afterElement);
    }
  }, { passive: false });

  syncMenubarProviderOrder();
}

function getMenubarDragAfterElement(container, y) {
  const items = [...container.querySelectorAll('.menubar-order-item:not(.dragging)')];
  return items.reduce((closest, child) => {
    const box = child.getBoundingClientRect();
    const offset = y - box.top - box.height / 2;
    if (offset < 0 && offset > closest.offset) {
      return { offset, element: child };
    }
    return closest;
  }, { offset: Number.NEGATIVE_INFINITY, element: null }).element;
}

function syncMenubarProviderOrder() {
  const list = document.getElementById('menubar-provider-order');
  if (!list) return;
  State.menubarProviderOrder = [...list.querySelectorAll('.menubar-order-item[data-provider]')]
    .map(item => item.dataset.provider)
    .filter(Boolean);

  const visibleSet = new Set(
    [...list.querySelectorAll('input[data-role="menubar-visible"]')]
      .filter((input) => input instanceof HTMLInputElement && input.checked)
      .map((input) => input.dataset.provider)
      .filter(Boolean)
  );

  if (visibleSet.size === State.menubarProviderOrder.length) {
    State.menubarVisibleProviders = [];
  } else {
    State.menubarVisibleProviders = State.menubarProviderOrder.filter((provider) => visibleSet.has(provider));
  }
}
