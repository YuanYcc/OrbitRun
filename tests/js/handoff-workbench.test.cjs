// SPDX-License-Identifier: AGPL-3.0-only
const {test} = require('node:test');
const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {join} = require('node:path');
const {runInNewContext} = require('node:vm');
test('from editor to reviewed handoff, without auto-sending or saving notes', async () => {
  const ids = new Map();
  ['workbench','goal','done','next','target','copy','status','preview'].forEach(k => ids.set('handoff-'+k, {
    value:'', textContent:'', addEventListener(n,h){this[n]=h;},
    focus(){this.focused=true;}, select(){this.selected=true;}
  }));
  const el = k => ids.get('handoff-'+k);
  const copies=[];
  runInNewContext(readFileSync(join(__dirname,'../../internal/web/static/handoff.js'),'utf8'), {
    document:{getElementById:k=>ids.get(k)},
    navigator:{clipboard:{writeText:async s=>{copies.push(s);}}},
    window:{},
    fetch(){throw new Error('handoff must never use network');},
    localStorage:{setItem(){throw new Error('notes must never persist automatically');}}
  });
  assert.equal(el('copy').disabled,true);
  el('target').value='Codex'; el('done').value='Go unit tests passed; Windows not tested.';
  el('next').value='Re-run the test on Windows.';
  el('goal').value='Verify installer behavior.'; el('goal').input();
  assert.match(el('preview').value,/Codex/);
  assert.match(el('preview').value,/Windows not tested/);
  assert.equal(copies.length,0);
  await el('copy').click();
  assert.equal(copies[0],el('preview').value);
  assert.match(el('status').textContent,/Copied/);
  el('done').value='api_key=sk-not-a-real-credential-for-this-test'; el('done').input();
  assert.equal(el('preview').value,'');
  assert.equal(el('copy').disabled,true);
  await el('copy').click();
  assert.equal(copies.length,1);
});

test('desktop handoff seals only owner-reviewed text and invalidates stale or unauthorized copies', async () => {
  const ids = new Map();
  for(const k of ['workbench','goal','done','next','target','copy','status','preview','download','context','context-wrap','target-other','target-other-wrap','target-model','provenance','package','package-status','remove-source'])
    ids.set('handoff-'+k,{value:'',textContent:'',addEventListener(name,h){this[name]=h;},focus(){},select(){}});
  const el=k=>ids.get('handoff-'+k), listeners={}, outbound=[], copies=[], calls=[];
  let allowClaude=false;
  const promiseFor = () => new Promise(resolve=>calls.push(resolve));
  runInNewContext(readFileSync(join(__dirname,'../../internal/web/static/handoff.js'),'utf8'), {
    document:{getElementById:k=>ids.get(k),querySelector:()=>({content:''})},
    navigator:{clipboard:{writeText:async s=>copies.push(s)}},
    window:{orbitClaudeManualAllowed:()=>allowClaude,addEventListener:(name,fn)=>listeners[name]=fn,confirm:()=>true},
    fetch:(url,opt)=>{outbound.push([url,JSON.parse(opt.body)]);return promiseFor();},
    localStorage:{setItem(){throw new Error('notes must never persist automatically');}}
  });
  listeners['orbitrun:manual-handoff-source']({detail:{source:{provider:'Codex',model:'fixture-1'},text:'public note\napi_key=sk-this-is-not-an-actual-key'}});
  assert.equal(el('package').disabled,true);
  assert.equal(el('copy').disabled,true);
  el('target').value='Claude Code'; el('target').change();
  el('target-model').value='claude-fixture-1';el('target-model').input();
  assert.equal(el('package').disabled,true);
  assert.equal(el('copy').disabled,true);
  assert.match(el('status').textContent,/credential/);
  el('context').value='public note, redacted';el('context').input();
  assert.equal(el('package').disabled,true);
  allowClaude=true;listeners['orbitrun:claude-manual-consent']();
  assert.equal(el('package').disabled,false);
  assert.equal(el('copy').disabled,true);
  const first=el('package').click();
  assert.equal(outbound.length,1);
  assert.deepEqual(outbound[0][1].destination,{provider:'Claude Code',model:'claude-fixture-1'});
  assert.match(outbound[0][1].text,/redacted/);
  assert.doesNotMatch(outbound[0][1].text,/sk-this/);
  assert.equal(outbound[0][0],'/api/v1/handoff/export-source?mode=manual');
  el('context').value='now revised'; el('context').input();
  calls[0]({ok:true,json:async()=>({kind:'orbitrun.manual.v1',digest:'a'.repeat(64),document:'stale output'})});
  await first;
  assert.equal(el('copy').disabled,true);
  const second=el('package').click();
  calls[1]({ok:true,json:async()=>({kind:'orbitrun.manual.v1',digest:'b'.repeat(64),document:'sealed from revised text'})});
  await second;
  assert.equal(el('preview').value,'sealed from revised text');
  await el('copy').click();
  assert.deepEqual(copies,['sealed from revised text']);
  allowClaude=false;listeners['orbitrun:claude-manual-consent']();
  assert.equal(el('copy').disabled,true);
  await el('copy').click();
  assert.equal(copies.length,1);
  assert.equal(outbound.length,2);
  el('target').value='any'; el('target').change();
  el('target-other').value='Local agent'; el('target-other').input();
  assert.equal(el('package').disabled,true,'a Claude model ID cannot bypass the gate with another provider label');
  el('target-model').value='fixture-2';el('target-model').input();
  el('target-other').value='Anthropic';el('target-other').input();
  assert.equal(el('package').disabled,true,'Anthropic alias cannot bypass the gate');
  el('target-other').value='';el('target-other').input();
  assert.equal(el('package').disabled,true,'custom provider must be named');
  assert.equal(el('copy').disabled,true);
});
