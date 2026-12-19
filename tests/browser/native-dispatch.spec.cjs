// SPDX-License-Identifier: AGPL-3.0-only
// Real local application HTTP endpoints; fixture CLI/account/quotas only.
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const {createHash}=require('node:crypto'),{readFileSync,mkdirSync}=require('node:fs'),assert=require('node:assert/strict');
(async()=>{
  const base=process.env.ORBITRUN_TEST_URL,pw=JSON.parse(readFileSync(0,'utf8'));
  const browser=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});
  try {
    const context=await browser.newContext({locale:'zh-CN',viewport:{width:1080,height:840}});
    await context.addCookies([{name:pw.name,value:pw.value,url:base}]);
    const page=await context.newPage();const errors=[],reads=[];page.on('request',req=>{if(req.method()==='POST'&&req.url().endsWith('/api/v1/dispatch')){const body=req.postDataJSON();if(body.action==='observe-codex')reads.push(body)}});page.on('pageerror',e=>errors.push(e.message));
    await page.goto(base+'/#queue');const link=page.locator('#native-dispatch-link');await link.waitFor();await link.click();
    const f=page.locator('#draft'),sel=page.locator('#tasks'),info=page.locator('#detail'),status=page.locator('#notice');
    await page.locator('#title').filter({hasText:'任务调度台'}).waitFor();
    await page.waitForFunction(()=>document.querySelector('#tasks').options.length>0&&document.querySelector('#detail h3'));
    await f.locator('[name=account]').fill('local-a');await f.locator('[name=model]').fill('gpt-fixture-1');
    await f.locator('[name=workspace]').fill('approved-tree');await f.locator('[name=text]').fill('safe local fixture');
    await f.locator('[name=platform]').selectOption('codex');await f.locator('[name=digest]').fill(createHash('sha256').update('fixture result').digest('hex'));
    // The official observation endpoint must never run on navigation, draft input or expansion.
    const probe=page.locator('#probe');await page.locator('#probeCaption').click();assert.equal(reads.length,0);
    await probe.click();await page.locator('#probeOutput').filter({hasText:'probe_requires_pinned_cli_and_dedicated_profile'}).waitFor();
    assert.deepEqual(reads,[{action:'observe-codex',choice:{platform:'codex',model:'gpt-fixture-1'},reviewed:true}]);await page.locator('#probeCaption').click();
    await page.locator('#create').click();await status.filter({hasText:'草稿已保存'}).waitFor();
    await page.waitForFunction(()=>document.querySelector('#detail')?.innerText.includes('待处理')&&document.querySelector('#ack')&&!document.querySelector('#create').disabled);
    const first=await sel.inputValue();assert(first.length===32);
    assert(await page.locator('#run').isDisabled());await page.locator('#ack').check();await page.locator('#run').click();
    await info.filter({hasText:'该轮已结束'}).waitFor();assert(!(await info.innerText()).includes('已完成'));
    await page.locator('#checkpoint').click();await info.filter({hasText:'已暂停'}).waitFor();
    await f.locator('[name=platform]').selectOption('claude-code');await f.locator('[name=account]').fill('local-b');
    await f.locator('[name=model]').fill('claude-fixture-1');await f.locator('[name=text]').fill('reviewed synthetic continuation');
    await page.locator('#ack').check();await page.locator('#resume').click();
    await info.filter({hasText:'claude-code / claude-fixture-1'}).waitFor();assert((await info.innerText()).includes('该轮已结束'));
    await page.locator('#verify').click();await info.filter({hasText:'已完成'}).waitFor();
    const shots=process.env.ORBITRUN_DISPATCH_SHOTS;if(shots){mkdirSync(shots,{recursive:true});await page.screenshot({path:shots+'/verified-workbench.png'})}
    await page.reload();await page.waitForFunction(id=>document.querySelector('#tasks')?.value===id&&document.querySelector('#detail')?.innerText.includes('已完成'),first);
    assert.equal(reads.length,1);assert.equal(await f.locator('[name=text]').inputValue(),'');assert.deepEqual(errors,[]);
    await page.setViewportSize({width:390,height:700});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth));
    console.log('PASS Chinese desktop web UI via production routes: queue link, explicit metadata read (not on load; no task/account/workspace in payload), secure local draft, explicit run, checkpoint, separate reviewed handoff, exact-response acceptance, refresh restores state without prompt, mobile width. Synthetic providers only.');
  }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
