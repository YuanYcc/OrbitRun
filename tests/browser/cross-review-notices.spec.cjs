// SPDX-License-Identifier: AGPL-3.0-only
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright'),fs=require('node:fs'),assert=require('node:assert/strict');
(async()=>{
 const base=process.env.ORBITRUN_TEST_URL,m=JSON.parse(fs.readFileSync(0,'utf8')),agree=m.allAgree==='true';
 const browser=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});try{
  const c=await browser.newContext({locale:'zh-CN',viewport:{width:790,height:760}});await c.addCookies([{name:m.name,value:m.value,url:base}]);
  const p=await c.newPage(),actions=[],external=[],errors=[];p.on('pageerror',e=>errors.push(e.message));p.on('request',r=>{if(!r.url().startsWith(base+'/'))external.push(r.url());if(r.method()==='POST')actions.push(r.url().endsWith('cross-review')?r.postDataJSON().Action:'other')});
  await p.goto(base+'/dispatch');await p.click('#crossReviewWorkbench');await p.selectOption('#source',m.source);await p.fill('#base',m.base);await p.fill('#head',m.head);await p.fill('#files','math.txt');await p.fill('#reviewers','codex/ra/fixture-2\ngemini/rb/fixture-3');
  await p.click('#preview');await p.locator('#diff').filter({hasText:'value = 2'}).waitFor();await p.check('#reviewed');await p.click('#save');await p.locator('#status').filter({hasText:'等待审查'}).waitFor();const id=await p.inputValue('#cases');assert.match(id,/^[a-f0-9]{32}$/);
  const inbox=async()=>{const response=await c.request.get(base+'/api/v1/dispatch-notices');assert.equal(response.status(),200);const raw=await response.text();for(const x of ['fixture-2','fixture-3','math.txt','hidden.txt','Add a boundary','value =','fixture report'])assert(!raw.includes(x));return JSON.parse(raw).inbox.items.filter(i=>i.caseId===id)};
  assert.deepEqual(await inbox(),[]);await p.click('#caseDiff');await p.locator('#casePreview').filter({hasText:'value = 2'}).waitFor();await p.check('#permission');await p.click('#confirm');await p.locator('#status').filter({hasText:'已通过'}).waitFor();assert.deepEqual(await inbox(),[]);
  await p.selectOption('#roles','gemini/rb/fixture-3');await p.check('#permission');await p.click('#confirm');await p.locator('#status').filter({hasText:'需要原运行证据'}).waitFor();let records=await inbox();assert.equal(records.length,1);assert.equal(records[0].kind,'original-receipt-needed');
  const nav=async()=>{await p.goto(base+'/dispatch');await p.click('#dispatchNoticesLink');await p.locator('#items a[href$="'+id+'"]').first().waitFor()};
  await nav();const link=p.locator('#items a[href$="'+id+'"]').first();assert.equal(await link.getAttribute('href'),'/cross-review?case='+id);await link.click();await p.locator('#status').filter({hasText:'需要原运行证据'}).waitFor();assert.equal(await p.inputValue('#cases'),id);assert.equal(await p.isChecked('#permission'),false);assert(await p.isDisabled('#confirm'));
  await p.goto(base+'/cross-review?case='+id+'&reviewed=true&action=confirm&role=fixture-3');await p.locator('#status').filter({hasText:'需要原运行证据'}).waitFor();assert.equal(await p.isChecked('#permission'),false);assert.deepEqual(actions,['preview','create','preview','confirm','confirm']);
  await p.selectOption('#roles','gemini/rb/fixture-3');await p.click('#receipt');await p.locator('#status').filter({hasText:agree?'全部通过，待人工决定':'转人工决定'}).waitFor();
  await nav();const active=p.locator('#items li').filter({hasText:agree?'是否合并仍由人决定':'交叉审查需要人工决定'});await active.waitFor();assert(!((await active.innerText()).includes('任务已通过验证')));const before=await inbox();assert.equal(before.length,2);assert.equal(before.find(i=>i.kind==='original-receipt-needed').resolved,true);const event=before.find(i=>!i.resolved);assert.equal(event.kind,agree?'review-merge-decision':'review-escalated');assert.equal(event.occurrences,1);await p.reload();await active.waitFor();assert.deepEqual(await inbox(),before);
  await p.setViewportSize({width:390,height:780});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  const dir=process.env.ORBITRUN_REVIEW_SHOTS;if(dir){fs.mkdirSync(dir,{recursive:true});await active.screenshot({path:dir+'/notice-review-'+(agree?'decision':'escalated')+'-zh.png'})}
  await active.locator('a').click();await p.locator('#status').filter({hasText:agree?'全部通过，待人工决定':'转人工决定'}).waitFor();assert.equal(await p.inputValue('#cases'),id);assert(await p.isDisabled('#confirm'));
  // Hide the active case from the recent-index fixture only; the requested case
  // itself must still come from the original authenticated GET by id.
  const indexURL=base+'/api/v1/cross-review';await p.route(indexURL,route=>route.fulfill({status:200,contentType:'application/json',body:'[]'}));
  await p.goto(base+'/cross-review?case='+id);await p.locator('#status').filter({hasText:agree?'全部通过，待人工决定':'转人工决定'}).waitFor();assert.equal(await p.inputValue('#cases'),id);await p.unroute(indexURL);
  await p.goto(base+'/cross-review?case='+'0'.repeat(32));await p.locator('#message').filter({hasText:'not_found'}).waitFor();assert.equal(await p.inputValue('#cases'),'');assert(await p.isDisabled('#confirm'));
  assert.deepEqual(actions,['preview','create','preview','confirm','confirm','reconcile']);assert.deepEqual(external,[]);assert.deepEqual(errors,[]);
  console.log('PASS: authenticated real routes, two explicitly authorized synthetic reviewers, original unknown receipt -> '+(agree?'unanimous, still needs a human merge decision':'disagreement escalated')+', one matching case notice, exact GET-only link, no inherited authorization/retries/private evidence/remote requests; persisted, 390px.');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
