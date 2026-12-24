import { reportDashboardError } from './errors.js';
import { API_BASE, authFetch } from './api/http.js';
import { renderMarkup } from './dom.js';
import { uiString } from './i18n.js';

// ═══════════════════════════════════════════
// NOTIFICATION CENTER
// ═══════════════════════════════════════════

async function fetchSystemAlerts() {
  try {
    const res = await authFetch(API_BASE + '/api/alerts');
    if (!res.ok) return [];
    const data = await res.json();
    return data.alerts || [];
  } catch (err) {
    reportDashboardError('fetch system alerts', err);
    return [];
  }
}

function formatRelativeTime(dateStr) {
  const date = new Date(dateStr);
  const now = new Date();
  const diffMs = now - date;
  const diffMin = Math.floor(diffMs / 60000);
  const diffHr = Math.floor(diffMin / 60);
  const diffDay = Math.floor(diffHr / 24);

  if (diffMin < 1) return 'Just now';
  if (diffMin < 60) return `${diffMin}m ago`;
  if (diffHr < 24) return `${diffHr}h ago`;
  if (diffDay < 7) return `${diffDay}d ago`;
  return date.toLocaleDateString();
}

export function renderNotificationItem(alert) {
  const iconSvg = alert.severity === 'error'
    ? '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><path d="M12 8v4M12 16h.01"/></svg>'
    : alert.severity === 'warning'
    ? '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><path d="M12 9v4M12 17h.01"/></svg>'
    : '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/></svg>';

  const item = document.createElement('div');
  item.className = 'notification-item';
  item.dataset.alertId = String(alert.id ?? '');

  const icon = document.createElement('div');
  icon.className = 'notification-icon ' + (alert.severity || 'info');
  renderMarkup(icon, iconSvg);

  const content = document.createElement('div');
  content.className = 'notification-content';
  const meta = document.createElement('div');
  meta.className = 'notification-meta';
  meta.append(
    notificationText('span', 'provider', alert.provider || 'system'),
    notificationText('span', 'time', formatRelativeTime(alert.createdAt)),
  );
  content.append(
    notificationText('div', 'item-title', alert.title),
    notificationText('div', 'item-message', alert.message),
    meta,
  );

  const dismiss = document.createElement('button');
  dismiss.className = 'notification-dismiss';
  dismiss.dataset.dismissId = item.dataset.alertId;
  dismiss.title = 'Dismiss';
  dismiss.setAttribute('aria-label', 'Dismiss notification');
  renderMarkup(dismiss, `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <path d="M18 6L6 18M6 6l12 12"/>
        </svg>`);
  dismiss.addEventListener('click', (event) => {
    event.stopPropagation();
    dismissAlert(parseInt(dismiss.dataset.dismissId, 10));
  });
  item.append(icon, content, dismiss);
  return item;
}

function notificationText(tag, role, text) {
  const element = document.createElement(tag);
  element.className = 'notification-' + role;
  element.textContent = text ?? '';
  return element;
}

async function updateNotificationCenter() {
  const alerts = await fetchSystemAlerts();

  const badge = document.getElementById("notification-badge");
  const list = document.getElementById("notification-list");
  if (!badge || !list) return;
  if (alerts.length > 0) {
    badge.textContent = alerts.length > 99 ? "99+" : alerts.length;
    badge.style.display = "flex";
  } else {
    badge.style.display = "none";
  }
  if (alerts.length === 0) {
    const empty = notificationText('div', 'empty', uiString('workspace.noNotifications', 'No notifications'));
    empty.dataset.i18n = 'workspace.noNotifications';
    list.replaceChildren(empty);
  } else {
    list.replaceChildren(...alerts.map(renderNotificationItem));
  }
}

async function dismissAlert(id) {
  try {
    const res = await authFetch(API_BASE + '/api/alerts/dismiss', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id })
    });
    if (res.ok) {
      await updateNotificationCenter();
    }
  } catch (err) {
    reportDashboardError('dismiss alert', err);
  }
}

async function dismissAllAlerts() {
  try {
    const res = await authFetch(API_BASE + '/api/alerts/dismiss-all', {
      method: 'POST'
    });
    if (res.ok) {
      await updateNotificationCenter();
    }
  } catch (err) {
    reportDashboardError('dismiss all alerts', err);
  }
}

export function initNotificationCenter() {
  const bell = document.getElementById('notification-bell');
  const dropdown = document.getElementById('notification-dropdown');
  const dismissAllBtn = document.getElementById('dismiss-all-alerts');

  if (!bell || !dropdown) return;

  // Toggle dropdown on bell click
  bell.addEventListener('click', (e) => {
    e.stopPropagation();
    const isVisible = dropdown.classList.contains('visible');
    dropdown.classList.toggle('visible', !isVisible);
    bell.setAttribute('aria-expanded', !isVisible);
  });

  // Dismiss all button
  if (dismissAllBtn) {
    dismissAllBtn.addEventListener('click', async (e) => {
      e.stopPropagation();
      await dismissAllAlerts();
    });
  }

  // Close dropdown when clicking outside
  document.addEventListener('click', (e) => {
    if (!bell.contains(e.target) && !dropdown.contains(e.target)) {
      dropdown.classList.remove('visible');
      bell.setAttribute('aria-expanded', 'false');
    }
  });

  // Close dropdown on Escape
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && dropdown.classList.contains('visible')) {
      dropdown.classList.remove('visible');
      bell.setAttribute('aria-expanded', 'false');
      bell.focus(); // Return focus to bell for keyboard users
    }
  });

  // Initial fetch
  updateNotificationCenter();

  // Refresh notifications periodically (every 60 seconds)
  setInterval(updateNotificationCenter, 60000);
}
