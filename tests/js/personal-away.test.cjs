// SPDX-License-Identifier: AGPL-3.0-only
'use strict';
const {test}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm'),path=require('node:path');
const src=fs.readFileSync(path.join(__dirname,'../../internal/web/static/personal-ai.js'),'utf8');
function fixture(initial=null, available=true){
 class Element{
  constructor(tag){this.tag=tag;this.children=[];this.attributes=new Set();this.value='';this.style={};this.dataset={};}
  append(n){this.children.push(n);if(n.tag==='option'&&this.children.length===1)this.value=n.pendingValue; if(n.tag==='option')n.owner=this;}
  get options(){return this.children;}
  set value(v){this.pendingValue=v;if(this.tag==='option'&&this.owner?.children[0]===this&&!this.owner.value)this.owner.value=v;}
  get value(){return this.pendingValue;}
  get valueAsNumber(){return this.value===''?NaN:Number(this.value);}
  get childElementCount(){return this.children.length;}
  replaceChildren(){this.children=[];this.value=undefined;}
  toggleAttribute(k,on){if(on)this.attributes.add(k);else this.attributes.delete(k);}
  setAttribute(){}
  querySelectorAll(sel){const all=this.children.flatMap(x=>[x,...x.querySelectorAll(sel)]);return all.filter(x=>sel==='input:checked'?x.tag==='input'&&x.checked:x.tag===sel);}
  querySelector(sel){return this.querySelectorAll(sel)[0]||null;}
  reset(){for(const id of ['awayBudget','awayMinutes','awayMaxSteps'])el(id).value='';el('awayStop').checked=false;}
 }
 const els=new Map(),el=id=>{if(!els.has(id))els.set(id,new Element('div'));return els.get(id);};
 const html=new Element('html');html.lang='zh-CN';
 const draft='a'.repeat(32),other='b'.repeat(32),id='c'.repeat(32),fingerprint='d'.repeat(64);
 const target={id:draft,platform:'Codex',model:'Approved model',verifier:true};
 const v={id,fingerprint,revision:1,policy:{drafts:{inspect:[draft]}},targets:{[draft]:target},report:{steps:[]}};
 const sent=[];let state=initial, confirmations=0,poller;
 const success=doc=>({ok:true,json:async()=>doc});
 const fetch=async(url,init)=>{
  if(!init.body)return success(url.includes('?id=')?v:{enabled:true,maxReplans:2,plans:[v],drafts:[target,{id:other,platform:'Other',model:'Not allowed'}]});
  const b=JSON.parse(init.body);sent.push(b);
  if(b.action==='away-status')return success({available,away:state});
  if(b.action==='away-authorize'){state={state:'queued',budgetMicros:b.away.budgetMicros,maxSteps:b.away.maxSteps,started:0};return success({available,away:state});}
  if(b.action==='away-revoke'){state={state:'stopping'};return success({available,away:state});}
  throw Error('unexpected call');
 };
 vm.runInNewContext(src,{document:{documentElement:html,body:{dataset:{base:''}},getElementById:el,createElement:t=>new Element(t)},window:{confirm:()=>{confirmations++;return true;}},fetch,Intl,setInterval:f=>poller=f});
 return{el,html,sent,draft,confirmations:()=>confirmations,update:s=>state=s,poll:()=>poller()};
}
const settle=()=>new Promise(setImmediate);
test('away starts closed and asks once for a bounded whitelist, then revokes without a second prompt',async()=>{
 const f=fixture();await settle();
 assert.equal(f.el('awayState').textContent,'已关闭');assert.equal(f.el('awayPanel').open,false);
 const fields=f.el('awayModels').querySelectorAll('input');assert.equal(fields.length,1);assert.equal(fields[0].value,f.draft);assert.ok(!fields[0].checked);
 fields[0].checked=true;f.el('awayStop').checked=true;
 f.el('awayBudget').value='0.001234';f.el('awayMinutes').value='30';f.el('awayMaxSteps').value='2';
 f.el('awayForm').onsubmit({preventDefault(){}});await settle();
 assert.equal(f.confirmations(),1);assert.deepEqual(f.sent.find(x=>x.action==='away-authorize').away,{budgetMicros:1234,maxMinutes:30,maxSteps:2,modelDraftIds:[f.draft],stopOnFailure:true});
 assert.equal(f.el('awayState').textContent,'已授权，尚未启动');assert.ok(!f.html.attributes.has('data-away-running'));
 f.update({state:'running',steps:[{step:'inspect',state:'running',model:'Codex'}]});f.poll();await settle();
 assert.equal(f.el('awayState').textContent,'暂离模式 · 自动执行中');assert.ok(f.html.attributes.has('data-away-running'));
 assert.match(f.el('awaySteps').children[0].children[1].textContent,/消耗: 未知/);
 f.el('awayRevoke').onclick();await settle();
 assert.equal(f.confirmations(),1);assert.ok(f.sent.some(x=>x.action==='away-revoke'));
 assert.equal(f.el('awayState').textContent,'已请求停止，等待确认');assert.ok(!f.html.attributes.has('data-away-running'));
});
test('missing execution backend stays unavailable, not authorized',async()=>{
 const f=fixture(null,false);await settle();
 assert.equal(f.el('awayState').textContent,'执行端不可用');
 assert.equal(f.el('awayAuthorize').disabled,true);
 assert.deepEqual(f.sent.map(x=>x.action),['away-status']);
});
