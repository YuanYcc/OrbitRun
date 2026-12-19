// SPDX-License-Identifier: AGPL-3.0-only
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assert=require('node:assert/strict');
(async()=>{
 const base=process.env.ORBITRUN_TEST_URL,ticket=process.env.ORBITRUN_DESKTOP_TICKET;
 const b=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_BIN,args:['--no-sandbox']});
 try{
  const p=await b.newPage({locale:'zh-CN',viewport:{width:1080,height:920}});
  p.setDefaultTimeout(8000);
  const el=k=>p.locator('#r142p-'+k), root=p.locator('#relay142-provider-plans');
  const errors=[],requests=[],external=[];
  p.on('pageerror',e=>errors.push(e.message));
  p.on('request',r=>{
    if(new URL(r.url()).origin!==base&&!r.url().startsWith('data:'))external.push(r.url());
    if(r.url()===base+'/api/v1/relay142')requests.push({verb:r.method(),body:r.postDataJSON()});
  });
  await p.goto(base+'/_orbitrun/desktop/'+ticket);
  await p.locator('[data-orbit-page=handoff]').click();
  assert.equal(await el('draft').isVisible(),false);
  await el('title').click();
  assert.equal(requests.length,0,'opening provider plans must be passive');
  assert.equal(await el('from-platform').inputValue(),'');
  assert.equal(await el('to-model').inputValue(),'');
  assert.equal(await el('from-cap').inputValue(),'');
  assert.match(await root.innerText(),/没有受支持的真实服务商适配器/);
  await el('draft').click();
  await el('message').filter({hasText:/请检查/}).waitFor();
  assert.equal(requests.length,0);
  const expire=new Date(Date.now()+3600000);expire.setMinutes(expire.getMinutes()-expire.getTimezoneOffset());
  for(const [field,value] of Object.entries({'from-platform':'Codex','from-account':'work-a','from-model':'source-model-1',
    'to-platform':'Anthropic','to-account':'work-b','to-model':'target-model-2','from-cap':'0','to-cap':'0.125',
    'workspace':'approved-tree','expiry':expire.toISOString().slice(0,16),'goal':'Owner reviewed product QA.',
    'steps':'a | verify backend\nb | review UI output','milestone':'approved-backend','short':'50','weekly':'0'}))
      await el(field).fill(value);
  await el('stopped').check();await el('draft').click();
  await el('saved').waitFor();
  assert.match(await el('view').innerText(),/Codex \/ work-a \/ source-model-1 → Anthropic \/ work-b \/ target-model-2/);
  assert.match(await el('view').innerText(),/\$0\.125/);
  const id=await el('id').inputValue();assert.match(id,/^[a-f0-9]{32}$/);
  assert.deepEqual(requests[0].body.spec.rules.conditions.map(r=>r.kind),['quota-crossing','quota-crossing','milestone','source-stopped']);
  assert.equal(requests[0].body.spec.mode,'provider');
  assert.equal(requests[0].body.spec.sourceLimitMicros,0);
  assert.equal(requests[0].body.spec.rules.conditions[1].belowBps,0);
  assert.equal(requests[0].body.spec.destinationLimitMicros,125000);
  assert.equal(await root.getByRole('button',{name:/启动|授权执行|Run once|Arm/}).count(),0);
  await el('preview').click();
  await el('actual').filter({hasText:/unknown_blocks_execution/}).waitFor();
  assert.match(await el('actual').innerText(),/仅实际可用证据/);
  await root.getByText('试算假设证据',{exact:true}).click();
  await el('dry-state').selectOption('stopped');
  for(const [field,value] of Object.entries({'dry-milestone':'approved-backend','short-prev':'60','short-now':'50','weekly-prev':'40','weekly-now':'0'}))
    await el(field).fill(value);
  await el('dry').click();
  await el('hypothetical').filter({hasText:/trigger_matched_not_permission/}).waitFor();
  assert.match(await el('hypothetical').innerText(),/仅假设，不是授权/);
  await el('match').selectOption('any');await el('milestone').fill('revised-backend');await el('edit').click();
  await el('message').filter({hasText:/旧授权全部作废/}).waitFor();
  await p.reload();await p.locator('[data-orbit-page=handoff]').click();
  if(!await el('status').isVisible())await el('title').click();
  await el('id').fill(id);await el('status').click();await el('saved').waitFor();
  assert.equal(await el('milestone').inputValue(),'revised-backend');
  assert.equal(await el('match').inputValue(),'any');
  assert.equal(await el('weekly').inputValue(),'0');
  assert.equal(await el('to-model').inputValue(),'target-model-2');
  assert.deepEqual(requests.map(r=>[r.verb,r.body?.action]),[['POST','draft'],['POST','preview'],['POST','dry-run'],['POST','edit-rules'],['POST','status']]);
  for (const [lang,title] of [['ja','プロバイダー引き継ぎ計画'],['ko','공급자 인계 계획']]){
    await p.evaluate((tag)=>{document.documentElement.lang=tag;window.dispatchEvent(new CustomEvent('orbitrun:language'));},lang);
    assert.equal(await el('title').innerText(),title);
  }
  await p.evaluate(()=>{document.documentElement.lang='zh-CN';window.dispatchEvent(new CustomEvent('orbitrun:language'));});
  if (process.env.ORBITRUN_RELAY_PLAN_EVIDENCE)
    await root.screenshot({path:process.env.ORBITRUN_RELAY_PLAN_EVIDENCE+'/provider-planner-desktop-chromium.png'});
  assert.deepEqual(errors,[]);assert.deepEqual(external,[]);
  await p.setViewportSize({width:390,height:800});
  assert.ok(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
  // Follow the actual queue's affordance: it reads a saved choice and
  // prepares a local draft form, without a relay POST or inherited authorization.
  await p.goto(base+'/dispatch');
  await p.locator('input[name=account]').fill('link-demo-account');
  await p.locator('input[name=model]').fill('link-model-9');
  await p.locator('input[name=workspace]').fill('link-demo-workspace');
  await p.locator('textarea[name=text]').fill('An isolated queue draft for link verification.');
  await p.locator('#create').click();
  const link=p.locator('#draftRelayForTask');
  await link.waitFor();
  const taskID=(new URL(await link.getAttribute('href'),base)).searchParams.get('relay_source_task');
  assert.match(taskID,/^[a-f0-9]{32}$/);
  await link.click();
  await el('goal').waitFor({state:'visible'});
  await p.waitForFunction(()=>document.querySelector('#r142p-from-model').value==='link-model-9');
  assert.equal(await el('origin-task').inputValue(),taskID);
  assert.equal(await el('workspace').inputValue(),'link-demo-workspace');
  assert.equal(await el('from-account').inputValue(),'link-demo-account');
  assert.equal(await el('goal').inputValue(),'');
  assert.equal(requests.length,5,'queue link must not issue an automatic relay action');
  assert.equal(await el('b3-check').isVisible(),false,'no receipt action before a saved Codex→DSH plan');
  for(const [field,value] of Object.entries({'from-platform':'codex','to-platform':'deepseek-harness',
    'to-account':'dsh-test-label','to-model':'deepseek-v4','from-cap':'0','to-cap':'0',
    'expiry':expire.toISOString().slice(0,16),'goal':'Review original B receipt only.',
    'steps':'receipt | check the original record'})) await el(field).fill(value);
  await el('draft').click();
  await el('b3-check').waitFor();
  assert.equal(requests.length,6,'saving a plan must not read or send a receipt');
  const b3id=await el('id').inputValue();
  await el('b3-check').click();
  await el('b3-result').filter({hasText:/independent_endpoint_reviews_missing/}).waitFor();
  assert.match(await el('b3-result').innerText(),/未核对到有效的 DSH 原始接收/);
  assert.deepEqual(requests.at(-1),{verb:'POST',body:{action:'b-receipt-check',id:b3id}});
  assert.equal(requests.length,7);
  await el('id').fill('');
  assert.equal(await el('b3-result').isVisible(),false,'original receipt must not follow the changed ID');
  assert.deepEqual(errors,[]);assert.deepEqual(external,[]);
  console.log('PASS real-provider authoring through StartDesktop, local non-execution requests including original B receipt without sending; scope/caps, actual unknown, hypothetical crossing, durable edit/reload, no network provider contact.');
 }finally{await b.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
