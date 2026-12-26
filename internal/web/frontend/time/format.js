import { reportDashboardError } from '../errors.js';
import { uiString } from '../i18n.js';
import { getEffectiveTimezone, tzAbbr } from './timezone.js';

function parseDateValue(value) {
  const d = value instanceof Date ? value : new Date(value);
  return Number.isNaN(d.getTime()) ? null : d;
}

export function formatDateTime(isoString) {
  const d = parseDateValue(isoString);
  if (!d) return '--';
  const opts = { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' };
  if (typeof getEffectiveTimezone === 'function') {
    opts.timeZone = getEffectiveTimezone();
  }
  return d.toLocaleString(window.slLang?.() || 'en', opts);
}

// Compact UTC offset for header/clock labels, e.g. "UTC+8" / "UTC-05:00".
// Prefer shortOffset over IANA ids (Asia/Shanghai) which are too long for the header.
function formatTimezoneOffsetLabel(tz, date = new Date()) {
  if (!tz) return '';
  try {
    const parts = new Intl.DateTimeFormat('en-US', {
      timeZone: tz,
      timeZoneName: 'shortOffset',
    }).formatToParts(date);
    const name = parts.find((p) => p.type === 'timeZoneName')?.value || '';
    // GMT / GMT+8 / GMT-5 → UTC / UTC+8 / UTC-5
    if (name) return name.replace(/^GMT/i, 'UTC');
  } catch (e) { reportDashboardError('formatTimezoneOffsetLabel', e); }
  try {
    return tzAbbr(tz);
  } catch (e) {
    return tz.split('/').pop() || '';
  }
}

function formatClockTime(value) {
  const d = parseDateValue(value);
  if (!d) return '--';
  const tz = typeof getEffectiveTimezone === 'function' ? getEffectiveTimezone() : undefined;
  const opts = { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false };
  if (tz) opts.timeZone = tz;
  const time = d.toLocaleTimeString(window.slLang?.() || 'en', opts);
  const offset = tz ? formatTimezoneOffsetLabel(tz, d) : '';
  return offset ? `${time} ${offset}` : time;
}

function zonedDateKey(date, tz) {
  try {
    return new Intl.DateTimeFormat('en-CA', {
      timeZone: tz,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit'
    }).format(date);
  } catch (e) {
    return date.toISOString().slice(0, 10);
  }
}

export function formatResetTime(isoString) {
  const d = parseDateValue(isoString);
  if (!d) return "";
  const tz = typeof getEffectiveTimezone === "function" ? getEffectiveTimezone() : void 0;
  const timeOpts = { hour: "2-digit", minute: "2-digit", hour12: false };
  const dateOpts = { month: "short", day: "numeric" };
  if (tz) {
    timeOpts.timeZone = tz;
    dateOpts.timeZone = tz;
  }
  const resetDay = zonedDateKey(d, tz);
  const today = zonedDateKey(/* @__PURE__ */ new Date(), tz);
  const localTime = d.toLocaleTimeString(window.slLang?.() || 'en', timeOpts);
  const localDate = resetDay === today ? "" : `${d.toLocaleDateString(window.slLang?.() || 'en', dateOpts)}, `;
  const offset = tz ? formatTimezoneOffsetLabel(tz, d) : "";
  const time = localDate + localTime + (offset ? " " + offset : "");
  return uiString("workspace.resetAt","Resets at {time}").replace("{time}", time);
}

export function setResetTimeElement(el, isoString) {
  if (!el) return;
  if (isoString) {
    el.dataset.resetAt = isoString;
    el.textContent = formatResetTime(isoString);
    el.style.display = '';
  } else {
    delete el.dataset.resetAt;
    el.textContent = '';
  }
}

export function setLastUpdated(value = /* @__PURE__ */ new Date()) {
  const lastUpdated = document.getElementById("last-updated");
  if (!lastUpdated) return;
  const d = parseDateValue(value) || /* @__PURE__ */ new Date();
  lastUpdated.dataset.lastUpdatedAt = d.toISOString();
  const clock = formatClockTime(d);
  lastUpdated.textContent = uiString("workspace.updated","Updated {time}").replace("{time}", clock);
  const tz = typeof getEffectiveTimezone === "function" ? getEffectiveTimezone() : "";
  lastUpdated.title = lastUpdated.textContent + (tz ? " (" + tz + ")" : "");
}

export function formatChartXAxisLabel(isoOrLabel, range) {
  if (isoOrLabel == null || isoOrLabel === '') return '';

  const d = new Date(isoOrLabel);
  if (Number.isNaN(d.getTime())) {
    return isoOrLabel;
  }

  const tz = typeof getEffectiveTimezone === 'function' ? getEffectiveTimezone() : undefined;
  const rangeKey = (range || '').toLowerCase();
  const showDate = ['24h', '7d', '30d', '3d', '15d'].includes(rangeKey);

  const opts = showDate
    ? { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }
    : { hour: '2-digit', minute: '2-digit' };

  if (tz) opts.timeZone = tz;
  return d.toLocaleString(window.slLang?.() || 'en', opts);
}
