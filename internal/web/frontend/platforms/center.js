// SPDX-License-Identifier: AGPL-3.0-only
import { readingIssue } from './quota-comparison.js';
import { initPlanner } from './reset-planner.js';

// One platform can own several account cards and one Agent row.
function lookup(catalog, row) {
  return catalog.find(
    (p) => p.key === row.provider || (p.agent && p.agent === row.id),
  );
}
export function project(rows, catalog) {
  const visible = rows.filter((r) => {
    const p = lookup(catalog, r);
    return !p?.hidden && !p?.trashed;
  });
  return visible.sort(
    (a, b) =>
      Number(!!lookup(catalog, b)?.pinned) -
      Number(!!lookup(catalog, a)?.pinned),
  );
}
export function moveVisible(rows, catalog, id, delta) {
  const visible = project(rows, catalog);
  const i = visible.findIndex((r) => r.id === id);
  const a = visible[i],
    b = visible[i + delta];
  if (!a || !b || !!lookup(catalog, a)?.pinned !== !!lookup(catalog, b)?.pinned)
    return null;
  return rows.map((r) => (r === a ? b.id : r === b ? a.id : r.id));
}
export function detected(p, row) {
  return !!(
    p.configured ||
    row?.installation?.detected ||
    row?.evidence ||
    ['live', 'history', 'no_sample'].includes(row?.status)
  );
}
export function compactValue(r) {
  return r.fresh && Number.isFinite(r.pct) && r.pct >= 0 && r.pct <= 100
    ? Number(r.pct.toFixed(2)) + '%'
    : '–';
}
export function filterCatalog(catalog, tab, query) {
  const q = query.trim().toLowerCase();
  return catalog.filter(
    (p) =>
      (p.trashed ? 'trash' : p.hidden ? 'hidden' : 'active') === tab &&
      [p.key, p.agent, p.name].some((s) => s?.toLowerCase().includes(q)),
  );
}

const t = (key, vars) => window.slT('platform.' + key, vars);
function node(tag, cls, text) {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (text != null) el.textContent = text;
  return el;
}
function button(label, click, cls = '') {
  const b = node('button', cls, label);
  b.type = 'button';
  b.addEventListener('click', click);
  return b;
}
function install(host, state) {
  const base = document.querySelector('meta[name="base-path"]')?.content || '';
  const endpoint = base + '/api/v1/platforms';
  const headers = {
    'X-Requested-With': 'soundingline',
    'Content-Type': 'application/json',
  };
  const dialog = node('dialog', 'platform-dialog');
  dialog.id = 'platform-dialog';
  dialog.setAttribute('aria-labelledby', 'platform-heading');
  const status = node('div', 'platform-status');
  status.setAttribute('role', 'status');
  const toolbar = node('div', 'platform-toolbar');
  host.append(toolbar, status);
  host.closest('.orbit-workspace').append(dialog);
  let rows = [],
    pending = false,
    tab = 'active',
    query = '',
    selected,
    view = 'list',
    previous = null;
  let opener,
    timer,
    editKey = '',
    refreshTabs = false;
  const byKey = (key) => state.platforms.find((p) => p.key === key);
  const seen = (p) =>
    detected(
      p,
      rows.find((r) => r.id === p.agent),
    );
  const icon = (p) => {
    const img = node('img', 'platform-icon');
    img.src =
      base +
      '/static/icons/' +
      ({ 'deepseek-harness': 'deepseek', codex: 'openai' }[p.key] || p.key) +
      '.svg';
    img.alt = '';
    return img;
  };
  function updateBar() {
    const agents = state.platforms.filter((p) => p.agent);
    const count = agents.filter((p) => !p.trashed && !p.hidden).length;
    const bin = state.platforms.filter((p) => p.trashed).length;
    toolbar.replaceChildren(
      node(
        'span',
        'platform-total',
        t('summary', { count, total: agents.length }),
      ),
      button(
        t('choose'),
        () => open('choose'),
        state.chosen ? '' : 'platform-primary',
      ),
      button(
        t('title'),
        () => open('list'),
        state.chosen ? 'platform-primary' : '',
      ),
    );
    if (bin)
      toolbar.append(
        button(t('trash') + ' · ' + bin, () => open('list', '', 'trash')),
      );
  }
  function notice(label, undo) {
    clearTimeout(timer);
    status.replaceChildren(node('span', '', label));
    if (undo) status.append(button(t('undo'), () => save('restore', undo)));
    timer = setTimeout(() => status.replaceChildren(), undo ? 10000 : 5000);
  }
  function message(label) {
    if (!dialog.open) return notice(label);
    dialog.querySelector('.platform-feedback').textContent = label;
  }
  function apply(next, action) {
    if (!Array.isArray(next?.platforms) || !next.revision)
      throw Error('bad response');
    if (next.revision === state.revision) return;
    if (next.platforms.some((p) => p.dashboard !== byKey(p.key)?.dashboard))
      refreshTabs = true;
    state = next;
    updateBar();
    window.dispatchEvent(
      new CustomEvent('orbitrun:platforms', { detail: { action } }),
    );
  }
  async function save(action, key, providers) {
    if (pending) return;
    pending = true;
    dialog.setAttribute('aria-busy', 'true');
    const revision = state.revision;
    const name = byKey(key)?.name;
    try {
      const res = await fetch(endpoint, {
        method: 'POST',
        headers,
        body: JSON.stringify({ revision, action, provider: key, providers }),
      });
      if (res.status === 409) {
        const latest = await fetch(endpoint, { headers, cache: 'no-store' });
        if (!latest.ok) throw Error();
        apply(await latest.json(), 'conflict');
        if (dialog.open) {
          view = 'list';
          draw();
        }
        message(t('conflict'));
        return;
      }
      if (!res.ok) throw Error();
      const next = await res.json();
      apply(next, action);
      const label = next.startFailed
        ? t('startFailed')
        : action === 'trash'
          ? t('moved', { name })
          : t('saved');
      if (previous === 'list' && dialog.open && action !== 'choose') {
        view = 'list';
        draw();
        message(label);
      } else {
        dialog.close();
        notice(label, action === 'trash' ? key : null);
      }
    } catch {
      message(t('failed'));
    } finally {
      pending = false;
      dialog.removeAttribute('aria-busy');
    }
  }
  function open(mode, key = '', category = 'active') {
    if (pending || dialog.open) return;
    opener = document.activeElement;
    tab = category;
    query = '';
    view = mode;
    previous = null;
    editKey = key;
    if (view === 'choose')
      selected = new Set(
        state.platforms
          .filter((p) => p.agent && !p.trashed && !p.hidden)
          .map((p) => p.key),
      );
    draw();
    dialog.showModal();
    dialog.querySelector('h2').focus();
  }
  function titleRow(p) {
    const label = node('div', 'platform-name');
    label.append(icon(p), node('strong', '', p.name));
    const tags = [
      p.key === 'deepseek-harness'
        ? 'local'
        : !p.polling && !p.trashed
          ? 'paused'
          : null,
      p.pinned ? 'pinned' : null,
      p.compact ? 'compact' : null,
      seen(p) ? 'detected' : null,
    ];
    const meta = node(
      'small',
      '',
      tags
        .filter(Boolean)
        .map((k) => t(k))
        .join(' · '),
    );
    if (meta.textContent) label.append(meta);
    return label;
  }
  function draw() {
    const p = byKey(editKey);
    const header = node('header');
    const title = node(
      'h2',
      '',
      view === 'confirm'
        ? t('confirm', { name: p.name })
        : view === 'actions'
          ? p.name
          : t(view === 'choose' ? 'choose' : 'title'),
    );
    title.id = 'platform-heading';
    title.tabIndex = -1;
    const close = button('×', () => dialog.close(), 'platform-close');
    close.setAttribute('aria-label', t('close'));
    header.append(title, close);
    const body = node('div', 'platform-body'),
      note = node('p', 'platform-feedback');
    note.setAttribute('role', 'status');
    dialog.replaceChildren(header, body, note);
    dialog.classList.toggle(
      'platform-small',
      view === 'actions' || view === 'confirm',
    );
    if (view === 'list') {
      const tabs = node('div', 'platform-tabs');
      const search = node('input');
      search.type = 'search';
      search.placeholder = t('search');
      search.setAttribute('aria-label', t('search'));
      search.value = query;
      const list = node('div', 'platform-items');
      function results() {
        list.replaceChildren();
        const matches = filterCatalog(state.platforms, tab, query);
        for (const group of ['agent', 'other']) {
          const items = matches.filter(
            (item) => !!item.agent === (group === 'agent'),
          );
          if (!items.length) continue;
          list.append(node('h3', '', t(group)));
          for (const item of items) {
            const line = node('div', 'platform-entry');
            const manage = button(item.trashed ? t('restore') : '•••', () => {
              previous = 'list';
              editKey = item.key;
              if (item.trashed) save('restore', item.key);
              else {
                view = 'actions';
                draw();
              }
            });
            manage.setAttribute(
              'aria-label',
              item.trashed
                ? t('restore') + ' ' + item.name
                : t('manage', { name: item.name }),
            );
            line.append(titleRow(item), manage);
            list.append(line);
          }
        }
        if (!matches.length) list.append(node('p', '', t('none')));
      }
      for (const k of ['active', 'hidden', 'trash']) {
        const b = button(
          t(k) + ' · ' + filterCatalog(state.platforms, k, '').length,
          () => {
            tab = k;
            query = '';
            draw();
            dialog.querySelector('[aria-pressed="true"]').focus();
          },
        );
        b.setAttribute('aria-pressed', String(k === tab));
        tabs.append(b);
      }
      search.addEventListener('input', () => {
        query = search.value;
        results();
      });
      body.append(tabs, search, list);
      results();
    } else if (view === 'choose') {
      const options = state.platforms.filter(
        (item) => item.agent && !item.trashed,
      );
      const list = node('div', 'platform-items platform-options');
      const actions = node('footer');
      const applyBtn = button(
        '',
        () => save('choose', undefined, [...selected]),
        'platform-primary',
      );
      const sync = () => {
        applyBtn.textContent = t('save') + ' · ' + selected.size;
        list.querySelectorAll('input').forEach((c) => {
          c.checked = selected.has(c.value);
        });
      };
      for (const item of options) {
        const label = node('label', 'platform-entry');
        const cb = node('input');
        cb.type = 'checkbox';
        cb.value = item.key;
        cb.addEventListener('change', () => {
          if (cb.checked) selected.add(cb.value);
          else selected.delete(cb.value);
          sync();
        });
        const name = titleRow(item);
        label.append(name, cb);
        list.append(label);
      }
      const pick = button(t('pick'), () => {
        selected = new Set(options.filter(seen).map((item) => item.key));
        sync();
      });
      pick.disabled = !options.some(seen);
      actions.append(
        pick,
        button(t('all'), () => {
          selected = new Set(options.map((item) => item.key));
          sync();
        }),
        applyBtn,
      );
      if (!options.length) {
        list.append(node('p', '', t('none')));
        actions.hidden = true;
      }
      body.append(node('p', '', t('selection')), list, actions);
      sync();
    } else if (view === 'confirm') {
      const actions = node('footer');
      actions.append(
        button(t('back'), () => {
          view = 'actions';
          draw();
        }),
        button(t('remove'), () => save('trash', p.key), 'platform-danger'),
      );
      body.append(node('p', '', t('effect')), actions);
    } else {
      const actions = node('div', 'platform-actions');
      const keys = [
        p.pinned ? 'unpin' : 'pin',
        p.compact ? 'expand' : 'compact',
        p.hidden ? 'show' : 'hide',
      ];
      if (p.key !== 'deepseek-harness')
        keys.push(p.polling ? 'pause' : 'resume');
      for (const k of keys) actions.append(button(t(k), () => save(k, p.key)));
      actions.append(
        button(
          t('remove'),
          () => {
            view = 'confirm';
            draw();
          },
          'platform-danger',
        ),
      );
      body.append(node('p', '', t('note')), actions);
      if (previous === 'list')
        body.append(
          button(t('back'), () => {
            view = 'list';
            draw();
          }),
        );
    }
    if (dialog.open) title.focus();
  }
  dialog.addEventListener('close', () => {
    if (opener?.isConnected) opener.focus();
    else toolbar.querySelector('button')?.focus({ preventScroll: true });
  });
  document.addEventListener('click', (ev) => {
    const btn = ev.target.closest('[data-platform-menu]');
    if (btn && byKey(btn.dataset.platformMenu))
      open('actions', btn.dataset.platformMenu);
  });
  window.addEventListener('orbitrun:language', () => {
    updateBar();
    if (dialog.open) draw();
  });
  // Only fetch on focus if a separate window may have updated this profile.
  window.addEventListener('focus', async () => {
    if (pending || dialog.open) return;
    const revision = state.revision;
    try {
      const res = await fetch(endpoint, { headers, cache: 'no-store' });
      if (!res.ok) return;
      const data = await res.json();
      if (!pending && !dialog.open && revision === state.revision)
        apply(data, 'sync');
    } catch {
      // Keep the current profile until the next successful focus refresh.
      console.debug('Platform sync unavailable, retaining the current profile');
    }
  });
  updateBar();
  return {
    get: byKey,
    updatePlanner: initPlanner(id => {
      const platform = state.platforms.find(p => p.agent === id);
      return platform && icon(platform);
    }),
    project: (list) => project(list, state.platforms),
    move: (list, id, delta) => moveVisible(list, state.platforms, id, delta),
    observe: (list) => {
      rows = list || [];
    },
    readingIssue,
    compactValue,
    needsTabs: () => refreshTabs,
  };
}
const host = document.querySelector('#platform-center');
if (host)
  window.OrbitPlatforms = install(
    host,
    JSON.parse(document.querySelector('#platform-state').textContent),
  );
