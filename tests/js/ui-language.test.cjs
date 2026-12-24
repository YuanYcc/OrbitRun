// SPDX-License-Identifier: AGPL-3.0-only
const {test} = require('node:test');
const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const vm = require('node:vm');
const root = 'internal/web/static/';
function catalogue(lang) { return JSON.parse(readFileSync(root+'i18n/'+lang+'.json','utf8')); }
test('settings and quota keys have Chinese strings; provider/brand names are not rewritten', () => {
  const cn = catalogue('zh-CN'), en = catalogue('en');
  assert.equal(cn['settings.title'],'设置');
  assert.match(cn['quotaUI.verdict'],/额度/);
  assert.equal(cn['quotaUI.why.provider'],'该服务商还没有额度记录');
  const settings = readFileSync('internal/web/templates/settings.html','utf8');
  assert.match(settings,/settings-header-right[^]*?class="lang-switch"/);
  for (const phrase of ['Current Password','Display Timezone','Warning Threshold (%)']) {
    const key = Object.keys(en).find(k => k.startsWith('copy.') && en[k] === phrase);
    assert.ok(key && cn[key] !== phrase && settings.includes(key),phrase);
  }
});
test('explicit desktop language wins across loopback origins and switching saves to the profile', async () => {
  let selected, put;
  const element = {textContent:'Settings',children:[],getAttribute:()=> 'settings.title'};
  const sel = {value:'',addEventListener:(_,f)=>selected=f};
  const meta = {content:'zh-CN'};
  const doc = {getElementById:()=>null,documentElement:{lang:'en'},querySelector:k=> k.includes('orbitrun-ui-language')?meta:k.includes('settings-title')?element:null,
    querySelectorAll:k=>k==='.lang-switch'?[sel]:k==='[data-i18n]'?[element]:[]};
  const window={dispatchEvent(){}};
  const ctx={window,document:doc,Event:class{},navigator:{languages:['en-US']},localStorage:{getItem(){return 'en';},setItem(){}},
    fetch:async (url,req)=>{if(req.method==='PUT'){put=JSON.parse(req.body);return {ok:true};}
      return {ok:true,json:async ()=>catalogue(url.split('/').pop().replace('.json',''))};}};
  vm.runInNewContext(readFileSync(root+'i18n.js','utf8'),ctx);
  await new Promise(setImmediate);
  assert.equal(element.textContent,'设置');
  assert.equal(doc.documentElement.lang,'zh-CN');
  sel.value='zh-TW';selected();await new Promise(setImmediate);
  assert.equal(element.textContent,'設定');
  assert.equal(put.language,'zh-TW');
});

test('server first-paint and browser catalogs are identical for each shipped locale',()=>{
  for(const lang of ['en','ja','zh-CN','zh-TW']){
    const server=JSON.parse(readFileSync('internal/i18n/locales/'+lang+'.json','utf8'));
    assert.deepEqual(server,catalogue(lang),lang);
  }
});
