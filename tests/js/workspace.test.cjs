// SPDX-License-Identifier: AGPL-3.0-only
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const web = path.join(__dirname, '../../internal/web');
const staticFile = name => fs.readFileSync(path.join(web, 'static', name),'utf8');

test('workspace defaults to agents, supports menu navigation and sends provider deep links to Usage', () => {
  const pages = ['agents','quota','handoff','queue'].map(k=>({
    dataset:{orbitPage:k}, attrs:{},
    addEventListener(_,f){this.click=f;},
    setAttribute(k,v){this.attrs[k]=v;},
    removeAttribute(k){delete this.attrs[k];}
  }));
  const app={dataset:{},classList:{contains:()=>false},querySelector:()=>null,querySelectorAll:()=>pages};
  const location={hash:'',search:''};
  const listeners={};
  const win={scrollTo(){},dispatchEvent(){},addEventListener(k,v){listeners[k]=v;}};
  vm.runInNewContext(staticFile('workspace.js'), {document:{getElementById:()=>null,querySelector:()=>app},matchMedia:()=>({matches:false}), location, history:{pushState(_,__,h){location.hash=h;}},window:win,URLSearchParams,Event});
  assert.equal(app.dataset.orbitView,'agents');
  pages[2].click();
  assert.equal(app.dataset.orbitView,'handoff');
  assert.equal(pages[2].attrs['aria-current'],'page');
  assert.equal(pages[0].attrs['aria-current'],undefined);
  location.hash='';
  location.search='?provider=api-integrations';
  listeners.popstate();
  assert.equal(app.dataset.orbitView,'quota');
  location.hash='#queue';
  listeners.hashchange();
  assert.equal(app.dataset.orbitView,'queue');
});

test('handoff document follows all four UI languages without translating typed notes', () => {
  const field = Object.fromEntries(['workbench','goal','done','next','target','copy','status','preview'].map(k=>[k,{
    value:'',textContent:'',addEventListener(n,f){this[n]=f;}
  }]));
  field.goal.value='Untranslated task content';
  field.done.value='Personal verification';
  field.next.value='User notes stay verbatim';
  const listeners={};
  const languages=['en','zh-CN','zh-TW','ja'];
  const tables=Object.fromEntries(languages.map(l=>[l,JSON.parse(staticFile('i18n/'+l+'.json'))]));
  let language='en';
  const win={addEventListener(n,f){listeners[n]=f;},slT(k,vars){
    let value=tables[language][k]||k;
    for(const [name,text] of Object.entries(vars||{})) value=value.replace('{'+name+'}',text);
    return value;
  }};
  vm.runInNewContext(staticFile('handoff.js'), {document:{getElementById:k=>field[k.slice(8)]},window:win,navigator:{}});
  const headings=['Goal','目标','目標','目的'];
  for(const [i,l] of languages.entries()){
    language=l;
    listeners['orbitrun:language']();
    assert.ok(field.preview.value.includes('## '+headings[i]));
    assert.ok(field.preview.value.includes('> Untranslated task content'));
    assert.ok(field.preview.value.includes(tables[l]['handoff.documentGuard']));
    for(const key of ['ingest.guide','ingest.empty','ingest.step4','workspace.queueOff']) assert.ok(tables[l][key]);
  }
  assert.notEqual(tables['zh-CN']['ingest.empty'],tables.en['ingest.empty']);
  assert.match(fs.readFileSync(path.join(web,'templates/dashboard.html'),'utf8'),/data-i18n="ingest.guide"/);
});
