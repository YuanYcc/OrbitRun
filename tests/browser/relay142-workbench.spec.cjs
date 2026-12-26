// SPDX-License-Identifier: AGPL-3.0-only
const assert = require('node:assert/strict');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
(async () => {
 const browser = await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});
 const base=process.env.ORBITRUN_TEST_URL, req=[], errs=[], remote=[];
 try {
  const context=await browser.newContext({locale:'zh-CN',viewport:{width:1220,height:870}});
  const p=await context.newPage();const el=id=>p.locator('#relay142'+(id?'-'+id:''));
  p.on('pageerror',error=>errs.push(error.message));
  await p.route('**/*', route => {
   const r=route.request(), url=new URL(r.url());
   if(url.origin!==base && ['http:','https:'].includes(url.protocol)){remote.push(url.origin);return route.abort();}
   if(url.pathname.endsWith('/api/v1/relay142'))req.push({verb:r.method(),body:r.method()==='POST'?r.postDataJSON():null});
   return route.continue();
  });
  await p.goto(base+'/_orbitrun/desktop/'+process.env.ORBITRUN_DESKTOP_TICKET);
  await p.locator('[data-orbit-page=handoff]').click();
  await el('title').click();
  assert.equal(await el('enable').isChecked(),false);
  assert.equal(await el('controls').isHidden(),true);
  assert.deepEqual(req,[],'no passive relay reads or sends');
  await el('enable').check();
  await p.waitForFunction(()=>document.querySelector('#relay142-source').options.length>1);
  assert.equal(await el('source').inputValue(),'');
  assert.equal(await el('destination').inputValue(),'');
  assert.equal(await el('draft').isDisabled(),true);
  await el('source').selectOption('source');
  await el('destination').selectOption('destination');
  const drafting=p.waitForResponse(r=>r.url().endsWith('/api/v1/relay142')&&r.request().postDataJSON()?.action==='draft');
  await el('draft').click();
  const drafted=await drafting;
  assert(drafted.ok(),'draft failed: '+drafted.status()+' '+await drafted.text());
  await el('task').waitFor();
  const id=await el('id').inputValue();
  assert.match(id,/^[a-f0-9]{32}$/);
  assert.equal(await el('run').isDisabled(),true);
  const why=el('why');
  await el('dry-run').click();
  await why.waitFor();
  assert.match(await why.innerText(),/Hypothetical|仅假设|僅為假設/);
  await el('preview').click();
  await p.waitForFunction(()=>/Only recorded|已保存证据|已儲存證據/.test(document.querySelector('#relay142-why').innerText));
  const confirm=async(id,yes=true)=>{
    const dialogPromise=p.waitForEvent('dialog');const click=el(id).click();
    const dialog=await dialogPromise;
    assert.match(dialog.message(),/Fixture-A.*fixture-source-1.*Fixture-B.*fixture-destination-2/);
    await (yes?dialog.accept():dialog.dismiss());await click;
  };
  await confirm('approve-source',false);
  assert.equal(req.filter(r=>r.body?.action==='source').length,0);
  await confirm('approve-source');await p.waitForFunction(()=>document.querySelector('#relay142-approve-source').disabled);
  await confirm('approve-destination');await p.waitForFunction(()=>document.querySelector('#relay142-approve-destination').disabled);
  assert.equal(await el('run').isDisabled(),true);
  await confirm('api');
  await p.waitForFunction(()=>!document.querySelector('#relay142-run').disabled);
  await el('milestone').fill('new-reviewed-milestone');
  await el('short').fill('0');
  assert.equal(await el('run').isDisabled(),true,'dirty rules block dispatch');
  const zeroSave=p.waitForResponse(r=>r.url().endsWith('/api/v1/relay142')&&r.request().postDataJSON()?.action==='edit-rules');
  await el('edit').click();
  const zero=await zeroSave;assert(zero.ok(), await zero.text());
  assert.equal(zero.request().postDataJSON().rules.conditions.find(x=>x.window==='short').belowBps,0);
  await p.waitForFunction(()=>!document.querySelector('#relay142-enable').disabled);
  await el('short').fill('50');
  await el('milestone').fill('backend-ready');
  await el('edit').click();
  await p.waitForFunction(()=>!document.querySelector('#relay142-approve-source').disabled && !document.querySelector('#relay142-approve-destination').disabled && !document.querySelector('#relay142-api').disabled);
  assert.equal(await el('run').isDisabled(),true,'rule edit revoked all three old decisions');
  for(const key of ['approve-source','approve-destination','api']) {
    await confirm(key);
    await p.waitForFunction(key=>document.getElementById('relay142-'+key).disabled,key);
  }
  await p.waitForFunction(()=>!document.querySelector('#relay142-run').disabled);
  await el('run').click();
  await p.waitForFunction(()=>/completed/.test(document.querySelector('#relay142-state').innerText));
  const receipts=await el('state').innerText();
  assert.match(receipts,/[a-f0-9]{64}/);
  assert.match(receipts,/fixture-source-1[^\n]*(yes|Approved|已确认|已確認)/i);
  assert.match(receipts,/fixture-destination-2[^\n]*(yes|Approved|已确认|已確認)/i);
  assert.equal(req.filter(r=>r.body?.action==='run').length,1);
  await el('preview').click();
  await p.waitForFunction(()=>/at that time, not current quota|不代表当前额度|不是目前配額/.test(document.querySelector('#relay142-why').innerText));
  for(const form of ['text','markdown','json']) {
    await el('format').selectOption(form);
    const response=p.waitForResponse(r=>r.request().method()==='POST'&&r.request().postDataJSON()?.action==='render');
    await el('render').click();assert((await response).ok());
    await p.waitForFunction(f=>{
      const v=document.querySelector('#relay142-output').value;
      return f==='text'?v.startsWith('Goal:'):f==='markdown'?v.startsWith('# OrbitRun manual handoff'):v.startsWith('{');
    },form);
    const output=await el('output').inputValue();assert.match(output,/synthetic frontend/i);
    if(form==='markdown')assert.match(output,/^# OrbitRun manual handoff/);
    if(form==='json')assert.doesNotThrow(()=>JSON.parse(output));
  }
  if(process.env.ORBITRUN_RELAY_SHOTS) {
    const dir=process.env.ORBITRUN_RELAY_SHOTS;
    await el('title').evaluate(x=>x.scrollIntoView({block:'center'}));
    await p.screenshot({path:dir+'/relay142-desktop-plan.png'});
    await el('state').evaluate(x=>x.scrollIntoView({block:'center'}));
    await p.screenshot({path:dir+'/relay142-desktop-completed.png'});
  }
  await p.setViewportSize({width:420,height:860});
  assert(await p.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth+1),'no horizontal overflow in narrow view');
  await p.setViewportSize({width:1220,height:870});
  await p.reload();
  await p.locator('[data-orbit-page=handoff]').click();
  if(!(await el('title').evaluate(x=>x.parentElement.open)))await el('title').click();
  assert.equal(await el('enable').isChecked(),false);
  await el('enable').check();
  await p.waitForFunction(()=>!document.querySelector('#relay142-enable').disabled);
  await el('id').fill(id);
  await el('status').click();
  await p.waitForFunction(()=>/completed/.test(document.querySelector('#relay142-state').innerText));
  // A source trigger can appear after the initial accepted receipt. This
  // requires an explicit one-ID monitor, not a second operator Run click.
  assert.equal(await el('monitor').isChecked(),false);
  await el('source').selectOption('source');
  await el('destination').selectOption('destination');
  await el('short').fill('');
  await el('weekly').fill('');
  await el('milestone').fill('backend-ready-later');
  await el('draft').click();
  await p.waitForFunction(previous=>document.querySelector('#relay142-id').value&&document.querySelector('#relay142-id').value!==previous,id);
  const later=await el('id').inputValue();assert.match(later,/^[a-f0-9]{32}$/);
  for(const key of ['approve-source','approve-destination','api']) {
    await confirm(key);
    await p.waitForFunction(key=>document.getElementById('relay142-'+key).disabled,key);
  }
  await el('monitor').check();
  await p.waitForFunction(()=>!document.querySelector('#relay142-run').disabled);
  const runResponses=[];
  const observe=r=>{
    if(r.request().method()==='POST'&&r.url().endsWith('/api/v1/relay142')&&r.request().postDataJSON()?.action==='run'){
      runResponses.push(r);
    }
  };
  p.on('response',observe);
  await el('run').click();
  await p.waitForFunction(old=>document.querySelector('#relay142-state').innerText.includes(old+' · running'),later);
  await p.waitForFunction(old=>document.querySelector('#relay142-state').innerText.includes(old+' · completed'),later);
  p.off('response',observe);
  // The UI can display completion before Playwright has read the last response body.
  const bodies=await Promise.all(runResponses.map(r=>r.json()));
  const replies=bodies.map(x=>x.view).filter(view=>view?.id===later);
  assert(replies.length>=2,replies);
  assert.equal(replies[0].phase,'running');assert(replies[0].sourceReceipt.accepted&&!replies[0].destinationReceipt);
  assert.equal(replies.at(-1).phase,'completed');
  assert.equal(new Set(replies.map(x=>x.sourceReceipt?.run).filter(Boolean)).size,1);
  assert.equal(new Set(replies.map(x=>x.destinationReceipt?.run).filter(Boolean)).size,1);
  assert(replies.at(-1).sourceReceipt.stopAcknowledged && replies.at(-1).destinationReceipt.accepted);
  assert.equal(req.filter(x=>x.body?.action==='run'&&x.body.id===later).length,replies.length);
  assert.equal(await el('run').isDisabled(),true);
  for(const external of remote) assert.fail('unexpected app external request: '+external);
  assert.deepEqual(errs,[]);
  console.log('PASS: authenticated StartDesktop dashboard, no relay request before opt-in, exact synthetic A/B, honest dry-run vs persisted evidence, separate confirmations, rule edit revocation, one-click checkpoint handoff, three formats and reload; one-click delayed milestone advances the same monitored run without duplicate IDs. All traffic loopback.');
 } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
