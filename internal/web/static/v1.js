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
        .finally(function () { setTimeout(load, 400); setTimeout(function () { load(); agentLoad(); }, 2000); });
    });
  }
  var agentRows = null;
  var agentLoadID = 0;
  function agentTranslate(key, fallback, vars) {
    var translated = window.slT ? window.slT(key, vars) : key;
    if (translated !== key) return translated;
    return Object.keys(vars || {}).reduce(function (out, name) {
      return out.replace('{' + name + '}', vars[name]);
    }, fallback);
  }
  function renderAgents() {
    var list = document.getElementById('agent-list');
    var min = document.getElementById('agent-min-remaining');
    if (!list || !min) return;
    var cutoff = min.value === '' ? NaN : Number(min.value);
    var validCutoff = Number.isFinite(cutoff) && cutoff >= 0 && cutoff <= 100;
    if (!agentRows || !agentRows.length) {
      list.textContent = '';
      text('agent-compare-summary', agentTranslate('agents.noData', 'No quota data available.'));
      return;
    }
    var matchCount = 0;
    var knownCount = 0;
    var html = '';
    function dshDetails(row) {
      if (row.id !== 'deepseek-harness') return '';
      var wallet = row.account_wallet, usage = row.local_usage;
      function money(items) { return (items || []).map(function (item) { return item.currency + ' ' + item.balance; }).join(' · '); }
      var output = '<div class="dsh-agent-details"><div><strong>' + escapeHTML(agentTranslate('agents.dshWallet', 'DSH account wallet')) + '</strong><small>' +
        escapeHTML(wallet ? (money(wallet.balances) || agentTranslate('agents.unknown','Unknown')) : agentTranslate('agents.dshWalletUnknown','No native wallet sample')) + '</small>';
      if (wallet && wallet.bonus_balances && wallet.bonus_balances.length) output += '<small>' +
        escapeHTML(agentTranslate('agents.dshBonus','Bonus wallet') + ': ' + money(wallet.bonus_balances)) + '</small>';
      if (wallet && wallet.stale) output += '<small>' + escapeHTML(agentTranslate('agents.dshStale','Snapshot is stale')) + '</small>';
      output += '</div>';
      if (usage && usage.models && usage.models.length) {
        output += '<div><strong>' + escapeHTML(agentTranslate('agents.dshUsage','Local token usage')) + '</strong>' +
          (usage.partial ? '<small>' + escapeHTML(agentTranslate('agents.dshPartial','Partial sample')) + '</small>' : '');
        usage.models.forEach(function(m) {
          var total = m.uncached_input_tokens + m.cache_read_tokens + m.cache_write_tokens + m.output_tokens;
          output += '<small>' + escapeHTML(m.provider+' / '+m.model+' · '+String(total.toLocaleString())+' tokens · '+
            agentTranslate('agents.dshCalls','{count} requests',{count:m.attempts})) + '</small>';
        });
        output += '</div>';
      }
      return output + '</div>';
    }
    agentRows.forEach(function (row) {
      var measured = Number.isFinite(row.remaining_percent) && row.remaining_percent >= 0 && row.remaining_percent <= 100;
      var fresh = measured && Number.isFinite(row.age_seconds) && row.age_seconds >= 0 &&
        row.age_seconds <= 900 && row.status === 'live' && Number.isFinite(row.seconds_remaining) && row.seconds_remaining >= 0;
      var unknown = agentTranslate('agents.unknown', 'Unknown');
      var bucket = !fresh || !validCutoff ? 'unknown' : row.remaining_percent >= cutoff ? 'enough' : 'below';
      if (fresh && validCutoff) knownCount++;
      if (bucket === 'enough') matchCount++;
      var label = bucket === 'enough' ? agentTranslate('agents.enough', 'Meets threshold') :
        bucket === 'below' ? agentTranslate('agents.below', 'Below threshold') : unknown;
      var seen = row.last_updated ? new Date(row.last_updated) : null;
      var timestamp = seen && Number.isFinite(seen.getTime()) ? seen.toLocaleString() : unknown;
      var remaining = measured ? Number(row.remaining_percent.toFixed(2)) + '%' : unknown;
      var reset = row.seconds_remaining == null ? unknown : formatSeconds(row.seconds_remaining);
      html += '<div class="agent-row"><div class="agent-identity" data-agent-id="' + escapeHTML(row.id || '') + '"><div><strong>' + escapeHTML(row.name) + '</strong>' +
        '<small>' + escapeHTML(agentTranslate('agents.state.' + row.status, unknown)) + (row.quota_window ? ' · ' + escapeHTML(row.quota_window) : '') + '</small></div></div><div><b>' + escapeHTML(remaining) +
        '</b><small>' + escapeHTML(agentTranslate('agents.resetIn', 'Reset in {time}', {time: reset})) +
        '</small></div><div><span class="agent-badge agent-badge-' + bucket + '">' + escapeHTML(label) +
        '</span><small>' + escapeHTML(agentTranslate('agents.sampleTime', 'Recorded: {time}', {time: timestamp})) +
        '</small></div>' + dshDetails(row) + '</div>';
    });
    list.innerHTML = html;
    window.dispatchEvent(new Event('orbitrun:agents-rendered'));
    text('agent-compare-summary', validCutoff ? agentTranslate('agents.summary',
      '{matches} meet the threshold · {known} comparable · {unknown} unknown',
      {matches: matchCount, known: knownCount, unknown: agentRows.length - knownCount}) :
      agentTranslate('agents.thresholdError', 'Enter a percentage from 0 to 100.'));
  }
  function agentLoad() {
    if (!document.getElementById('agent-list')) return;
    var requestID = ++agentLoadID;
    fetch('api/v1/agents', { headers: { 'X-Requested-With': 'soundingline' } })
      .then(function (res) { return res.ok ? res.json() : null; })
      .then(function (data) {
        if (requestID !== agentLoadID) return;
        agentRows = data && Array.isArray(data.agents) ? data.agents : null;
        renderAgents();
      })
      .catch(function () {
        if (requestID !== agentLoadID) return;
        agentRows = null;
        renderAgents();
      });
  }
  var agentMin = document.getElementById('agent-min-remaining');
  if (agentMin) {
    agentMin.addEventListener('input', renderAgents);
    window.addEventListener('orbitrun:language', renderAgents);
  }
  if (document.getElementById('v1-strip')) {
    load();
    hookRefresh();
    var cost = document.getElementById('v1-task-cost');
    if (cost) cost.addEventListener('change', load);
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
