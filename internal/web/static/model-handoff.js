// SPDX-License-Identifier: AGPL-3.0-only
(function () {
  'use strict';
  var root = document.querySelector('.orbit-model-handoff');
  if (!root) return;
  var base = document.querySelector('meta[name=base-path]').content + '/api/v1/handoff/';
  var routes = [], conversation, result, sent, sequence = 0, busy = false;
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
    el('preview').textContent=rows.map(function (row) {return '['+row.role+'] '+row.text;}).join('\n\n');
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
  function post(endpoint, payload) {
    return get(endpoint,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)});
  }
  function selectConversation(promise) {
    var stamp=++sequence;
    conversation=null;
    fill(el('source'),[],t('choose','Choose…'));
    render();
    status('reading','Opening conversation…');
    promise.then(function (data) {
      if (stamp!==sequence) return;
      conversation=data;
      fill(el('source'),data.sources.map(function (m,i) {return [String(i),m.provider+' / '+m.model];}),t('choose','Choose…'));
      if (data.sources.length===1) el('source').value='0';
      render();
      status('ready','Review the selected context before sending.');
    }).catch(function () { if (stamp===sequence) status('sourceError','This session could not be read. Export a DSH ZIP or import OrbitRun JSON.'); });
  }
  el('file').addEventListener('change',function () {
    if (!el('file').files[0]) return;
    var file=el('file').files[0];
    el('local').value='';
    el('file').value='';
    if (file.size>12*1024*1024){status('sourceError','This session could not be read.');return;}
    selectConversation(get('read',{method:'POST',body:file}));
  });
  el('local').addEventListener('change',function () {if (el('local').value) selectConversation(post('dsh-sessions',{id:el('local').value}));});
  el('source').addEventListener('change',render);
  el('provider').addEventListener('change',function () {
    var route=routes.find(function (r) {return r.id===el('provider').value;});
    fill(el('model'),(route ? route.models : []).map(function(x){return [x,x];}),t('choose','Choose…'));
    render();
  });
  el('model').addEventListener('change',render);
  el('send').addEventListener('click',function () {
    if (busy || el('send').disabled) return;
    var target=el('provider').value, model=el('model').value, source=modelSource();
    if (!window.confirm(t('confirm','Send the reviewed conversation to the selected provider? This can use API quota.')+'\n'+target+' / '+model)) return;
    busy=true;result=null;el('output').hidden=true;
    var request={target:target,model:model,source:source,conversation:conversation,instruction:el('instruction').value.trim()};
    sent=textSelection(source);
    render();status('sending','Waiting for the selected model…');
    post('transfer',request).then(function (data) {
      result=data;el('receipt').textContent=data.target+' / '+data.model+(data.session ? ' · '+data.session : '');
      el('response').textContent=data.response;
      el('output').hidden=false;status('done','The destination model responded.');
    }).catch(function () { status('failed','Transfer did not complete. Check the selected provider and remove any credentials from the transcript.'); })
      .finally(function () {busy=false;render();});
  });
  el('export').addEventListener('click',function () {
    if (!result) return;
    var model={provider:result.target,model:result.model};
    // Each export is attributed to its target reply; older model messages are not relabeled.
    var data={sources:[model],messages:[{role:'user',text:sent.map(function(x){return '['+x.role+'] '+x.text;}).join('\n\n')},{role:'assistant',text:result.response,model:model}]};
    if (result.session) data.session=result.session;
    var item=URL.createObjectURL(new Blob([JSON.stringify(data,null,2)],{type:'application/json'}));
    var link=document.createElement('a');link.href=item;link.download='OrbitRun-context.json';
    document.body.appendChild(link);link.click();link.remove();setTimeout(function(){URL.revokeObjectURL(item);},1500);
  });
  get('models').then(function(data) {
    routes=data.routes;
    fill(el('provider'),routes.map(function(x){return [x.id,x.id];}),t('choose','Choose…'));
    if (!routes.length) status('noRoutes','No direct destinations have been configured on this OrbitRun instance.');
    render();
  }).catch(function(){status('noRoutes','No direct destinations configured.');});
  get('dsh-sessions').then(function(data) {
    if (!data.enabled) return;
    el('local-label').hidden=false;
    fill(el('local'),data.sessions.map(function(s){return [s.id,new Date(s.updated).toLocaleString()+' · '+s.id.slice(0,6)];}),t('choose','Choose…'));
  }).catch(function(){ /* Manual session import remains available. */ });
  window.addEventListener('orbitrun:language',function(){['provider','model','source','local'].forEach(function(key){if(el(key).options[0])el(key).options[0].textContent=t('choose','Choose…');});});
  render();
})();
