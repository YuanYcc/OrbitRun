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
  var quotaData = null, quotaState = 'loading', quotaLoadID = 0;
  const boardStates={
    loading:'Reading local quota data…',
    auth:'Dashboard session expired or access denied. Sign in again.',
    server:'Local quota service failed. Check the service and refresh.',
    network:'Could not reach the local quota service. Check the connection and refresh.',
    invalid:'Invalid quota response. Refresh or check the local service.',
    rejected:'The quota request was rejected. Check the inputs and refresh.',
    empty:'No recorded quota rows yet.'
  };
  function boardNote(state){return agentTranslate('agents.load.'+state,boardStates[state]||boardStates.invalid);}
  async function readBoard(url){
    const abort=typeof AbortController==='function'?new AbortController():null;
    const timer=abort?setTimeout(()=>abort.abort(),10000):null;
    try{
      let res;
      try {res=await fetch(url,{headers:{'X-Requested-With':'soundingline'},redirect:'manual',...(abort?{signal:abort.signal}:{})});}
      catch(_){throw {state:'network'};}
      if(!res.ok)throw {state:res.type==='opaqueredirect'||[401,403].includes(res.status)?'auth':res.status>=500?'server':'rejected'};
      try{
        const data=await res.json();
        if(!data||typeof data!=='object'||Array.isArray(data))throw Error('invalid quota data');
        return data;
      }catch(_){throw {state:abort?.signal.aborted?'network':'invalid'};}
    }finally{if(timer!==null)clearTimeout(timer);}
  }
  function render(data, state) {
    quotaData = data;quotaState=state||'ready';
    var unknown = agentTranslate('agents.unknown','Unknown');
    var resetEl = document.getElementById('v1-reset');
    if (!data) {
      if (resetEl) delete resetEl.dataset.resetsAt;
      text('v1-reset', q('resetUnknown','Reset: unknown'));
      text('v1-verdict', q('verdict','Will it last: {value}',{value:unknown}));
      text('v1-updated', boardNote(quotaState));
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
    text('v1-verdict',q('verdict','Will it last: {value}',{value:q('fit.'+(data.fresh===false?'unknown':data.task_estimate||'unknown'),unknown)}));
    var note = document.getElementById('v1-refresh-note');
    if(data.last_updated){
      var age = Number.isFinite(data.age_seconds) ? ' (' + q('age','{n}s ago',{n:data.age_seconds}) + ')' : '';
      text('v1-updated',q('updated','Last updated: {time}',{time:new Date(data.last_updated).toLocaleString(lang)}) + age+(data.fresh===false?' · '+agentTranslate('wallet.stale','Stale'):''));
      if (note && note.dataset.seen && note.dataset.seen !== data.last_updated) note.textContent = '';
      if (note) note.dataset.seen = data.last_updated;
    } else text('v1-updated',agentTranslate('quota.lastUnknown','Last updated: unknown'));
  }
  function load() {
    var provider = new URLSearchParams(window.location.search).get('provider') || 'codex';
    if (provider === 'both') provider = 'codex';
    var cost = document.getElementById('v1-task-cost');
    var q = 'api/v1/quota?provider=' + encodeURIComponent(provider);
    var wc=document.getElementById('v1-week-cost');if(wc&&wc.value!=='')q+='&weekly_cost='+encodeURIComponent(wc.value);
    if (cost && cost.value !== '') q += '&task_cost=' + encodeURIComponent(cost.value);
    var stamp=++quotaLoadID;
    render(null,'loading');
    readBoard(q).then(function(data){
      if(stamp!==quotaLoadID)return;
      if(typeof data.verdict!=='string')throw {state:'invalid'};
      render(data,'ready');
    }).catch(function(error){if(stamp===quotaLoadID)render(null,error.state||'invalid');});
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
          if (result.ok && result.body?.requested===true) text('v1-refresh-note',q('refreshRequested','Codex refresh requested; wait for a new sample'));
          else if (reason.indexOf('poller is not running') >= 0) text('v1-refresh-note',q('noPoller','The Codex poller is not running'));
          else text('v1-refresh-note',q('refreshRejected','Refresh was rejected'));
        })
        .catch(function () { text('v1-refresh-note',q('refreshFailed','Refresh request failed')); })
        .finally(function () { setTimeout(load, 400); setTimeout(function () { load(); agentLoad(); }, 2000); });
    });
  }
  var agentRows = null, agentState='loading', openedDetails=new Set(), primary=document.getElementById('agent-primary');
  if(primary){
    var profile=document.querySelector('meta[name=orbitrun-agent-primary]');
    try{primary.value=profile?.content==='wallet'||(!profile?.content&&localStorage.getItem('orbitrun.agent-primary')==='wallet')?'wallet':'quota';}catch(_){}
    primary.addEventListener('change',function(){
      var value=primary.value==='wallet'?'wallet':'quota';
      try{localStorage.setItem('orbitrun.agent-primary',value);}catch(_){}
      if(profile)fetch((document.querySelector('meta[name=base-path]')?.content||'')+'/api/v1/ui-agent-primary',{method:'PUT',headers:{'Content-Type':'application/json','X-Requested-With':'soundingline'},body:JSON.stringify({primary:value})}).catch(function(){});
      renderAgents();
    });
  }
  const ledger=window.OrbitAgentReadings;
  const currencyEl=document.getElementById('agent-currency'),rateEl=document.getElementById('agent-fx-rate'),dayEl=document.getElementById('agent-fx-date');
  const layoutMeta=document.querySelector?.('meta[name=orbitrun-agent-layout]');
  let layoutSaved={};try{layoutSaved=JSON.parse(layoutMeta?.content||localStorage.getItem('orbitrun.agent-layout')||'{}');}catch(_){}
  let order=Array.isArray(layoutSaved?.order)?layoutSaved.order:[],layoutWrites=Promise.resolve();
  function storeLayout(){
    const v={order,...fx};
    try{localStorage.setItem('orbitrun.agent-layout',JSON.stringify(v));}catch(_){}
    if(layoutMeta)layoutWrites=layoutWrites.catch(()=>{}).then(async()=>{
      const r=await fetch((document.querySelector('meta[name=base-path]')?.content||'')+'/api/v1/ui-agent-layout',{method:'PUT',headers:{'Content-Type':'application/json','X-Requested-With':'soundingline'},body:JSON.stringify(v)});
      if(!r.ok)throw Error('save');text('agent-layout-error','');
    }).catch(()=>text('agent-layout-error',agentTranslate('agents.saveFail','Could not persist preferences.')));
  }
  let fx={currency:'original',rate:0,day:''};
  if(currencyEl&&rateEl&&dayEl){
    try {const stored=layoutSaved||{};
      if(['original','CNY','USD'].includes(stored.currency))currencyEl.value=stored.currency;
      if(Number.isFinite(stored.rate)&&stored.rate>0)rateEl.value=String(stored.rate);
      if(typeof stored.day==='string')dayEl.value=stored.day;
    }catch(_){}
    const capture=()=>({currency:currencyEl.value,rate:Number(rateEl.value),day:dayEl.value});
    fx=capture();
    for(const el of [currencyEl,rateEl,dayEl])el.addEventListener('change',()=>{
      fx=capture();storeLayout();renderAgents();
    });
  }
  const orderSelect=document.getElementById('agent-order-choice');
  const orderUp=document.getElementById('agent-order-up'),orderDown=document.getElementById('agent-order-down');
  const platforms = window.OrbitPlatforms;
  const ordered = () => ledger.orderRows(agentRows||[], order);
  const displayed = () => platforms ? platforms.project(ordered()) : ordered();
  function canMove(rows,i,j) {
    if(!rows[i]||!rows[j])return false;
    return !!platforms?.get(rows[i].provider)?.pinned===!!platforms?.get(rows[j].provider)?.pinned;
  }
  function orderOptions(rows){
    if(!orderSelect)return;
    const old=orderSelect.value;orderSelect.replaceChildren(...rows.map(r=>new Option(r.name,r.id)));if(rows.some(r=>r.id===old))orderSelect.value=old;
    const i=orderSelect.selectedIndex;
    orderUp.disabled=!canMove(rows,i,i-1);
    orderDown.disabled=!canMove(rows,i,i+1);
  }
  function moveRow(delta,id=orderSelect?.value){
    const rows=ordered(),i=rows.findIndex(r=>r.id===id),j=i+delta;
    if(i<0)return;
    let next;
    if(platforms)next=platforms.move(rows,id,delta);
    else if(canMove(rows,i,j)){[rows[i],rows[j]]=[rows[j],rows[i]];next=rows.map(r=>r.id);}
    if(!next)return;
    // Preserve the slots of archived rows, even after a restart.
    const ids=new Set(next);
    const rank=[...new Set([...order,...next])];
    let k=0;
    order=rank.map(id=>ids.has(id)?next[k++]:id);
    storeLayout();renderAgents();
  }
  if(orderSelect){
    orderSelect.addEventListener('change',()=>orderOptions(displayed()));
    orderUp.addEventListener('click',()=>moveRow(-1));orderDown.addEventListener('click',()=>moveRow(1));
    document.getElementById('agent-order-reset').addEventListener('click',()=>{order=[];storeLayout();renderAgents();});
  }
  var agentLoadID = 0, dshConnection = null, dshBusy = false, dshError = false, dshConfirm = false;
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
    platforms?.observe(agentRows);
    const sorted=displayed();
    orderOptions(sorted);
    if (!agentRows || !agentRows.length) {
      list.replaceChildren?.();
      list.textContent='';
      platforms?.updatePlanner?.([]);
      text('agent-compare-summary',boardNote(agentRows?'empty':agentState));
      return;
    }
    if(!sorted.length && platforms){
      list.textContent=agentTranslate('platform.empty','Add or restore tools in Platforms.');
      platforms.updatePlanner?.([]);
      text('agent-compare-summary','');
      return;
    }
    var matchCount = 0;
    var knownCount = 0, excludedCount = 0;
    var html = '';
    const dshT=(k,f)=>agentTranslate('dsh.'+k,f);
    function dshState(row){
      const state=row.account_wallet_state;
      const fallback={off:'Wallet not connected',missing:'Waiting for the wallet file',unreadable:'Cannot read the wallet file',invalid:'Invalid local wallet file',ready:'Wallet snapshot received',empty:'No amounts returned',stale:'Wallet snapshot expired'};
      return state && Object.prototype.hasOwnProperty.call(fallback,state) ? dshT(state,fallback[state]) : agentTranslate('agents.unknown','Unknown');
    }
    function dshMoney(items){return (items||[]).map(item=>item.currency+' '+item.balance).join(' · ');}
    function dshDetails(row) {
      if (row.id !== 'deepseek-harness') return '';
      var wallet=row.account_wallet, usage=row.local_usage;
      let output='<div class="dsh-agent-details"><div data-dsh-wallet><strong>'+escapeHTML(agentTranslate('agents.dshWallet','DSH account wallet'))+'</strong><small>'+escapeHTML(dshState(row))+'</small>';
      if(wallet){
        if(wallet.balances?.length) output+='<small>'+escapeHTML(dshT('regular','Regular balance')+': '+dshMoney(wallet.balances))+'</small>';
        if(wallet.bonus_balances?.length) output+='<small>'+escapeHTML(agentTranslate('agents.dshBonus','Bonus wallet')+': '+dshMoney(wallet.bonus_balances))+'</small>';
        const observed=new Date(wallet.observed_at);
        if(Number.isFinite(observed.getTime()))output+='<small>'+escapeHTML(agentTranslate('agents.sampleTime','Recorded: {time}',{time:observed.toLocaleString(window.slLang?.())}))+'</small>';
      }
      output+='<small>'+escapeHTML(dshT('explain','Installing DSH or opting in to session usage does not connect a wallet. The account wallet and the API wallet are separate.'))+'</small>';
      if(row.account_wallet_state==='missing'||row.account_wallet_state==='stale'||row.account_wallet_state==='empty') output+='<small>'+escapeHTML(dshT('check','Check that DSH Web is signed in and running with the overlay, and both processes use the same snapshot file.'))+'</small>';
      if(document.querySelector('meta[name=orbitrun-ui-language]')&&dshConnection){
        const v=dshConnection,action=v.active?'disconnect':dshConfirm?'approve':'connect';
        const label={disconnect:dshT('disconnect','Disconnect'),connect:dshT('connect','Connect account wallet'),approve:dshT('approve','Connect with this DSH account')}[action];
        output+='<small data-dsh-status role="status">'+escapeHTML(dshT('managed.'+v.state,'Wallet connection status unavailable'))+'</small>';
        if(!v.active&&dshConfirm)output+='<small>'+escapeHTML(dshT('consent','Connect the official DSH CLI account of this operating-system user. The built-in bridge will query that wallet every two minutes until disconnected or OrbitRun closes. OrbitRun does not open a model session or read credentials.'))+'</small>';
        if(v.active||!['absent','unverified'].includes(v.state))output+='<button type="button" data-dsh-action="'+action+'"'+(dshBusy?' disabled':'')+'>'+escapeHTML(label)+'</button>';
        if(!v.active&&dshConfirm)output+='<button type="button" data-dsh-action="cancel">'+escapeHTML(dshT('cancel','Cancel'))+'</button>';
        if(!v.active)output+='<button type="button" data-dsh-action="detect"'+(dshBusy?' disabled':'')+'>'+escapeHTML(dshT('detect','Check again'))+'</button>';
        if(dshError)output+='<small role="alert">'+escapeHTML(dshT('actionError','Could not change the connection. Check again.'))+'</small>';
      }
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
          if(Number.isFinite(a[entry[0]])) parts.push(t(entry[1],entry[2])+': '+ledger.money(a[entry[0]],a.currency,fx,window.slLang?.(),Date.now()));
        });
        if(parts.length)info+='<small>'+escapeHTML(parts.join(' · '))+'</small>';
      });
      return info+'</div></div>';
    }
    const plan = [], checkedAt = Date.now();
    sorted.forEach(function (row,index) {
      const unknown = agentTranslate('agents.unknown', 'Unknown');
      const id = String(row.id || '');
      const fiveReading=ledger.reading(row,'five_hour'),weekReading=ledger.reading(row,'seven_day');
      for (const reading of [fiveReading, weekReading]) {
        if (row.status === 'unavailable') reading.unavailable = true;
        // Timestamp-free legacy rows have only the server's freshness flag.
        if (reading.unavailable || (reading.observedAt || reading.resetsAt) &&
            platforms?.readingIssue?.(reading, checkedAt)) reading.fresh = false;
      }
      const windowLabel = r => {
        if (r.na) return {label:agentTranslate('agents.na','Not applicable'),na:true};
        if (!Number.isFinite(r.pct)) return {label:unknown};
        const seen = new Date(r.observedAt || '');
        const recorded = Number.isFinite(seen.getTime()) ? seen.toLocaleString(window.slLang?.()) : unknown;
        return {
          label:Number(r.pct.toFixed(2))+'%',
          stale:!r.fresh,
          pct:r.fresh ? r.pct : null,
          meta:agentTranslate('agents.quotaSource','Stored platform reading')+' · '+
            agentTranslate('agents.sampleTime','Recorded: {time}',{time:recorded})
        };
      };
      const win5=windowLabel(fiveReading),week=windowLabel(weekReading);
      const verdict=ledger.health(fiveReading,weekReading,cutoff),bucket=verdict==='windowsPass'?'enough':verdict==='unknown'?'unknown':'below';
      if(fiveReading.na&&weekReading.na)excludedCount++;else if(bucket!=='unknown')knownCount++;if(bucket==='enough')matchCount++;
      plan.push({
        id, name: row.name, provider: row.provider,
        bucket: fiveReading.na && weekReading.na ? 'na' : bucket,
        windows: [{key: 'five_hour', ...fiveReading}, {key: 'seven_day', ...weekReading}],
      });
      const label=agentTranslate('agents.verdict.'+verdict,unknown);
      const recent=row.status==='live'&&Number.isFinite(row.age_seconds)&&row.age_seconds>=0&&row.age_seconds<=900&&Number.isFinite(row.seconds_remaining)&&row.seconds_remaining>=0;
      const status=recent?agentTranslate('agents.codex.recent','Recent quota sample'):agentTranslate('agents.state.'+(row.status==='live'?'history':row.status),unknown);
      const isCodex=id==='codex' && row.installation && typeof row.installation.detected==='boolean';
      const observation=isCodex && row.status==='not_detected'?agentTranslate('agents.state.no_sample','No quota sample'):status;
      const codexInstall=isCodex?'<small data-codex-install>'+escapeHTML(row.installation.detected?agentTranslate('agents.codex.installed','CLI detected'):agentTranslate('agents.codex.notFound','CLI not found'))+'</small><small data-codex-account>'+escapeHTML(agentTranslate('agents.codex.unverified','Account not verified'))+'</small>':'';
      const continueAction=handoffTarget(row)?'<button class="agent-handoff-action" type="button" data-agent-continue="'+escapeHTML(id)+'" title="'+escapeHTML(agentTranslate('agents.continueNote','Prepare a local handoff; this does not check the account or contact a model.'))+'">'+escapeHTML(agentTranslate('agents.continue','Prepare handoff'))+' →</button>':'';
      const identity='<div class="agent-identity" data-agent-id="'+escapeHTML(id)+'"><div><strong>'+escapeHTML(row.name)+'</strong>'+codexInstall+'<small data-agent-observation>'+escapeHTML(id==='deepseek-harness'&&row.status==='no_sample'?(row.evidence==='configured DSH account snapshot'?agentTranslate('agents.dshWallet','DSH account wallet'):dshT('seen','DSH detected')):observation)+'</small>'+continueAction+'</div></div>';
      const pill = (name, val) => {
        const level = !validCutoff ? 'unknown' : ledger.below(val.pct, cutoff) ? 'below' : 'enough';
        const meter = Number.isFinite(val.pct)
          ? '<progress aria-hidden="true" class="agent-meter" data-level="' + level + '" max="100" value="' + val.pct + '"></progress>'
          : '';
        return '<div class="agent-reading"><small>' + escapeHTML(name) + '</small><b>' + escapeHTML(val.label) + '</b>' + meter +
          (val.stale ? '<small>' + escapeHTML(agentTranslate('wallet.stale','Stale')) + '</small>' : '') +
          (val.meta ? '<small class="agent-reading-source">' + escapeHTML(val.meta) + '</small>' : '') + '</div>';
      };
      const five=pill(agentTranslate('agents.window.five_hour','5-hour window'),win5), weekly=pill(agentTranslate('agents.window.seven_day','7-day window'),week);
      const api=row.api_wallet, amounts=(api?.amounts||[]).filter(x=>['CNY','USD'].includes(x.currency)&&Number.isFinite(x.available));
      const amount=amounts.map(x=>ledger.money(x.available,x.currency,fx,window.slLang?.(),Date.now())).join(' / ');
      const walletFirst=primary?.value==='wallet'||(win5.na&&Boolean(amount));
      const source=api?.source==='manual'?agentTranslate('wallet.manual','Manually recorded'):'';
      const wallet=pill(agentTranslate('wallet.apiWallet','API wallet')+(source?' · '+source:''),{label:amount||unknown,stale:!!api?.stale&&!!amount});
      const detail='<div><span class="agent-badge agent-badge-'+bucket+'">'+escapeHTML(label)+'</span></div>';
      const isDSH=id==='deepseek-harness';
      const sw=agentTranslate('agents.dshWallet','DSH account wallet');
      // A stale historical amount, empty list, or API wallet must never stand in for current DSH cash.
      const current=isDSH&&row.account_wallet_state==='ready'&&row.account_wallet;
      const nativeCash=current&&dshMoney(current.balances);
      const headline=isDSH?pill(sw,{label:nativeCash||dshState(row)})+pill(dshT('windows','5-hour / weekly windows'),{label:agentTranslate('agents.na','Not applicable')}):(walletFirst?wallet:five)+weekly;
      const second=isDSH?dshDetails(row)+walletDetails(row):(walletFirst?five:'')+detail+walletDetails(row);
      const moveButton=(delta,disabled)=>{
        const label=agentTranslate(delta<0?'agents.moveUp':'agents.moveDown',delta<0?'Move up':'Move down')+' · '+row.name;
        return '<button type="button" data-agent-move="'+delta+'" aria-label="'+escapeHTML(label)+'" title="'+escapeHTML(label)+'"'+(disabled?' disabled':'')+'><span aria-hidden="true">'+(delta<0?'↑':'↓')+'</span></button>';
      };
      const pref=platforms?.get(row.provider);
      const menu=pref?'<button type="button" data-platform-menu="'+escapeHTML(pref.key)+'" aria-haspopup="dialog" aria-label="'+escapeHTML(agentTranslate('platform.manage','Manage {name}',{name:row.name}))+'">•••</button>':'';
      const actions='<div class="agent-row-order" data-agent-order-id="'+escapeHTML(id)+'">'+moveButton(-1,!canMove(sorted,index,index-1))+moveButton(1,!canMove(sorted,index,index+1))+menu+'</div>';
      const tags=pref?[pref.pinned?'pinned':'',!pref.polling?'paused':''].filter(Boolean).map(k=>'<span class="platform-tag">'+escapeHTML(agentTranslate('platform.'+k,k))+'</span>').join(''):'';
      const name=tags?identity.replace('</strong>','</strong>'+tags):identity;
      if(pref?.compact){
        const resetAt=new Date(row.resets_at||'');
        const reset=recent&&Number.isFinite(resetAt.getTime())?agentTranslate('platform.reset','Resets {time}',{time:resetAt.toLocaleString(window.slLang?.(),{month:'short',day:'numeric',hour:'2-digit',minute:'2-digit'})}):'';
        const quota=isDSH?(nativeCash||dshState(row)):'5h '+platforms.compactValue(fiveReading)+' · 7d '+platforms.compactValue(weekReading);
        html+='<div class="agent-row platform-compact">'+name+'<div class="platform-values"><b>'+escapeHTML(quota)+'</b> <span>'+escapeHTML(reset)+'</span></div>'+actions+'</div>';
        return;
      }
      html+='<div class="agent-row">'+name+headline+actions+'<details class="agent-secondary" data-row="'+escapeHTML(id)+'"'+(openedDetails.has(id)?' open':'')+'><summary>'+escapeHTML(agentTranslate('agents.more','More details'))+'</summary>'+second+'</details></div>';
    });
    list.innerHTML = html;
    list.querySelectorAll('details.agent-secondary').forEach(function(d){d.addEventListener('toggle',function(){if(d.open)openedDetails.add(d.dataset.row);else openedDetails.delete(d.dataset.row);});});
    platforms?.updatePlanner?.(plan, validCutoff);
    window.dispatchEvent(new Event('orbitrun:agents-rendered'));
    text('agent-compare-summary', validCutoff ? agentTranslate('agents.summary',
      '{matches} meet the threshold · {known} comparable · {unknown} unknown',
      {matches: matchCount, known: knownCount, unknown: sorted.length - knownCount - excludedCount}) + (excludedCount ? ' · '+agentTranslate('dsh.excluded','{n} not applicable',{n:excludedCount}) : '') :
      agentTranslate('agents.thresholdError', 'Enter a percentage from 0 to 100.'));
  }
  function agentLoad() {
    if (!document.getElementById('agent-list')) return;
    var requestID = ++agentLoadID;
    if(!agentRows&&agentState==='loading')renderAgents();
    readBoard('api/v1/agents').then(function (data) {
      if (requestID !== agentLoadID) return;
      if (!Array.isArray(data.agents)||data.agents.some(r=>!r||typeof r!=='object'||Array.isArray(r)))throw {state:'invalid'};
      dshConnection=data.dsh_connection||null;
      agentRows=data.agents;agentState='ready';
      renderAgents();
    }).catch(function (error) {
      if (requestID !== agentLoadID) return;
      dshConnection=null;
      agentRows=null;agentState=error.state||'invalid';
      renderAgents();
    });
  }
  // This chooses a destination label for the manual editor only. A quota row
  // cannot supply an exact model ID or authorize a provider call.
  function handoffTarget(row){
    if(!document.getElementById('handoff-target'))return '';
    const names={'codex':'Codex','claude-code':'Claude Code','gemini':'Gemini'};
    if(Object.prototype.hasOwnProperty.call(names,row.id))return names[row.id];
    return document.getElementById('handoff-target-other')&&typeof row.name==='string'&&row.name.length<=64?row.name:'';
  }
  document.getElementById('agent-list')?.addEventListener('click',function(e){
    const btn=e.target.closest('button[data-agent-continue]');
    if(!btn||btn.disabled)return;
    const row=(agentRows||[]).find(r=>r.id===btn.dataset.agentContinue);
    const target=row&&handoffTarget(row);
    const nav=document.querySelector('[data-orbit-page="handoff"]');
    if(!target||!nav)return;
    nav.click();
    window.dispatchEvent(new CustomEvent('orbitrun:manual-handoff-target',{detail:{provider:target}}));
  });
  document.getElementById('agent-list')?.addEventListener('click',function(e){
    const btn=e.target.closest('button[data-agent-move]');
    if(!btn||btn.disabled)return;
    const id=btn.closest('[data-agent-order-id]').dataset.agentOrderId, delta=Number(btn.dataset.agentMove);
    const restoreFocus=document.activeElement===btn;
    moveRow(delta,id);
    if(restoreFocus){
      const controls=Array.from(this.querySelectorAll('[data-agent-order-id]')).find(el=>el.dataset.agentOrderId===id);
      (controls?.querySelector('button[data-agent-move="'+delta+'"]:enabled')||controls?.querySelector('button:enabled'))?.focus();
    }
  });
  document.getElementById('agent-list')?.addEventListener('click',async function(ev){
    const btn=ev.target.closest('button[data-dsh-action]');if(!btn||dshBusy)return;
    const a=btn.dataset.dshAction;dshError=false;
    if(a==='connect'||a==='cancel'){dshConfirm=a==='connect';renderAgents();return;}
    if(!['approve','disconnect','detect'].includes(a))return;
    dshBusy=true;dshConfirm=false;renderAgents();
    try{const res=await fetch((document.querySelector('meta[name=base-path]')?.content||'')+'/api/v1/dsh-wallet-connection',{method:'POST',headers:{'X-Requested-With':'soundingline','Content-Type':'application/json'},body:JSON.stringify({action:a==='approve'?'connect':a,use_current_dsh_account:a==='approve'})});if(!res.ok)throw Error();dshConnection=await res.json();}
    catch(_){dshError=true;}
    finally{dshBusy=false;renderAgents();agentLoad();if(a==='approve'){setTimeout(agentLoad,700);setTimeout(agentLoad,3200);}}
  });
  var agentMin = document.getElementById('agent-min-remaining');
  if (agentMin) {
    agentMin.addEventListener('input', renderAgents);
    window.addEventListener('orbitrun:language', renderAgents);
  }
  const weeklyCost=document.getElementById('v1-week-cost');if(weeklyCost)weeklyCost.addEventListener('change',load);
  if (document.getElementById('v1-strip')) {
    load();
    window.addEventListener('orbitrun:language',function(){ render(quotaData,quotaState); });
    hookRefresh();
    var cost = document.getElementById('v1-task-cost');
    if (cost) cost.addEventListener('change', load);
    setInterval(function () { load(); agentLoad(); }, 30000);
  }
  if (document.getElementById('agent-list')) {
    agentLoad();
    window.addEventListener('orbitrun:platforms',e=>{
      renderAgents();
      if(['restore','trash','sync','conflict'].includes(e.detail.action))agentLoad();
    });
  }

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
    list.querySelectorAll('details.agent-secondary').forEach(function(d){d.addEventListener('toggle',function(){if(d.open)openedDetails.add(d.dataset.row);else openedDetails.delete(d.dataset.row);});});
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
