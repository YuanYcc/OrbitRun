import { getBrowserTimezone, normalizeTz } from '../time/timezone.js';

export function setVal(id, val) {
  const el = document.getElementById(id);
  if (el && val !== undefined && val !== null) el.value = val;
}

export function updateBrowserDefaultTimezoneText() {
  const browserTz = getBrowserTimezone();
  const select = document.getElementById('settings-timezone');
  const defaultOption = select?.querySelector('option[value=""]');
  if (defaultOption) defaultOption.textContent = `Browser Default (${browserTz})`;
  const hint = document.getElementById('settings-timezone-hint');
  if (hint) {
    hint.textContent = `Affects dashboard times. Browser Default currently resolves to ${browserTz}.`;
  }
}

export function ensureTimezoneOption(select, timezone) {
  if (!select || !timezone) return;
  if ([...select.options].some(opt => opt.value === timezone)) return;
  const opt = document.createElement('option');
  opt.value = timezone;
  opt.textContent = timezone.replace(/_/g, ' ');
  select.appendChild(opt);
}

export function populateTimezoneSelect() {
  const select = document.getElementById('settings-timezone');
  if (!select) return;
  updateBrowserDefaultTimezoneText();
  const zones = [
    'UTC', 'America/New_York', 'America/Chicago', 'America/Denver', 'America/Los_Angeles',
    'America/Sao_Paulo', 'Europe/London', 'Europe/Paris', 'Europe/Berlin', 'Europe/Moscow',
    'Asia/Dubai', 'Asia/Kolkata', 'Asia/Shanghai', 'Asia/Tokyo', 'Asia/Seoul',
    'Australia/Sydney', 'Pacific/Auckland'
  ];
  zones.map(normalizeTz).forEach(tz => {
    if ([...select.options].some(opt => opt.value === tz)) return;
    const opt = document.createElement('option');
    opt.value = tz;
    opt.textContent = tz.replace(/_/g, ' ');
    select.appendChild(opt);
  });
}
