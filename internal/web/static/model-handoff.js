// SPDX-License-Identifier: AGPL-3.0-only
(function () {
  'use strict';
  var root = document.querySelector('.orbit-model-handoff');
  if (!root) return;
  var base = document.querySelector('meta[name=base-path]').content + '/api/v1/handoff/';
  var routes = [], conversation, result, sent, sequence = 0, busy = false, exporting = false, controller = null;
  var inputs = ['file','local','source','provider','model','instruction','send'].map(el);
  function el(key) { return document.getElementById('transfer-' + key); }
  function t(key, fallback) {
    var id = 'transfer.' + key, value = window.slT ? window.slT(id) : id;
    return value === id ? fallback : value;
  }
  function status(key, fallback) {
    el('status').dataset.i18n = 'transfer.' + key;
    el('status').textContent = t(key, fallback);
  }
  function fill(select, rows, placeholder) {
    select.replaceChildren(new Option(placeholder, ''));
    rows.forEach(function (x) { select.add(new Option(x[1], x[0])); });
    select.disabled = rows.length === 0;
  }
  function same(a,b) { return a && b && a.provider === b.provider && a.model === b.model; }
  function modelSource() { return conversation && conversation.sources[Number(el('source').value || -1)]; }
  function textSelection(source) {
    if (!source) return [];
    var pending = [], messages = [];
    conversation.messages.forEach(function (row) {
      if (row.role === 'user') { pending.push(row); return; }
      if (same(row.model,source) || (!row.model && conversation.sources.length === 1)) messages.push.apply(messages,pending.concat(row));
      pending=[];
    });
    return messages;
  }
  function render() {
    inputs.forEach(function (input) { if (busy) input.disabled=true; });
    if (!busy) {
      el('file').disabled=false;
      el('local').disabled=el('local').options.length<=1;
      el('source').disabled=el('source').options.length<=1;
      el('provider').disabled=el('provider').options.length<=1;
      el('model').disabled=el('model').options.length<=1;
      el('instruction').disabled=false;
    }
    var rows=textSelection(modelSource());
    el('review').hidden=rows.length===0;
    const facts=el('keyfacts');
    if(facts){const list=facts.querySelector('ul'),picked=[],seen=new Set();let omitted=false;
      const parts=rows.filter(r=>r.role==='assistant').slice(-4).flatMap(r=>r.text.split(/\n+|(?<=[。！？])\s*/u));
      for(const line of parts.slice(-80)){const val=line.trim();
        if(!val||val.length>300||val.startsWith('```')||seen.has(val))continue;
        if(/(?:api[_ -]?key|bearer|secret|password|token|sk[-_][a-z0-9]{8}|private key)/i.test(val)){omitted=true;continue;}
        const score=/passing|passed|complete|ready|test|contract|interface|next|todo|已完成|通过|接口|下一步|待办|完了|合格/i.test(val)?2:1;
        seen.add(val);picked.push({val,score});
      }
      list.replaceChildren(...picked.map((p,i)=>({...p,i})).sort((a,b)=>b.score-a.score||b.i-a.i).slice(0,5).reverse().map(p=>{const li=document.createElement('li');li.textContent=p.val;return li;}));
      facts.querySelector('small').hidden=!omitted;facts.hidden=!list.childElementCount&&!omitted;
    }
    el('preview').textContent=rows.map(function (row) {return '['+row.role+'] '+row.text;}).join('\n\n');
    el('cancel').hidden=!busy;
    el('save-source').disabled=busy || exporting || rows.length===0;
    if (el('prepare-manual')) el('prepare-manual').disabled=busy || !rows.length;
    el('send').disabled=busy || rows.length===0 || !el('model').value || !el('provider').value;
  }
  function get(endpoint, options) {
    options=options || {};
    options.headers=Object.assign({'X-Requested-With':'soundingline'}, options.headers || {});
    return fetch(base+endpoint,options).then(function(response) {
      if (!response.ok) throw new Error(String(response.status));
      return response.json();
    });
  }
  function post(endpoint, payload, signal) {
    return get(endpoint,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload),signal:signal});
  }
  function selectConversation(promise, isManualFile) {
    var stamp=++sequence;
    conversation=null;result=null;el('output').hidden=true;
    var imported=document.getElementById('handoff-import-result');
    if(imported){imported.hidden=true;['route','digest','text'].forEach(function(k){document.getElementById('handoff-import-'+k).textContent='';});}
    fill(el('source'),[],t('choose','Choose…'));
    render();
    status('reading','Opening conversation…');
    promise.then(function (data) {
      if (stamp!==sequence) return;
      if(imported && data.kind==='orbitrun.manual.v1'){
        document.getElementById('handoff-import-route').textContent=data.source.provider+' / '+data.source.model+' → '+data.destination.provider+' / '+data.destination.model;
        document.getElementById('handoff-import-digest').textContent='SHA-256: '+data.digest;
        document.getElementById('handoff-import-text').textContent=data.text;
        imported.hidden=false;
        status('manualChecked','Local file integrity checked. No model reply or delivery was verified.');
        return;
      }
      if(!Array.isArray(data.sources)||!Array.isArray(data.messages))throw new Error('not a supported source');
      conversation=data;
      fill(el('source'),data.sources.map(function (m,i) {return [String(i),m.provider+' / '+m.model];}),t('choose','Choose…'));
      if (data.sources.length===1) el('source').value='0';
      render();
      status('ready','Review the selected context before sending.');
    }).catch(function () { if (stamp!==sequence)return;
      if(isManualFile)status('manualUnreadable','Could not verify this Markdown copy. Select the original exported file.');
      else status('sourceError','This session could not be read. Export a DSH ZIP or import OrbitRun JSON.'); });
  }
  el('file').addEventListener('change',function () {
    if (!el('file').files[0]) return;
    var file=el('file').files[0];
    el('local').value='';
    el('file').value='';
    if (file.size>12*1024*1024){status('sourceError','This session could not be read.');return;}
    selectConversation(get('read',{method:'POST',body:file}),/\.md$/i.test(file.name));
  });
  el('local').addEventListener('change',function () {if (el('local').value) selectConversation(post('dsh-sessions',{id:el('local').value}));});
  el('source').addEventListener('change',render);
  if(el('prepare-manual'))el('prepare-manual').addEventListener('click',function(){
    var source=modelSource(),rows=textSelection(source);
    if(!rows.length)return;
    window.dispatchEvent(new CustomEvent('orbitrun:manual-handoff-source',{detail:{
      source:{provider:source.provider,model:source.model},
      text:rows.map(function(row){return '['+row.role+'] '+row.text;}).join('\n\n')
    }}));
  });
  el('provider').addEventListener('change',function () {
    var route=routes.find(function (r) {return r.id===el('provider').value;});
    fill(el('model'),(route ? route.models : []).map(function(x){return [x,x];}),t('choose','Choose…'));
    render();
  });
  el('model').addEventListener('change',render);
  el('send').addEventListener('click',function () {
    if (busy || el('send').disabled) return;
    var target=el('provider').value, model=el('model').value, source=modelSource();
    if (!window.confirm(t('confirm','Send the selected messages and any instruction to this exact API connection and model? This may use API quota or incur charges.')+'\n'+target+' / '+model)) return;
    busy=true;controller=new AbortController();result=null;el('output').hidden=true;
    var request={target:target,model:model,source:source,conversation:conversation,instruction:el('instruction').value.trim()};
    sent=textSelection(source);
    render();status('sending','Waiting for the selected model…');
    post('transfer',request,controller.signal).then(function (data) {
      result=data;el('receipt').textContent=data.target+' / '+data.model+(data.session ? ' · '+data.session : '');
      el('response').textContent=data.response;
      el('output').hidden=false;status('done','The destination model responded.');
    }).catch(function () {
      if (controller.signal.aborted) status('stopped','Stopped waiting. The selected provider may already have received this request.');
      else status('failed','Transfer did not complete. Nothing was sent to another destination. You can save the source offline or select another destination and confirm.');
    })
      .finally(function () {busy=false;controller=null;render();});
  });
  el('cancel').addEventListener('click',function(){if(controller) controller.abort();});
  function downloadContext(data) {
    var item=URL.createObjectURL(new Blob([JSON.stringify(data,null,2)],{type:'application/json'}));
    var link=document.createElement('a');link.href=item;link.download='OrbitRun-context.json';
    document.body.appendChild(link);link.click();link.remove();setTimeout(function(){URL.revokeObjectURL(item);},1500);
  }
  el('save-source').addEventListener('click',function(){
    if (el('save-source').disabled) return;
    var stamp=sequence;
    exporting=true;render();
    post('export-source',{source:modelSource(),conversation:conversation}).then(function(data){
      if(stamp!==sequence) return;
      downloadContext(data);status('sourceSaved','Saved the selected source locally. No provider was contacted.');
    }).catch(function(){if(stamp===sequence)status('sourceBlocked','Could not save. Check for credentials or an invalid source.');})
      .finally(function(){exporting=false;render();});
  });
  el('export').addEventListener('click',function () {
    if (!result) return;
    var model={provider:result.target,model:result.model};
    // Each export is attributed to its target reply; older model messages are not relabeled.
    var data={sources:[model],messages:[{role:'user',text:sent.map(function(x){return '['+x.role+'] '+x.text;}).join('\n\n')},{role:'assistant',text:result.response,model:model}]};
    if (result.session) data.session=result.session;
    downloadContext(data);
  });
  el('load-routes').addEventListener('click',function(){
    if(el('load-routes').disabled)return;
    el('load-routes').disabled=true;
    get('models').then(function(data) {
      routes=data.routes;
      fill(el('provider'),routes.map(function(x){return [x.id,x.id];}),t('choose','Choose…'));
      fill(el('model'),[],t('choose','Choose…'));
      if (!routes.length) status('noRoutes','No direct destinations have been configured on this OrbitRun instance.');
      render();
    }).catch(function(){status('noRoutes','No direct destinations configured.');})
      .finally(function(){el('load-routes').disabled=false;});
  });
  get('dsh-sessions').then(function(data) {
    if (!data.enabled) return;
    el('local-label').hidden=false;
    fill(el('local'),data.sessions.map(function(s){return [s.id,new Date(s.updated).toLocaleString()+' · '+s.id.slice(0,6)];}),t('choose','Choose…'));
  }).catch(function(){ /* Manual session import remains available. */ });
  window.addEventListener('orbitrun:language',function(){['provider','model','source','local'].forEach(function(key){if(el(key).options[0])el(key).options[0].textContent=t('choose','Choose…');});});
  render();
})();
