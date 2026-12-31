// SPDX-License-Identifier: AGPL-3.0-only
// Date.parse also accepts ambiguous dates and numbers such as "2030".
// The agent API uses RFC 3339 instants with an explicit offset.
function instant(value) {
  return typeof value === 'string' && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/.test(value)
    ? Date.parse(value) : NaN;
}

// A background tab can outlive both the server's 15-minute freshness check
// and the reset itself. Never promote an unconfirmed window to current.
export function readingIssue(r, now) {
  if (r.na) return 'na';
  if (r.unavailable) return 'unavailable';
  if (!Number.isFinite(r.pct) || r.pct < 0 || r.pct > 100) return 'missing';
  const observed = instant(r.observedAt);
  const reset = instant(r.resetsAt);
  if (!(observed <= now) || (r.resetsAt && !Number.isFinite(reset))) return 'invalidTime';
  if (reset <= now) return 'elapsed';
  if (!r.resetsAt) return 'noReset';
  if (r.fresh !== true || now - observed > 900000) return 'stale';
  return '';
}

export function windowStatus(reading, now, threshold) {
  const issue = readingIssue(reading, now);
  if (issue) return issue;
  if (!Number.isFinite(threshold) || threshold < 0 || threshold > 100) return 'unchecked';
  if (reading.pct === 0) return 'empty';
  return reading.pct <= 1 || reading.pct < threshold ? 'below' : 'enough';
}

export function upcomingResets(entries, now, hours = Infinity) {
  const events = [];
  for (const { id, name, windows } of entries) {
    for (const reading of windows) {
      if (readingIssue(reading, now)) continue;
      const at = Date.parse(reading.resetsAt);
      if (at <= now + hours * 3600000) {
        events.push({ id, name, key: reading.key, pct: reading.pct, at });
      }
    }
  }
  return events.sort((a, b) => a.at - b.at);
}

const copy = (key, vars) => window.slT('planner.' + key, vars);
const eventKey = event => [event.id, event.key, event.at].join('/');
const el = id => document.getElementById('quota-compare-' + id);
function node(tag, text, className) {
  const element = document.createElement(tag);
  if (text) element.textContent = text;
  if (className) element.className = className;
  return element;
}

function countdown(now, at) {
  const minutes = Math.ceil((at - now) / 60000);
  const hours = Math.floor(minutes / 60);
  const days = Math.floor(hours / 24);
  if (minutes % 60 === 0) {
    const relative = new Intl.RelativeTimeFormat(window.slLang(), {style: 'short'});
    return hours % 24 ? relative.format(hours, 'hour') : relative.format(days, 'day');
  }
  if (days) return copy('daysHours', { days, hours: hours % 24 });
  if (hours) return copy('hoursMinutes', { hours, minutes: minutes % 60 });
  return copy('minutes', { minutes });
}

function windowCell(reading, event, { now, threshold, time }) {
  const title = window.slT('agents.window.' + reading.key);
  const status = windowStatus(reading, now, threshold);
  const cell = node('div', '', 'comparison-window');
  cell.dataset.status = status;
  const heading = node('div', '', 'comparison-label');
  heading.append(node('strong', title), node('span', copy(status === 'below' ? 'low' : status)));
  cell.append(heading);
  if (event) {
    const amount = node('b', Number(event.pct.toFixed(2)) + '%');
    const track = node('div', '', 'comparison-track');
    const meter = node('progress', '', 'agent-meter');
    meter.setAttribute('aria-hidden', 'true');
    meter.max = 100;
    meter.value = event.pct;
    meter.dataset.level = status === 'empty' ? 'below' : status;
    track.append(meter);
    if (threshold >= 0 && threshold <= 100) {
      const marker = node('i');
      marker.style.left = Math.max(1, threshold) + '%';
      track.append(marker);
    }
    const reset = node('time', window.slT('platform.reset', { time: time.format(event.at) }));
    reset.dateTime = new Date(event.at).toISOString();
    const check = node('input');
    check.type = 'checkbox';
    check.value = eventKey(event);
    check.dataset.control = event.id + '/' + event.key;
    check.setAttribute('aria-label', copy('event', { agent: event.name, window: title }) + ' · ' + time.format(event.at));
    const label = node('label');
    label.append(check, reset);
    cell.append(amount, track, label, node('small', countdown(now, event.at)));
  } else if (!['na', 'missing', 'unavailable', 'invalidTime'].includes(status)) {
    cell.append(node('b', copy('historical', { pct: Number(reading.pct.toFixed(2)) })));
  }
  const observed = instant(reading.observedAt);
  if (Number.isFinite(observed) && observed <= now && !reading.na) {
    const sample = node('time', window.slT('agents.sampleTime', {time: time.format(observed)}));
    sample.dateTime = new Date(observed).toISOString();
    cell.append(sample);
  }
  return cell;
}

export function createComparison(iconFor, download) {
  const dialog = document.getElementById('quota-compare');
  const open = el('open');
  const count = el('count');
  const rows = el('rows');
  const all = el('all');
  const save = el('export');
  const notice = el('notice');
  let tools = [];
  let preferred = [];
  let ids = [];
  let selected = new Set();
  let events = [];
  let pickerState = '';
  let warn = false;

  function updateFooter(changed = false) {
    warn = changed;
    const message = copy(changed ? 'changed' : events.length ? 'choose' : 'noneAvailable');
    if (notice.textContent !== message) notice.textContent = message;
    all.disabled = !events.length;
    all.textContent = copy(events.length && selected.size === events.length ? 'unselect' : 'select');
    save.textContent = copy('export', { count: selected.size });
    save.disabled = !selected.size;
  }

  function renderPickers(entries) {
    rows.replaceChildren();
    for (const [index, row] of entries.entries()) {
      const group = node('div', '', 'comparison-row');
      group.setAttribute('role', 'group');
      group.setAttribute('aria-label', row.name);
      const picker = node('div', '', 'comparison-picker');
      const mark = iconFor(row.id);
      if (mark) picker.append(mark);
      const select = node('select');
      select.setAttribute('aria-label', copy('slot', { number: index + 1 }));
      select.dataset.control = String(index);
      for (const tool of tools) {
        const option = node('option', tool.name);
        option.value = tool.id;
        option.disabled = row.id !== tool.id && ids.includes(tool.id);
        select.append(option);
      }
      select.value = row.id;
      select.addEventListener('change', () => {
        ids[index] = select.value;
        draw();
      });
      picker.append(select);
      group.append(picker);
      rows.append(group);
    }
  }

  function draw(now = Date.now(), refreshing = false) {
    const active = document.activeElement?.dataset.control;
    const scroll = rows.parentElement.scrollTop;
    const entries = ids.map(id => tools.find(tool => tool.id === id));
    const threshold = document.getElementById('agent-min-remaining').valueAsNumber;
    const time = new Intl.DateTimeFormat(window.slLang(), {
      month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit',
    });
    el('zone').textContent = time.resolvedOptions().timeZone || copy('local');
    el('rule').textContent = threshold >= 0 && threshold <= 100
      ? copy(threshold > 1 ? 'rule' : 'floor', { threshold }) : window.slT('agents.thresholdError');
    count.hidden = tools.length < 3;
    count.textContent = copy(ids.length < 3 ? 'add' : 'remove');
    events = upcomingResets(entries, now);
    const before = selected.size;
    selected = new Set(events.map(eventKey).filter(key => selected.has(key)));
    // Keep the native dropdown open during polling if its options have not changed.
    const nextPickers = JSON.stringify([ids, window.slLang(), tools.map(t => [t.id, t.name])]);
    if (pickerState !== nextPickers) {
      renderPickers(entries);
      pickerState = nextPickers;
    }
    for (const [index, row] of entries.entries()) {
      const group = rows.children[index];
      for (const old of group.querySelectorAll('.comparison-window')) old.remove();
      for (const reading of row.windows) {
        const event = events.find(e => e.id === row.id && e.key === reading.key);
        group.append(windowCell(reading, event, { now, threshold, time }));
      }
    }
    for (const check of rows.querySelectorAll('input')) check.checked = selected.has(check.value);
    const changed = refreshing && selected.size !== before;
    updateFooter(changed || (refreshing && warn));
    if (active != null) {
      const controls = [...rows.querySelectorAll('[data-control]')];
      const next = controls.find(item => item.dataset.control === active) || controls[0];
      next?.focus({ preventScroll: true });
    }
    rows.parentElement.scrollTop = scroll;
    return changed;
  }

  function clear() {
    rows.replaceChildren();
    selected.clear();
    events = [];
    ids = [];
    pickerState = '';
  }

  open.addEventListener('click', () => {
    clear();
    ids = [...new Set([...preferred, ...tools].map(tool => tool.id))].slice(0, 2);
    draw();
    dialog.showModal();
    rows.parentElement.scrollTop = 0;
    rows.querySelector('select')?.focus({preventScroll: true});
  });
  el('close').addEventListener('click', () => dialog.close());
  dialog.addEventListener('close', () => {
    if (!dialog.open) clear();
  });
  count.addEventListener('click', () => {
    if (ids.length === 3) ids.pop();
    else ids.push(tools.find(tool => !ids.includes(tool.id)).id);
    draw();
    if (ids.length === 3) rows.lastElementChild.querySelector('select').focus();
  });
  rows.addEventListener('change', ({target}) => {
    if (target.type !== 'checkbox') return;
    if (target.checked) selected.add(target.value);
    else selected.delete(target.value);
    updateFooter();
  });
  all.addEventListener('click', () => {
    selected = selected.size === events.length ? new Set() : new Set(events.map(eventKey));
    draw(Date.now(), true);
  });
  save.addEventListener('click', () => {
    const now = Date.now();
    // Do not silently export a partial selection after a tab was suspended.
    if (draw(now, true) || !selected.size) return;
    download(events.filter(event => selected.has(eventKey(event))), now);
    updateFooter();
  });

  return (entries, filtered) => {
    tools = entries;
    preferred = filtered;
    open.hidden = !entries.length;
    if (!dialog.open) return;
    if (ids.some(id => !tools.some(tool => tool.id === id))) {
      dialog.close();
      clear();
      return;
    }
    draw(Date.now(), true);
  };
}
