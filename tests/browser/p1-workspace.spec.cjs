// SPDX-License-Identifier: AGPL-3.0-only
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const out=process.env.ORBITRUN_SCREENSHOTS,stage=process.env.ORBITRUN_P1_FIXTURE;
const base=process.env.ORBITRUN_TEST_URL, login=base+'/_orbitrun/desktop/'+process.env.ORBITRUN_DESKTOP_TICKET;
const locales=['zh-CN','ja','zh-TW','en'];
const catalogs=Object.fromEntries(locales.map(l=>[l,require('../../internal/web/static/i18n/'+l+'.json')]));
const shot=(p,n)=>out?p.screenshot({path:path.join(out,n+'.png')}):Promise.resolve();
async function theme(p,preset){
 await p.locator('[data-appearance-open]').first().click();
 await p.locator('[data-preset="'+preset+'"]').click();
 await p.locator('[data-appearance-close]').click();
}
async function main(){
 if(out)fs.mkdirSync(out,{recursive:true});
 const b=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,args:['--no-sandbox']});
 try{
 const context=await b.newContext({locale:'zh-CN', viewport:{width:1280,height:970}, acceptDownloads:true, permissions:['clipboard-read','clipboard-write']});
 const p=await context.newPage(),e=q=>p.locator(q),errors=[];
 p.setDefaultTimeout(10000);p.on('pageerror',e=>errors.push(e.message));
 if(stage==='empty') await p.goto(login);
 else {
  await p.goto(base+'/login');
  await e('#username').fill('orbitrun-fixture');await e('#password').fill('local-development-only');
  await e('form.login-form button[type=submit]').click();
 }
 await e('.workspace-nav').waitFor();
 const api=base+'/?provider=api-integrations#quota';
 const first=await context.request.get(api,{headers:{'Accept-Language':'zh-CN'}});
 const html=await first.text();
 assert.ok(html.includes('<title>API 接入 - OrbitRun</title>'),'first-paint API title: '+first.status()+' '+html.match(/<title>[^<]*/)?.[0]);
 assert.ok(html.includes(catalogs['zh-CN']['copy.ff08a9dbaee216']),'localized initial statistics loading state');
 await e('.workspace-api-link').click();
 // The report is server-rendered before deferred workspace.js selects the quota view.
 await e('.orbit-workspace[data-orbit-view="quota"] .workspace-api-reports').waitFor();
 assert.equal(await e('#v1-strip').isVisible(),false);
 assert.equal(await e('.workspace-api-link').getAttribute('aria-current'),'page');
 await p.waitForFunction(()=>document.querySelector('#api-integrations-active-window-select'));
 for(const [idx,l] of locales.entries()){
  const t=catalogs[l];
  if(idx)await e('.lang-switch').first().selectOption(l,{force:true});
  await p.waitForFunction(lang=>document.documentElement.lang===lang,l);
  await p.waitForFunction(want=>document.title===want,t['workspace.api']+' - OrbitRun');
  assert.equal(await e('.workspace-api-reports .welcome-title').innerText(),t['workspace.api']);
  if(await e('.provider-switcher-label').count()) assert.equal(await e('.provider-switcher-label').innerText(),t['workspace.api']);
  assert.equal(await e('.api-integrations-insights-controls-label').innerText(),t['ingest.activeWindow']);
  assert.equal(await e('#api-integrations-metric-select').getAttribute('aria-label'),t['ingest.chartMetric']);
  const stats=e('#api-integrations-all-time-stats');
  const recent=e('#api-integrations-recent-stats');
  if(stage==='empty'){
    await p.waitForFunction(label=>document.querySelector('#api-integrations-all-time-stats')?.textContent.includes(label),t['ingest.allTimeEmpty']);
    assert.equal(await stats.innerText(),t['ingest.allTimeEmpty']);
    assert.equal(await recent.innerText(),t['ingest.recentEmpty']);
    assert.equal((await e('#api-integrations-grid').innerText()).trim(),t['ingest.noUsage']);
  }else{
    await p.waitForFunction(label=>document.querySelector('#api-integrations-all-time-stats')?.textContent.includes(label),t['ingest.trackedIntegrations']);
    await p.waitForFunction(label=>document.querySelector('#api-integrations-recent-stats')?.textContent.includes(label),t['ingest.rangeTokens']);
    assert.ok((await stats.innerText()).includes(t['ingest.totalTokensDetail']));
    assert.ok((await recent.innerText()).includes(t['ingest.rangeDetail']));
    assert.equal(await stats.locator('.insight-stat').filter({hasText:t['ingest.totalTokensDetail']}).locator('.insight-stat-value').innerText(),'56');
    assert.match(await e('#api-integrations-grid').innerText(),/fixture-integration/);
  }
  assert.equal(await e('#api-integrations-active-window-select option[value="3d"]').textContent(),t['ingest.windowDays'].replace('{n}','3'));
  await p.waitForFunction(label=>window.Chart?.getChart(document.getElementById('usage-chart'))?.options.scales.y.title.text===label,t['copy.e8c0b1c887eb97']);
  await e('#api-integrations-metric-select').selectOption('requestCount');
  await p.waitForFunction(label=>window.Chart?.getChart(document.getElementById('usage-chart'))?.options.scales.y.title.text===label,t['copy.ada27592c9578e']);
  await e('#api-integrations-metric-select').selectOption('tokenPerCall');

 }
 console.log('PASS API integrations first-paint zh-CN and live en/zh-CN/zh-TW/ja switching; localized '+stage+' states and selectors; forecast absent');
 await e('.lang-switch').first().selectOption('zh-CN',{force:true});
 await p.waitForFunction(()=>document.documentElement.lang==='zh-CN');
 await shot(p,'p1-api-'+stage+'-zh');
 if(stage==='recorded'){assert.deepEqual(errors,[]);return;}
 await e('[data-orbit-page=queue]').click();
 await e('#v1-strip').waitFor();
 assert.equal(await e('.workspace-api-reports').isVisible(),false);
 assert.equal(await e('#workspace-forecast-title').innerText(),catalogs['zh-CN']['workspace.forecast']);
 await e('#v1-task-cost').fill('5');
 await e('#v1-week-cost').fill('12');
 await shot(p,'p1-forecast-separate-zh');
 await e('[data-orbit-page=handoff]').click();
 assert.match(await e('.transfer-manual-note').innerText(),/不保存这份草稿/);
 await e('#handoff-goal').fill('A note for this device only.');
 assert.match(await e('#handoff-preview').inputValue(),/this device only/);
 await e('#handoff-copy').click();
 assert.match(await p.evaluate(()=>navigator.clipboard.readText()),/this device only/);
 const fixture={sources:[{provider:'Codex',model:'source-fixture-2'}],messages:[
    {role:'user',text:'Review the test sample.'},
    {role:'assistant',text:'Reviewed context from the fixture',model:{provider:'Codex',model:'source-fixture-2'}}
 ]};
 let transfers=0;p.on('request',r=>{if(r.method()==='POST'&&r.url().endsWith('/api/v1/handoff/transfer'))transfers++});
 await e('#transfer-file').setInputFiles({name:'fixture.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(fixture))});
 await p.waitForFunction(()=>document.querySelector('#transfer-source').value==='0');
 await e('#transfer-review > summary').click();assert.match(await e('#transfer-preview').innerText(),/Reviewed context from the fixture/);
 const download=p.waitForEvent('download');await e('#transfer-save-source').click();assert.equal((await download).suggestedFilename(),'OrbitRun-context.json');
 assert.equal(transfers,0);
 await e('#transfer-load-routes').click();await e('#transfer-provider').selectOption('OpenAI-compatible');await e('#transfer-model').selectOption('model-fixture-1');
 await e('#transfer-instruction').fill('Fixture instruction.');
 const dialogCheck=async accept=>{
   const clicked=e('#transfer-send').click();
   const d=await p.waitForEvent('dialog');assert.match(d.message(),/发送到以下 API 连接和模型/);
   assert.match(d.message(),/OpenAI-compatible \/ model-fixture-1/);
   await (accept?d.accept():d.dismiss());await clicked;
 };
 await dialogCheck(false);assert.equal(transfers,0);
 await dialogCheck(true);await e('#transfer-output').waitFor();
 assert.equal(transfers,1);assert.match(await e('#transfer-response').innerText(),/selected fixture replied/);
 await shot(p,'p1-handoff-local-vs-confirmed-zh');
 console.log('PASS typed preview/copy and exported source send nothing; decline sends nothing; exact confirmed model sent once to loopback fixture');
 // Keep the backdrop and preset geometry identical so this tests the material, not a wallpaper swap.
 await theme(p,'mist');
 await p.addStyleTag({content:'.orbit-workspace{background:linear-gradient(119deg,#e7eef9,#d3def1) !important}'});
 const metrics=()=>p.evaluate(()=>{
   const pick=sel=>{const s=getComputedStyle(document.querySelector(sel));return {bg:s.background,shadow:s.boxShadow,blur:s.backdropFilter}};
   return {page:pick('.orbit-workspace'),nav:pick('.workspace-nav'),panel:pick('.orbit-model-handoff'),control:pick('#transfer-instruction')};
 });
 await p.evaluate(()=>document.documentElement.dataset.orbitGlass='off');
 const plain=await metrics();await shot(p,'p1-same-background-flat');
 await p.evaluate(()=>document.documentElement.dataset.orbitGlass='on');
 const glass=await metrics();await shot(p,'p1-same-background-glass');
 assert.equal(plain.page.bg,glass.page.bg);
 for(const k of ['nav','panel','control']){assert.notEqual(plain[k].bg,glass[k].bg,k);assert.notEqual(plain[k].shadow,glass[k].shadow,k);}
 assert.match(glass.nav.blur,/blur/);assert.match(glass.panel.blur,/blur/);assert.equal(glass.control.blur,'none');
 await p.emulateMedia({reducedMotion:'reduce'});
 await p.waitForFunction(()=>matchMedia('(prefers-reduced-motion: reduce)').matches && getComputedStyle(document.querySelector('.workspace-nav')).backdropFilter==='none');
 const reduced=await metrics();
 assert.equal(reduced.nav.blur,'none');assert.equal(reduced.panel.blur,'none');assert.match(reduced.panel.bg,/linear-gradient/);
 await shot(p,'p1-same-background-reduced-motion');
 await p.emulateMedia({reducedMotion:'no-preference',forcedColors:'active'});
 await p.waitForFunction(()=>matchMedia('(forced-colors: active)').matches && getComputedStyle(document.querySelector('.workspace-nav')).backdropFilter==='none');
 const forced=await metrics();
 assert.equal(forced.nav.blur,'none');assert.equal(forced.panel.blur,'none');
 await p.emulateMedia({forcedColors:'none'});
 await p.waitForFunction(()=>!matchMedia('(forced-colors: active)').matches);
 const enhancedRuleRemoved=await p.evaluate(()=>{
   const workspace=[...document.styleSheets].find(s=>s.href?.includes('/workspace.css'));
   const idx=[...workspace.cssRules].findIndex(r=>r.conditionText?.includes('backdrop-filter:')&&r.conditionText?.includes('blur'));
   if(idx===-1)return false;
   workspace.deleteRule(idx);return true;
 });
 assert.equal(enhancedRuleRemoved,true);
 const unsupported=await metrics();assert.equal(unsupported.nav.blur,'none');assert.equal(unsupported.panel.blur,'none');
 assert.match(unsupported.panel.bg,/linear-gradient/);
 await p.evaluate(()=>document.documentElement.dataset.perf='low');
 const low=await metrics();assert.equal(low.nav.blur,'none');assert.equal(low.panel.blur,'none');assert.equal(low.panel.bg,plain.panel.bg);
 await p.setViewportSize({width:390,height:820});
 assert.ok(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
 assert.deepEqual(errors,[]);
 console.log('PASS fixed identical backdrop: nav, handoff panel and input surfaces differ; nav/panel blur only; reduced-motion, forced-color, low-performance and narrow viewport pass');
 }finally{await b.close();}
}
main().catch(e=>{console.error(e);process.exit(1)});
