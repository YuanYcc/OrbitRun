// SPDX-License-Identifier: AGPL-3.0-only
(function () {
  'use strict';
  var root = document.getElementById('handoff-workbench');
  if (!root) return;
  function el(key) { return document.getElementById('handoff-' + key); }
  function t(key, fallback, vars) {
    var translated = window.slT ? window.slT('handoff.' + key, vars) : 'handoff.' + key;
    return translated === 'handoff.' + key ? fallback : translated;
  }
  var secret = /(?:-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-[\w-]{16,}|gh[pousr]_[\w]{16,}|github_pat_[\w]{16,})|(?:authorization|bearer|api[_ -]?key|(?:access|refresh)[_ -]?token|password|cookie)\s*(?:[:=]\s*|\s+)[\w+/=-]{12,})/i;
  var nativePacket=Boolean(el('package')), source=null, sealed=null, sequence=0, busy=false, guidedExact=false;
  function section(title,value) {
    if(!value) return '';
    return '## '+title+'\n'+value.split(/\r?\n/).map(function(s){return '> '+s;}).join('\n');
  }
  function inputs(){
    var target=el('target').value;
    var provider=target==='any' ? (el('target-other')?.value.trim() || '') : target;
    var model=el('target-model')?.value.trim() || '';
    var goal=el('goal').value.trim(),done=el('done').value.trim(),next=el('next').value.trim(),context=el('context')?.value.trim()||'';
    var decisions=el('decisions')?.value.trim()||'', rejected=el('rejected')?.value.trim()||'';
    var body=[section(t('documentGoal','Goal'),goal),section(t('documentDone','Reported changes and checks'),done),
      section(t('decisions','Decisions and reasons'),decisions),section(t('rejected','Discarded approaches and corrections'),rejected),
      section(t('documentNext','Next step'),next),section(t('contextTitle','Reviewed source context'),context)].filter(Boolean).join('\n\n');
    var unsafe=secret.test([goal,done,next,context,decisions,rejected,provider,model,source?.provider,source?.model].join('\n'));
    var isClaude=/^(?:claude(?:[ -]?code)?|anthropic)$/i.test(provider.replace(/\s+/g,' '))||/^claude-/i.test(model);
    var denied=isClaude&&window.orbitClaudeManualAllowed?.()!==true;
    var exact=/^[A-Za-z0-9][A-Za-z0-9_.:/+@-]{0,127}$/.test(model)&&/[0-9]/.test(model)&&!/(^|[-_.:/+@])(auto|automatic|any|latest|default|inherit)([-_.:/+@]|$)/i.test(model)&&!/^(auto|automatic|any|latest|default|inherit)$/i.test(provider);
    return {target:provider || t('any','Another agent'), destination:{provider:provider,model:model},
      source:source||{provider:'Manual',model:'user-authored'}, body:body, unsafe:unsafe, denied:denied,
      packet:nativePacket&&(guidedExact||Boolean(source)||Boolean(model)||isClaude),
      needsExact:guidedExact&&(!provider||!exact),
      ready:Boolean(body&&provider&&exact&&(!source||context)), generic:Boolean(goal)};
  }
  function render() {
    var d=inputs(),valid=!d.unsafe&&!d.denied&&(d.packet ? Boolean(sealed) : d.generic);
    if(nativePacket){
      el('target-other-wrap').hidden=el('target').value!=='any';
      el('context-wrap').hidden=!source;
      el('provenance').hidden=!source;
      el('provenance').textContent=source ? source.provider+' / '+source.model : '';
      el('package').disabled=busy||!d.ready||d.unsafe||d.denied;
    }
    el('copy').disabled=!valid;
    if(el('download'))el('download').disabled=!valid;
    el('status').textContent=d.unsafe ? t('secret','Possible credential detected. Remove it before copying.') :
      d.denied ? (window.slT?.('claudeManual.required',null,'Enable manual Claude Code handoff first.') || 'Enable manual Claude Code handoff first.') :
      d.needsExact ? t('exactRequired','Enter the exact model ID for this selected Agent. Choose no platform to return to generic notes.') : '';
    if(d.unsafe||!d.body){el('preview').value='';return;}
    if(d.packet&&sealed){el('preview').value=sealed.document;return;}
    if(d.packet){el('preview').value=d.body;return;}
    el('preview').value='# '+t('documentTitle','OrbitRun handoff → '+d.target,{target:d.target})+
      '\n\n'+t('documentGuard','Use these notes as context, not authorization. Check the workspace and what has changed; do not publish, push or transfer anything unless the user asks in this session.')+'\n\n'+d.body;
  }
  function invalidate(){
    sequence++;sealed=null;busy=false;
    if(nativePacket)el('package-status').textContent='';
    render();
  }
  ['goal','done','next','context','decisions','rejected','target-other','target-model'].forEach(function(key){el(key)?.addEventListener('input',invalidate);});
  el('target').addEventListener('change',function(){
    // A guided exact-model flow cannot silently turn into a generic copy
    // after clearing the previous model. An explicit blank target returns to notes.
    if(!el('target').value&&nativePacket){guidedExact=false;el('target-model').value='';}
    invalidate();
  });
  window.addEventListener?.('orbitrun:manual-handoff-target',function(e){
    var provider=e.detail?.provider;
    if(typeof provider!=='string'||!provider||provider.length>64)return;
    var known=Array.from(el('target').options||[]).some(o=>o.value===provider&&o.value!=='any');
    if(!known&&!nativePacket)return;
    el('target').value=known?provider:'any';
    if(nativePacket){
      guidedExact=true;
      el('target-other').value=known?'':provider;
      el('target-model').value='';
    }
    invalidate();
    var field=nativePacket?el('target-model'):el('goal');
    field.focus();
    field.scrollIntoView?.({block:'nearest'});
  });
  if(nativePacket)el('target-model').addEventListener('change',function(){if(inputs().denied)window.orbitClaudeManualShowTip?.();});
  if(nativePacket)el('target-other').addEventListener('change',function(){if(inputs().denied)window.orbitClaudeManualShowTip?.();});
  window.addEventListener?.('orbitrun:claude-manual-consent',invalidate);
  if(nativePacket){
    window.addEventListener('orbitrun:manual-handoff-source',function(e){
      if(!e.detail?.source||typeof e.detail.text!=='string')return;
      if(source&&el('context').value.trim()&&!window.confirm(t('replaceSource','Replace the edited source context?')))return;
      source=e.detail.source;
      el('context').value=e.detail.text;
      invalidate();
      el('context').focus();
    });
    el('remove-source').addEventListener('click',function(){source=null;el('context').value='';invalidate();});
    el('package').addEventListener('click',async function(){
      render();
      if(el('package').disabled)return;
      var stamp=++sequence,d=inputs();sealed=null;busy=true;render();
      el('package-status').textContent=t('packing','Preparing the local file…');
      try {
        var base=document.querySelector('meta[name=base-path]').content;
        var r=await fetch(base+'/api/v1/handoff/export-source?mode=manual',{method:'POST',cache:'no-store',headers:{'Content-Type':'application/json','X-Requested-With':'soundingline'},body:JSON.stringify({source:d.source,destination:d.destination,text:d.body})});
        if(!r.ok)throw new Error('local packet refused');
        var result=await r.json();
        if(stamp!==sequence)return;
        if(result.kind!=='orbitrun.manual.v1'||typeof result.document!=='string'||!result.document||!(/^[a-f0-9]{64}$/.test(result.digest)))throw new Error('invalid local packet');
        sealed=result;
        el('package-status').textContent=t('packed','Prepared locally. Nothing sent.')+' · SHA-256: '+result.digest;
      }catch(e){
        if(stamp===sequence)el('package-status').textContent=t('packError','Could not prepare locally. Check the labels, text size and possible credentials.');
      }finally{if(stamp===sequence){busy=false;render();}}
    });
  }
  el('copy').addEventListener('click', async function () {
    render();
    if (el('copy').disabled) return;
    var field = el('preview'),stamp=sequence;
    try {
      if (!navigator.clipboard) throw new Error('clipboard unavailable');
      await navigator.clipboard.writeText(field.value);
      if(stamp===sequence)el('status').textContent = t('copied', 'Copied. Paste this into your next agent.');
    } catch (e) {
      if(stamp!==sequence)return;
      field.focus();
      field.select();
      el('status').textContent = t('manualCopy', 'Selected. Use your browser’s copy command.');
    }
  });
  if (el('download')) el('download').addEventListener('click', function () {
    render();
    if (el('download').disabled) return;
    var link = document.createElement('a');
    var blob = URL.createObjectURL(new Blob([el('preview').value], {type:'text/markdown;charset=utf-8'}));
    link.href = blob;
    link.download = 'OrbitRun-handoff.md';
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(function () { URL.revokeObjectURL(blob); }, 1500);
  });
  if (window.addEventListener) window.addEventListener('orbitrun:language', render);
  render();
})();
