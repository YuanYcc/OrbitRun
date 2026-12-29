// SPDX-License-Identifier: AGPL-3.0-only
// Work only with the visible quota comparison. Never infer a reset from a
// neighbouring window, a wallet balance, or an agent's installation state.
export function filterAgents(entries, bucket, query) {
  const needle = query.trim().toLowerCase();
  return entries.filter(row =>
    (bucket === 'all' || row.bucket === bucket) &&
    (!needle || [row.name, row.id, row.provider].some(
      field => String(field || '').toLowerCase().includes(needle),
    )),
  );
}

export function upcomingResets(entries, now, hours) {
  const events = [];
  for (const { id, name, windows } of entries) {
    for (const { key, pct, fresh, observedAt, resetsAt } of windows) {
      if (!fresh || !Number.isFinite(pct) || pct < 0 || pct > 100) continue;
      const observed = Date.parse(observedAt);
      const at = Date.parse(resetsAt);
      // The user may have suspended a tab since the last dashboard refresh.
      if (!(observed <= now && now - observed <= 900000)) continue;
      if (!(at > now && at <= now + hours * 3600000)) continue;
      events.push({ id, name, key, pct, at });
    }
  }
  return events.sort((a, b) => a.at - b.at);
}

function utc(ms) {
  return new Date(ms).toISOString().slice(0, 19).replaceAll(/[-:]/g, '') + 'Z';
}

function calendarText(value) {
  return String(value).replace(/[\\,;]/g, '\\$&').replace(/\r\n?|\n/g, '\\n');
}

// RFC 5545 folds by octets, including the continuation space.
function foldLine(line) {
  const encoder = new TextEncoder();
  let result = '';
  let bytes = 0;
  for (const ch of line) {
    const size = encoder.encode(ch).length;
    if (bytes + size > 75) {
      result += '\r\n ';
      bytes = 1;
    }
    result += ch;
    bytes += size;
  }
  return result;
}

export function resetCalendar(events, now, title) {
  const lines = ['BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//OrbitRun//Quota resets//EN'];
  for (const event of events) {
    const start = utc(event.at);
    const uid = [event.id, event.key, start].join('-').replace(/[^a-z0-9_-]/gi, '');
    lines.push(
      'BEGIN:VEVENT',
      'UID:' + uid + '@orbitrun.local',
      'DTSTAMP:' + utc(now),
      'DTSTART:' + start,
      'DURATION:PT1M',
      'TRANSP:TRANSPARENT',
      'SUMMARY:' + calendarText(title(event)),
      'END:VEVENT',
    );
  }
  return [...lines, 'END:VCALENDAR', ''].map(foldLine).join('\r\n');
}

const copy = (key, vars) => window.slT('planner.' + key, vars);
const windowName = event => window.slT('agents.window.' + event.key);

function downloadCalendar(events, now) {
  const calendar = resetCalendar(events, now, event => copy('event', {
    agent: event.name, window: windowName(event),
  }));
  const link = document.createElement('a');
  link.href = URL.createObjectURL(new Blob([calendar], { type: 'text/calendar;charset=utf-8' }));
  link.download = 'OrbitRun-resets.ics';
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(link.href), 30000);
}

export function initPlanner(iconFor) {
  const root = document.getElementById('reset-planner');
  if (!root) return;
  const monitor = document.getElementById('agent-monitor');
  const search = document.getElementById('agent-search');
  const results = document.getElementById('agent-results');
  const list = document.getElementById('agent-list');
  const summary = document.getElementById('agent-compare-summary');
  const horizon = document.getElementById('reset-horizon');
  const download = document.getElementById('reset-download');
  const scheduled = document.getElementById('reset-events');
  const expand = document.getElementById('reset-expand');
  const empty = document.getElementById('reset-empty');
  const count = document.getElementById('reset-count');
  const filters = root.querySelectorAll('[data-bucket]');
  const dial = root.querySelector('.planner-dial');
  let bucket = 'all';
  let entries = [];
  let cards = new Map();

  function selection() {
    return filterAgents(entries, bucket, search.value);
  }

  function setExpanded(open) {
    scheduled.classList.toggle('expanded', open);
    expand.setAttribute('aria-expanded', String(open));
    expand.textContent = copy(open ? 'collapse' : 'expand');
  }
  expand.addEventListener('click', () => {
    setExpanded(!scheduled.classList.contains('expanded'));
  });

  function drawSchedule(rows, now) {
    const events = upcomingResets(rows, now, Number(horizon.value));
    download.disabled = events.length === 0;
    const locale = window.slLang();
    const formatter = new Intl.DateTimeFormat(locale, {
      month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit',
    });
    const zone = formatter.resolvedOptions().timeZone || copy('local');
    count.textContent = copy('upcomingCount', { count: events.length, zone });
    const focused = scheduled.contains(document.activeElement) ? document.activeElement.dataset.event : null;
    const oldScroll = scheduled.scrollTop;
    expand.hidden = events.length <= 3;
    setExpanded(!expand.hidden && scheduled.classList.contains('expanded'));
    scheduled.hidden = !events.length;
    empty.hidden = !!events.length;
    scheduled.replaceChildren();
    for (const event of events) {
      const item = document.createElement('li');
      const button = document.createElement('button');
      button.type = 'button';
      button.title = copy('jump', { agent: event.name });
      button.dataset.event = event.id + '/' + event.key;
      const time = document.createElement('time');
      time.dateTime = new Date(event.at).toISOString();
      time.textContent = formatter.format(event.at);
      const label = document.createElement('strong');
      label.textContent = event.name;
      const mark = iconFor(event.id);
      if (mark) label.prepend(mark);
      const kind = document.createElement('span');
      kind.textContent = windowName(event);
      const remaining = document.createElement('span');
      remaining.textContent = copy('remaining', { pct: Number(event.pct.toFixed(2)) });
      button.append(time, label, kind, remaining);
      button.addEventListener('click', () => {
        const row = cards.get(event.id);
        if (!row) return;
        row.tabIndex = -1;
        row.focus({ preventScroll: true });
        row.scrollIntoView({ block: 'center' });
      });
      item.append(button);
      scheduled.append(item);
      if (button.dataset.event === focused && button.getClientRects().length) {
        button.focus({ preventScroll: true });
      }
    }
    scheduled.scrollTop = oldScroll;
    if (focused && !scheduled.contains(document.activeElement)) horizon.focus({ preventScroll: true });
  }

  function draw() {
    const selected = selection();
    const visible = new Set(selected.map(row => row.id));
    const filtered = bucket !== 'all' || search.value.trim() !== '';
    // Keep the underlying platform order intact. Never move a visible card
    // past a neighbour that the current filter has removed from view.
    monitor.classList.toggle('agents-filtered', filtered);
    for (const [id, card] of cards) card.hidden = !visible.has(id);
    for (const button of filters) {
      button.setAttribute('aria-pressed', String(button.dataset.bucket === bucket));
    }
    results.hidden = !filtered;
    results.querySelector('span').textContent = selected.length
      ? copy('results', { count: selected.length, total: entries.length })
      : copy('noResults');
    drawSchedule(selected, Date.now());
  }

  function clear() {
    bucket = 'all';
    search.value = '';
    draw();
  }

  for (const button of filters) {
    button.addEventListener('click', () => {
      const next = button.dataset.bucket;
      if (next === 'all') return clear();
      bucket = next === bucket ? 'all' : next;
      draw();
    });
  }
  results.querySelector('button').addEventListener('click', () => {
    clear();
    search.focus();
  });
  search.addEventListener('input', draw);
  horizon.addEventListener('change', draw);
  download.addEventListener('click', () => {
    const now = Date.now();
    const events = upcomingResets(selection(), now, Number(horizon.value));
    if (events.length) downloadCalendar(events, now);
    draw();
  });

  return (rows, validThreshold) => {
    entries = rows;
    root.hidden = !rows.length;
    search.closest('label').hidden = !rows.length;
    summary.classList.toggle('visually-hidden', !!rows.length && validThreshold);
    cards = new Map();
    for (const identity of list.querySelectorAll('[data-agent-id]')) {
      cards.set(identity.dataset.agentId, identity.closest('.agent-row'));
    }
    if (!rows.length) {
      scheduled.replaceChildren();
      results.hidden = true;
      download.disabled = true;
      monitor.classList.remove('agents-filtered');
      return;
    }
    const totals = { enough: 0, below: 0, unknown: 0, na: 0 };
    for (const row of rows) totals[row.bucket]++;
    dial.querySelector('strong').textContent = rows.length;
    let fraction = 0;
    for (const key of Object.keys(totals)) {
      root.querySelector('[data-bucket="' + key + '"] b').textContent = totals[key];
      fraction += totals[key] / rows.length;
      dial.style.setProperty('--end-' + key, (fraction * 100) + '%');
    }
    draw();
  };
}
