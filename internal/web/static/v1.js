(function () {
  function text(id, value) {
    var el = document.getElementById(id);
    if (el) el.textContent = value;
  }
  function formatSeconds(seconds) {
    if (typeof seconds !== 'number' || seconds < 0) return 'unknown';
    var h = Math.floor(seconds / 3600);
    var m = Math.floor((seconds % 3600) / 60);
    if (h > 0) return h + 'h ' + m + 'm';
    return m + 'm';
  }
  function render(data) {
    if (!data) {
      text('v1-reset', 'Reset: unknown');
      text('v1-verdict', 'Will it last: unknown');
      text('v1-updated', 'Last updated: unknown');
      return;
    }
    if (data.reset === 'known' && typeof data.seconds_remaining === 'number') {
      text('v1-reset', 'Resets in ' + formatSeconds(data.seconds_remaining) + (data.resets_at ? ' (' + data.resets_at + ')' : ''));
    } else {
      text('v1-reset', 'Reset: unknown' + (data.reason ? ' — ' + data.reason : ''));
    }
    var verdict = data.verdict || 'unknown';
    var reason = data.reason ? ' — ' + data.reason : '';
    var conf = data.confidence ? '. Confidence: ' + data.confidence + '.' : '';
    text('v1-verdict', 'Will it last: ' + verdict + reason + conf);
    var note = document.getElementById('v1-refresh-note');
    if (data.last_updated) {
      var age = typeof data.age_seconds === 'number' ? ' (' + data.age_seconds + 's ago)' : '';
      text('v1-updated', 'Last updated: ' + data.last_updated + age);
      if (note && note.dataset.seen && note.dataset.seen !== data.last_updated) note.textContent = '';
      if (note) note.dataset.seen = data.last_updated;
    } else {
      text('v1-updated', 'Last updated: unknown');
    }
  }
  function load() {
    var provider = new URLSearchParams(window.location.search).get('provider') || 'codex';
    if (provider === 'both') provider = 'codex';
    var cost = document.getElementById('v1-task-cost');
    var q = 'api/v1/quota?provider=' + encodeURIComponent(provider);
    if (cost && cost.value !== '') q += '&task_cost=' + encodeURIComponent(cost.value);
    fetch(q, { headers: { 'X-Requested-With': 'soundingline' } })
      .then(function (res) { return res.ok ? res.json() : null; })
      .then(render)
      .catch(function () { render(null); });
  }
  function hookRefresh() {
    var btn = document.getElementById('refresh-btn');
    if (!btn || btn.dataset.v1) return;
    btn.dataset.v1 = '1';
    btn.addEventListener('click', function () {
      fetch('api/v1/refresh', { method: 'POST', headers: { 'X-Requested-With': 'soundingline' } })
        .then(function (res) { return res.json().then(function (body) { return { ok: res.ok, body: body }; }); })
        .then(function (result) {
          var reason = result.body && result.body.reason ? result.body.reason : '';
          if (!result.ok) reason = reason || 'refresh was rejected';
          text('v1-refresh-note', reason);
        })
        .catch(function () { text('v1-refresh-note', 'refresh request failed'); })
        .finally(function () { setTimeout(load, 400); setTimeout(load, 2000); });
    });
  }
  function agentLoad() {
    var list = document.getElementById('agent-list');
    if (!list) return;
    var cost = document.getElementById('v1-task-cost');
    var q = 'api/v1/agents';
    if (cost && cost.value !== '') q += '?task_cost=' + encodeURIComponent(cost.value);
    fetch(q, { headers: { 'X-Requested-With': 'soundingline' } })
      .then(function (res) { return res.ok ? res.json() : null; })
      .then(function (data) {
        var rows = data && data.agents ? data.agents : [];
        if (!rows.length) { list.textContent = 'Agents: unknown'; return; }
        var html = '';
        rows.forEach(function (row) {
          var pct = row.remaining_percent == null ? 'unknown' : Math.round(row.remaining_percent) + '%';
          var reset = row.seconds_remaining == null ? 'unknown' : formatSeconds(row.seconds_remaining);
          var updated = row.last_updated || 'unknown';
          html += '<p>' + escapeHTML(row.name) + ' — ' + escapeHTML(row.status) +
            ' — ' + pct + ' — ' + reset + ' — ' + escapeHTML(updated) +
            ' — ' + escapeHTML(row.verdict || 'unknown') + '</p>';
        });
        list.innerHTML = html;
      })
      .catch(function () { list.textContent = 'Agents: unknown'; });
  }
  if (document.getElementById('v1-strip')) {
    load();
    hookRefresh();
    var cost = document.getElementById('v1-task-cost');
    if (cost) cost.addEventListener('change', function () { load(); agentLoad(); });
    setInterval(function () { load(); agentLoad(); }, 30000);
  }
  if (document.getElementById('agent-list')) agentLoad();

  function queueLoad() {
    var list = document.getElementById('queue-list');
    if (!list) return;
    fetch('api/v1/queue', { headers: { 'X-Requested-With': 'soundingline' } })
      .then(function (res) { return res.ok ? res.json() : null; })
      .then(function (data) {
        if (!data) { list.textContent = 'Queue: unknown'; return; }
        var jobs = data.jobs || [];
        var budgets = data.budgets || [];
        if (!jobs.length && !budgets.length) {
          list.textContent = 'No project reservations yet.';
          return;
        }
        var html = '';
        budgets.forEach(function (b) {
          html += '<p>Project ' + escapeHTML(b.project) + ' budget ' + b.reserved + '</p>';
        });
        jobs.forEach(function (job) {
          html += '<p>' + escapeHTML(job.project) + ' priority ' + job.priority +
            ', reserved ' + job.reserved + ', start at ' + job.min_remaining +
            ' remaining: ' + escapeHTML(job.status || '') + ' — ' + escapeHTML(job.reason || '') + '</p>';
        });
        list.innerHTML = html;
      })
      .catch(function () { list.textContent = 'Queue: unknown'; });
  }
  function escapeHTML(value) {
    return String(value == null ? '' : value).replace(/[&<>"']/g, function (c) {
      return ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c];
    });
  }
  var queueForm = document.getElementById('queue-form');
  if (queueForm) {
    queueLoad();
    queueForm.addEventListener('submit', function (event) {
      event.preventDefault();
      var strip = document.getElementById('v1-strip');
      var reset = '';
      var updated = document.getElementById('v1-reset');
      if (updated && updated.textContent.indexOf('(') > 0) {
        var match = updated.textContent.match(/\(([^)]+)\)/);
        if (match) reset = match[1];
      }
      fetch('api/v1/queue', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'soundingline' },
        body: JSON.stringify({
          project: document.getElementById('queue-project').value,
          priority: Number(document.getElementById('queue-priority').value),
          reserved: Number(document.getElementById('queue-reserved').value),
          budget: Number(document.getElementById('queue-budget').value),
          min_remaining: Number(document.getElementById('queue-min').value),
          mode: 'manual',
          resets_at: reset
        })
      }).then(queueLoad);
      if (strip) strip.dataset.touched = '1';
    });
  }

  var setup = document.getElementById('setup-board');
  if (setup) {
    fetch('api/v1/setup', { headers: { 'X-Requested-With': 'soundingline' } })
      .then(function (res) { return res.ok ? res.json() : null; })
      .then(function (data) {
        if (!data || !data.needs_setup) return;
        setup.hidden = false;
        if (data.note) text('setup-note', data.note);
        if (data.host) document.getElementById('setup-host').value = data.host === '0.0.0.0' ? '127.0.0.1' : data.host;
        if (data.port) document.getElementById('setup-port').value = data.port;
        if (data.poll_interval) document.getElementById('setup-poll').value = data.poll_interval;
      });
    document.getElementById('setup-form').addEventListener('submit', function (event) {
      event.preventDefault();
      postSetup(false);
    });
    document.getElementById('setup-skip').addEventListener('click', function () { postSetup(true); });
  }
  function postSetup(skip) {
    var body = { skip: skip };
    if (!skip) {
      body.current_password = document.getElementById('setup-current').value;
      body.new_password = document.getElementById('setup-next').value;
      body.host = document.getElementById('setup-host').value;
      body.port = Number(document.getElementById('setup-port').value);
      body.poll_interval = Number(document.getElementById('setup-poll').value);
    }
    fetch('api/v1/setup', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'soundingline' },
      body: JSON.stringify(body)
    }).then(function (res) { return res.json().then(function (data) { return { ok: res.ok, data: data }; }); })
      .then(function (result) {
        text('setup-result', result.data.note || result.data.error || (result.ok ? 'Saved.' : 'Setup was not saved.'));
        if (result.ok) document.getElementById('setup-board').hidden = true;
      })
      .catch(function () { text('setup-result', 'Setup request failed.'); });
  }
})();
