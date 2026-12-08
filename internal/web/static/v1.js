(function () {
  function text(id, value) {
    var el = document.getElementById(id);
    if (el) el.textContent = value;
  }
  function q(key, fallback, vars) {
    return agentTranslate('quotaUI.' + key, fallback, vars);
  }
  function formatSeconds(seconds) {
    if (!Number.isFinite(seconds) || seconds < 0) return agentTranslate('agents.unknown','Unknown');
    var h = Math.floor(seconds / 3600), m = Math.floor((seconds % 3600) / 60);
    return h > 0 ? q('hm','{h}h {m}m',{h:h,m:m}) : q('minutes','{m}m',{m:m});
  }
  var reasons = {"no local database": "db", "no local samples": "samples", "no stored quota names for this provider": "provider", "quota history is not available for this provider": "history", "the provider sample has no reset time": "noReset", "the stored reset time is already past": "past", "no task cost was given, so remaining quota cannot be compared with a task": "cost", "fewer than 4 usable local samples": "few", "samples do not share one positive limit": "noLimit", "a usage drop split the series and fewer than 4 samples remain in the current window": "drop", "samples in the current window share one timestamp": "sameTime", "usage fell across the current window, so a linear burn model does not apply": "fell", "no reset time was supplied, so the task cannot be judged against the window": "supplyReset", "the reset time is not in the future, so this series does not prove the next window": "oldWindow", "the projected usage at reset plus this task exceeds the limit": "exceeds", "the task fits only inside the residual band, or with little headroom": "tight", "projected usage at reset plus this task stays under the limit": "fits"};
  var quotaData = null;
  function render(data) {
    quotaData = data;
    var unknown = agentTranslate('agents.unknown','Unknown');
    var resetEl = document.getElementById('v1-reset');
    if (!data) {
      if (resetEl) delete resetEl.dataset.resetsAt;
      text('v1-reset', q('resetUnknown','Reset: unknown'));
      text('v1-verdict', q('verdict','Will it last: {value}',{value:unknown}));
      text('v1-updated', agentTranslate('quota.lastUnknown','Last updated: unknown'));
      return;
    }
    if (resetEl) resetEl.dataset.resetsAt = data.resets_at || '';
    var lang = window.slLang ? window.slLang() : undefined;
    var reset = data.reset === 'known' && Number.isFinite(data.seconds_remaining);
    text('v1-reset', reset ? q('resetIn','Resets in {time}',{time:formatSeconds(data.seconds_remaining)}) +
      (data.resets_at ? ' (' + new Date(data.resets_at).toLocaleString(lang) + ')' : '') : q('resetUnknown','Reset: unknown'));
    var verdict = q('verdict.' + data.verdict,unknown);
    var reason = reasons[data.reason] ? ' · ' + q('why.' + reasons[data.reason],data.reason) :
      (data.reason && (!lang || lang === 'en') ? ' · ' + data.reason : '');
    var conf = ['high','medium','low'].indexOf(data.confidence) >= 0
      ? ' · ' + q('confidence','Confidence: {value}',{value:q('confidence.'+data.confidence,data.confidence)}) : '';
    text('v1-verdict', q('verdict','Will it last: {value}',{value:verdict}) + reason + conf);
    var note = document.getElementById('v1-refresh-note');
    if(data.last_updated){
      var age = Number.isFinite(data.age_seconds) ? ' (' + q('age','{n}s ago',{n:data.age_seconds}) + ')' : '';
      text('v1-updated',q('updated','Last updated: {time}',{time:new Date(data.last_updated).toLocaleString(lang)}) + age);
      if (note && note.dataset.seen && note.dataset.seen !== data.last_updated) note.textContent = '';
      if (note) note.dataset.seen = data.last_updated;
    } else text('v1-updated',agentTranslate('quota.lastUnknown','Last updated: unknown'));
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
          var reason = result.body && result.body.reason || '';
          if (result.ok) text('v1-refresh-note',q('refreshRequested','Codex refresh requested; wait for a new sample'));
          else if (reason.indexOf('poller is not running') >= 0) text('v1-refresh-note',q('noPoller','The Codex poller is not running'));
          else text('v1-refresh-note',q('refreshRejected','Refresh was rejected'));
        })
        .catch(function () { text('v1-refresh-note',q('refreshFailed','Refresh request failed')); })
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
    function walletDetails(row) {
      if (['deepseek-harness','kimi','minimax'].indexOf(row.id)<0) return '';
      var w=row.api_wallet, t=function(k,f){return agentTranslate('wallet.'+k,f);};
      var info='<div class="dsh-agent-details"><div><strong>'+escapeHTML(t('apiWallet','API wallet'))+'</strong>';
      if(!w || !Array.isArray(w.amounts) || !w.amounts.length) return info+'<small>'+escapeHTML(t(row.id==='minimax'?'unverified':'unknown',row.id==='minimax'?'No verified public cash balance feed; record it in Settings':'No verified API balance yet'))+'</small></div></div>';
      var meta=t(w.source==='manual'?'manual':'official',w.source==='manual'?'Manually recorded':'Configured API account');
      if(w.stale)meta+=' · '+t('stale','Stale');
      info+='<small>'+escapeHTML(meta+' · '+ new Date(w.observed_at).toLocaleString(window.slLang?.()))+'</small>';
      w.amounts.forEach(function(a){
        if(a.currency!=='CNY'&&a.currency!=='USD')return;
        var parts=[];
        [['available','available','Available'],['cash','cash','Cash'],['bonus','bonus','Vouchers / grants']].forEach(function(entry){
          if(Number.isFinite(a[entry[0]])) parts.push(t(entry[1],entry[2])+': '+a.currency+' '+a[entry[0]]);
        });
        if(parts.length)info+='<small>'+escapeHTML(parts.join(' · '))+'</small>';
      });
      return info+'</div></div>';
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
        '</small></div>' + dshDetails(row) + walletDetails(row) + '</div>';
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
    window.addEventListener('orbitrun:language',function(){ render(quotaData); });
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
      reset = updated ? (updated.dataset.resetsAt || '') : '';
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
