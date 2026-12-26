// SPDX-License-Identifier: AGPL-3.0-only
const {test}=require('node:test'),assert=require('node:assert/strict');
const {readFileSync}=require('node:fs'),{join}=require('node:path'),{runInNewContext}=require('node:vm');
const code=readFileSync(join(__dirname,'../../internal/web/static/model-handoff.js'),'utf8');
const drain=()=>new Promise(setImmediate);
const A={provider:'Codex',model:'source-1'},B={provider:'Gemini',model:'source-2'};
const convo={sources:[A,B],messages:[{role:'user',text:'first question'},{role:'assistant',model:A,text:'old answer'},{role:'user',text:'second question'},{role:'assistant',model:B,text:'new answer'}]};
function fixture(){
  const names=['file','local','source','provider','model','instruction','send','status','selection','review','preview','cancel','save-source','prepare-manual','output','receipt','response','export','load-routes','local-label','routes-status'];
  const ids=Object.fromEntries(names.map(name=>[name,{value:'',textContent:'',dataset:{},options:[],files:[],
    addEventListener(k,h){this[k]=h;},replaceChildren(...opts){this.options=opts;this.value=opts[0]?.value||'';},
    add(o){this.options.push(o)},get selectedIndex(){return this.options.findIndex(o=>o.value===this.value);}
  }]));
  const requests=[],confirmations=[],downloads=[];
  let confirmYes=false;
  const ok=data=>({ok:true,json:async()=>data});
  runInNewContext(code,{
    document:{querySelector:()=>({content:''}),getElementById:k=>ids[k.slice(9)],
      createElement:()=>({click(){downloads.push(this.href);},remove(){}}),body:{appendChild(){}}},
    window:{confirm:s=>{confirmations.push(s);return confirmYes;},addEventListener(){},dispatchEvent(){}},
    Option:class{constructor(text,value){this.textContent=text;this.value=value;}},
    CustomEvent:class{},
    AbortController,URL:{createObjectURL:()=>String(downloads.length+1),revokeObjectURL(){}},Blob,setTimeout:()=>{},
    fetch(url,options){
      if(url.endsWith('/dsh-sessions')&&!options.method)return Promise.resolve(ok({enabled:true,sessions:[{id:'sample-1',updated:'2026-01-01'}]}));
      return new Promise(resolve=>requests.push({endpoint:url.split('/').pop(),options,resolve:data=>resolve(ok(data)),fail:()=>resolve({ok:false,status:400})}));
    }
  });
  const el=k=>ids[k],take=endpoint=>{const item=requests.find(r=>r.endpoint===endpoint&&!r.taken);assert(item,'expected '+endpoint);item.taken=true;return item;};
  const upload=(name,size=50)=>{el('file').files=[{name,size}];el('file').change();};
  const choose=(key,value)=>{el(key).value=value;el(key).change();};
  const cleared=()=>{for(const name of ['send','save-source','prepare-manual','export'])assert.equal(el(name).disabled,true,name);assert.equal(el('output').hidden,true);assert.equal(el('preview').textContent,'');assert.equal(el('response').textContent,'');};
  return {el,requests,confirmations,downloads,take,upload,choose,cleared,setConfirm:value=>confirmYes=value};
}
test('source read failures and pending replies cannot leak a previous selection',async()=>{
  const f=fixture(),{el,choose,upload,take,cleared}=f;
  await drain();
  upload('old.json'); await drain(); take('read').resolve(convo); await drain();
  choose('source','0'); assert.match(el('selection').textContent,/Codex \/ source-1 · 2 messages · old.json/);
  assert.match(el('preview').textContent,/old answer/); assert.doesNotMatch(el('preview').textContent,/new answer/);
  el('load-routes').click();take('models').resolve({routes:[{id:'Fixture',models:['target-1']}]});await drain();
  choose('provider','Fixture');choose('model','target-1');
  el('send').click();assert.match(f.confirmations[0],/Codex \/ source-1 · 2 messages[\s\S]*old.json[\s\S]*Fixture \/ target-1/);
  assert.equal(f.requests.filter(r=>r.endpoint==='transfer').length,0);
  f.setConfirm(true);el('send').click();
  take('transfer').resolve({target:'Fixture',model:'target-1',response:'fixture reply'});await drain();
  assert.equal(el('export').disabled,false);assert.equal(el('output').hidden,false);
  choose('source','1');assert.equal(el('output').hidden,true);assert.equal(el('export').disabled,true);assert.equal(el('receipt').textContent,'');
  assert.match(el('selection').textContent,/Gemini \/ source-2 · 2 messages/);
  el('save-source').click();const exportReq=take('export-source');
  choose('source','0');exportReq.resolve({source:B,messages:[]});await drain();
  assert.deepEqual(f.downloads,[],'a stale export never downloads');
  upload('slow.json');await drain();const oldRead=take('read');cleared();
  upload('too-large.json',12*1024*1024+1);cleared();
  assert.match(el('status').textContent,/12 MiB/);
  oldRead.resolve(convo);await drain();cleared();
  upload('fresh.json');await drain();const fresh=take('read');
  upload('unreadable.json');await drain();take('read').fail();await drain();
  fresh.resolve(convo);await drain();cleared();assert.match(el('status').textContent,/could not be read/);
  choose('local','sample-1');await drain();take('dsh-sessions').resolve(convo);await drain();choose('source','1');
  choose('local','');cleared();
});
test('an old route or response cannot be reused after a changed selection',async()=>{
  const f=fixture(),{el,choose,upload,take}=f;
  upload('first.json');await drain();take('read').resolve(convo);await drain();choose('source','0');
  el('load-routes').click();take('models').resolve({routes:[{id:'Fixture',models:['target-1']}]});await drain();
  choose('provider','Fixture');choose('model','target-1');
  f.setConfirm(true);el('send').click();const pending=take('transfer');
  // The ordinary controls are disabled in flight, but a synthetic late selection
  // still cannot let the previous completion become the new source's result.
  choose('source','1');assert(pending.options.signal.aborted);
  pending.resolve({target:'Fixture',model:'target-1',response:'late reply'});await drain();
  assert.equal(el('output').hidden,true);assert.equal(el('export').disabled,true);
  el('load-routes').click();assert(el('send').disabled);take('models').fail();await drain();
  assert.equal(el('model').value,'');assert.equal(el('provider').value,'');assert(el('send').disabled);
  assert.match(el('routes-status').textContent,/Could not load/);
});
