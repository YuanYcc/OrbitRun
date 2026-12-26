import { API_BASE, authFetch } from '../api/http.js';
import { getSettingsData, invalidateSettingsData } from '../api/settings.js';
import { escapeHTML, renderMarkup } from '../dom.js';
import { reportDashboardError } from '../errors.js';
import { State } from '../state.js';
import { setLastUpdated, setResetTimeElement } from './format.js';
import {
  TZ_LIST,
  findTzIndex,
  getBrowserTimezone,
  getEffectiveTimezone,
  normalizeTz,
  tzAbbr,
} from './timezone.js';

export function refreshTimezoneSensitiveText() {
  updateBadgeText();
  document.querySelectorAll(".reset-time[data-reset-at]").forEach((el) => {
    setResetTimeElement(el, el.dataset.resetAt);
  });
  const lastUpdated = document.getElementById("last-updated");
  if (lastUpdated?.dataset.lastUpdatedAt) {
    setLastUpdated(lastUpdated.dataset.lastUpdatedAt);
  }
}

export async function initTimezoneBadge() {
  const badge = document.getElementById('timezone-badge');
  await loadTimezoneFromAPI();
  if (!badge) return;

  updateBadgeText(badge);
  badge.style.cursor = 'pointer';
  badge.addEventListener('click', (e) => {
    e.stopPropagation();
    toggleTzPicker(badge);
  });
}

async function loadTimezoneFromAPI() {
  try {
    const data = await getSettingsData();
    if (!data) return;
    State.activeTimezone = normalizeTz(data.timezone || '');
  } catch (e) { reportDashboardError('loadTimezoneFromAPI', e); }
}

function updateBadgeText(badge) {
  if (!badge) badge = document.getElementById('timezone-badge');
  if (!badge) return;
  const tz = getEffectiveTimezone();
  const entry = TZ_LIST.find(e => e.tz === tz);
  const label = entry ? entry.label : tz.split('/').pop().replace(/_/g, ' ');
  if (State.activeTimezone) {
    badge.textContent = `${label} (${tzAbbr(tz)})`;
    badge.title = tz;
  } else {
    badge.textContent = `Browser Default (${label} ${tzAbbr(tz)})`;
    badge.title = `Browser default: ${tz}`;
  }
}

function timezonePickerEntries() {
  return [
    { tz: '', label: 'Browser Default', browserDefault: true },
    ...TZ_LIST
  ];
}

function toggleTzPicker(badge) {
  let existing = document.getElementById('tz-picker');
  if (existing) { existing.remove(); return; }

  const picker = document.createElement('div');
  picker.id = 'tz-picker';
  picker.className = 'tz-picker';

  const list = document.createElement('div');
  list.className = 'tz-picker-list';

  const ITEM_H = 36;
  const VISIBLE = 7;
  const COPIES = 3;
  const entries = timezonePickerEntries();
  const totalItems = entries.length;

  // Render 3 copies for infinite scroll illusion
  for (let copy = 0; copy < COPIES; copy++) {
    entries.forEach((entry, i) => {
      const item = document.createElement('div');
      item.className = 'tz-picker-item';
      if ((entry.browserDefault && !State.activeTimezone) || (State.activeTimezone && entry.tz === State.activeTimezone)) {
        item.classList.add('active');
      }
      item.dataset.tz = entry.tz;
      item.dataset.idx = i;
      const abbr = entry.browserDefault ? getBrowserTimezone() : tzAbbr(entry.tz);
      renderMarkup(item, `<span class="tz-picker-label">${escapeHTML(entry.label)}</span><span class="tz-picker-abbr">${escapeHTML(abbr)}</span>`);
      item.addEventListener('click', () => selectTz(entry.tz, picker, badge));
      list.appendChild(item);
    });
  }

  list.style.height = (VISIBLE * ITEM_H) + 'px';
  picker.appendChild(list);

  // Position below badge
  const rect = badge.getBoundingClientRect();
  picker.style.top = (rect.bottom + 4) + 'px';
  picker.style.right = (window.innerWidth - rect.right) + 'px';

  document.body.appendChild(picker);

  // Scroll to center current timezone in middle copy
  const activeIdx = State.activeTimezone ? findTzIndex(State.activeTimezone) + 1 : 0;
  const midStart = totalItems; // start of middle copy
  const targetScroll = (midStart + activeIdx) * ITEM_H - Math.floor(VISIBLE / 2) * ITEM_H;
  list.scrollTop = targetScroll;

  // Infinite scroll: snap to middle copy when reaching edges
  list.addEventListener('scroll', () => {
    const maxScroll = totalItems * COPIES * ITEM_H - list.clientHeight;
    if (list.scrollTop < totalItems * ITEM_H * 0.25) {
      list.scrollTop += totalItems * ITEM_H;
    } else if (list.scrollTop > totalItems * ITEM_H * 1.75) {
      list.scrollTop -= totalItems * ITEM_H;
    }
  });

  // Close on outside click
  function closeOutside(e) {
    if (!picker.contains(e.target) && e.target !== badge) {
      picker.remove();
      document.removeEventListener('click', closeOutside);
      document.removeEventListener('keydown', closeEsc);
    }
  }
  function closeEsc(e) {
    if (e.key === 'Escape') {
      picker.remove();
      document.removeEventListener('click', closeOutside);
      document.removeEventListener('keydown', closeEsc);
    }
  }
  setTimeout(() => {
    document.addEventListener('click', closeOutside);
    document.addEventListener('keydown', closeEsc);
  }, 0);
}

async function selectTz(tz, picker, badge) {
  State.activeTimezone = normalizeTz(tz);
  updateBadgeText(badge);
  if (picker) picker.remove();
  try {
    invalidateSettingsData();
    await authFetch(`${API_BASE}/api/settings`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ timezone: State.activeTimezone })
    });
    refreshTimezoneSensitiveText();
  } catch (e) {
    reportDashboardError('selectTz', e);
  }
}
