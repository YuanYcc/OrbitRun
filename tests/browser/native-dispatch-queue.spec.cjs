// SPDX-License-Identifier: AGPL-3.0-only
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright'),{readFileSync,mkdirSync}=require('node:fs'),assert=require('node:assert/strict');
(async()=>{
 const base=process.env.ORBITRUN_TEST_URL,meta=JSON.parse(readFileSync(0,'utf8'));
 const b=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});
 try {
  const c=await b.newContext({locale:'zh-CN',viewport:{width:960,height:780}});await c.addCookies([{name:meta.name,value:meta.value,url:base}]);
  const p=await c.newPage();const writes=[],errors=[];
  p.on('request',r=>{if(r.method()==='POST')writes.push(r.postDataJSON().action)});p.on('pageerror',e=>errors.push(e.message));
  await p.goto(base+'/dispatch');await p.locator('#queueHeading').filter({hasText:'本地任务队列'}).click();await p.locator('#tasks').selectOption(meta.third);
  const save=p.locator('#queueSave');await p.waitForFunction(()=>!document.getElementById('queueSave').disabled);
  await p.locator('#queuePriority').fill('80');await p.locator('#queueDeps').selectOption(meta.parent);await save.click();
  await p.locator('#queueNotice').filter({hasText:'计划已保存在本机'}).waitFor();
  await p.locator('#queueState').filter({hasText:'等待依赖任务通过验收'}).waitFor();
  assert((await p.locator('#queueState').innerText()).includes(meta.parent.slice(0,8)));
  await p.locator('#queueBind').click();await p.locator('#queueNotice').filter({hasText:'queue_workspace_not_bound'}).waitFor();
  assert(await p.locator('#run').isDisabled());await p.reload();
  await p.locator('#tasks').selectOption(meta.third);await p.locator('#queueHeading').click();await p.locator('#queueState').filter({hasText:'等待依赖任务通过验收'}).waitFor();
  assert.equal(await p.locator('#queuePriority').inputValue(),'80');assert(await save.isDisabled());assert(await p.locator('#run').isDisabled());
  await p.setViewportSize({width:390,height:740});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  const out=process.env.ORBITRUN_QUEUE_SHOTS;if(out){mkdirSync(out,{recursive:true});await p.locator('#queuePanel').screenshot({path:out+'/local-plan-zh.png'})}
  assert.deepEqual(writes,['queue-plan','queue-bind']);assert.deepEqual(errors,[]);
  for(const [locale,label] of [['en-US','Plan a local queue'],['ja-JP','ローカルのタスク計画'],['zh-TW','本機任務佇列']]){const cx=await b.newContext({locale});await cx.addCookies([{name:meta.name,value:meta.value,url:base}]);const pg=await cx.newPage();await pg.goto(base+'/dispatch');await pg.locator('#queueHeading').filter({hasText:label}).waitFor();await cx.close()}
  console.log('PASS visible local queue: select saved draft, set priority and prerequisite, persist/reload, unavailable workspace refused, provider Run disabled, no other POST, 390px; EN / 简中 / 繁中 / 日本語 panel labels through actual locale negotiation.');
 }finally{await b.close()}
})().catch(e=>{console.error(e);process.exit(1)});
