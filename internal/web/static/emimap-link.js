// SPDX-License-Identifier: AGPL-3.0-only
(function () {
  'use strict';
  const el = id => document.getElementById('emimap-' + id);
  const panel = el('link');
  if (!panel) return;
  const labels = JSON.parse(el('labels').textContent);
  const toggle = el('toggle');
  const retry = el('retry');
  let state = {
    enabled: toggle.getAttribute('aria-checked') === 'true',
    available: panel.dataset.available === 'true',
    queue: panel.dataset.queue === 'true',
  };
  let busy = false, failed = false, saving = false;

  function render() {
    const text = labels[document.documentElement.lang] || labels.en;
    el('title').textContent = text.Title;
    el('scope').textContent = state.queue ? text.Summary : text.ReadOnly;
    el('feedback').textContent = failed ? text.Unsaved : state.available ? '' : text.Unavailable;
    retry.hidden = !failed;
    retry.disabled = busy;
    retry.textContent = text.Retry;
    toggle.disabled = busy || !state.available;
    toggle.setAttribute('aria-checked', String(state.enabled));
    toggle.querySelector('span').textContent = saving ? text.Pending : state.enabled ? text.On : text.Off;
  }

  async function permission(enabled) {
    const options = {
      method: 'GET', credentials: 'same-origin', mode: 'same-origin',
      cache: 'no-store', redirect: 'error',
      headers: { 'X-Requested-With': 'OrbitRun-EMIMAP' },
    };
    if (typeof enabled === 'boolean') {
      options.method = 'PUT';
      options.headers['Content-Type'] = 'application/json';
      options.body = JSON.stringify({ enabled });
    }
    const controller = new AbortController();
    options.signal = controller.signal;
    const timer = setTimeout(() => controller.abort(), 6000);
    try {
      const result = await fetch(panel.dataset.url, options);
      if (!result.ok) throw new Error();
      const data = await result.json();
      if (!['enabled', 'available', 'queue'].every(k => typeof data[k] === 'boolean')) throw new Error();
      return data;
    } finally {
      clearTimeout(timer);
    }
  }

  async function sync(enabled) {
    if (busy) return;
    const focus = document.activeElement === toggle || document.activeElement === retry;
    busy = true;
    saving = typeof enabled === 'boolean';
    render();
    try {
      state = await permission(enabled);
      failed = false;
    } catch {
      failed = true;
      // The write may have succeeded even though the response was lost.
      // Resolve the current state by reading it. Never resend a mutation.
      if (saving) {
        try { state = await permission(); } catch { /* User can retry the read. */ }
      }
    } finally {
      busy = saving = false;
      render();
      if (focus && document.activeElement === document.body) {
        (failed ? retry : toggle).focus({ preventScroll: true });
      }
    }
  }

  toggle.addEventListener('click', () => sync(!state.enabled));
  retry.addEventListener('click', () => sync());
  window.addEventListener('focus', () => sync());
  window.addEventListener('pageshow', event => { if (event.persisted) sync(); });
  window.addEventListener('orbitrun:language', render);
  render();
})();
