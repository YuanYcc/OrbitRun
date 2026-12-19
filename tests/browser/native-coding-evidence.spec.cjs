// SPDX-License-Identifier: AGPL-3.0-only
// Real loopback desktop page and SQLite state, seeded synthetic evidence.
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
(async()=>{
 const base=process.env.ORBITRUN_TEST_URL,[draft,tracking,completed,interrupted,incomplete,notSubmitted,unacknowledged,swapLeft,swapRight,wrongTurn,transplant]=process.env.ORBITRUN_CODING_FIXTURE_IDS.split(',');
 const [completedReceipt,interruptedReceipt]=process.env.ORBITRUN_CODING_FIXTURE_TERMINALS.split(',');
 const browser=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});
 const output=process.env.ORBITRUN_CODING_FIXTURE_SCREENSHOTS;
 try{
  const ctx=await browser.newContext({locale:'zh-CN',viewport:{width:1120,height:900},serviceWorkers:'block'});
  const p=await ctx.newPage(),errors=[],external=[],posts=[];
  p.on('pageerror',e=>errors.push(e.message));
  await ctx.route('**/*',route=>{
   const req=route.request(),u=new URL(req.url());
   if(/^https?:$/.test(u.protocol)&&u.origin!==base){external.push(u.origin);return route.abort()}
   if(req.method()==='POST'){
    const payload=req.postDataJSON();posts.push({path:u.pathname,payload});
    if(u.pathname==='/api/v1/dispatch'&&payload?.action==='codex-coding-read-owned')return route.continue();
    return route.abort();
   }
   return route.continue();
  });
  p.setDefaultTimeout(7000);
  await p.goto(base+'/_orbitrun/desktop/'+process.env.ORBITRUN_DESKTOP_TICKET);
  await p.goto(base+'/dispatch?task='+draft);
  const detail=p.locator('#detail'),record=p.locator('#nativeCodingEvidence'),drop=p.locator('#tasks');
  const select=async(id,expected)=>{await drop.selectOption(id);await detail.getByText(expected).waitFor()};
  const taskAPI=async id=>{
   const got=await ctx.request.get(base+'/api/v1/dispatch?id='+id);
   assert.equal(got.status(),200);
   return (await got.json()).task;
  };
  await detail.getByText('此版本不提供发起原生编码轮次。普通执行入口仅限只读。').waitFor();
  assert.equal(await record.count(),0);
  assert.equal(await p.locator('#run').textContent(),'只读执行一次');
  assert.equal(await p.locator('#run').isEnabled(),false);
  assert.equal(await p.getByRole('button',{name:/开始.*编码|启动.*编码|请求停止|查询原轮/}).count(),0);

  await select(tracking,'已请求停止，尚未确认已停止');
  assert.equal(await p.locator('#reconcile').isVisible(),false);
  const openDetails=async()=>record.getByText('会话与证据详情',{exact:true}).click();
  await openDetails();
  assert.match(await record.innerText(),/轮次已收到回执，终态尚未确认/);
  assert.match(await record.innerText(),/原生会话：fixture-session-b/);
  assert.match(await record.innerText(),/原生线程：fixture-thread-b/);
  assert.match(await record.innerText(),/原生轮次：fixture-turn-b/);
  assert.doesNotMatch(await record.innerText(),/原生轮次结果|终态证据 SHA-256|验收通过/);
  assert.equal(await p.locator('#reconcile').isEnabled(),false);
  if(output)await p.screenshot({path:path.join(output,'coding-evidence-synthetic-pending-stop.png'),fullPage:true});
  const localRefresh=p.waitForResponse(r=>r.request().method()==='GET'&&new URL(r.url()).pathname==='/api/v1/dispatch'&&new URL(r.url()).searchParams.get('id')===tracking);
  await record.getByRole('button',{name:'刷新本机记录'}).click();
  assert.equal((await localRefresh).status(),200);
  assert.deepEqual(posts,[]); // Selecting, and ordinary refresh, never submit.
  const recovery=p.waitForResponse(r=>r.request().method()==='POST'&&new URL(r.url()).pathname==='/api/v1/dispatch');
  const check=record.getByRole('button',{name:'只读核对原轮次'});
  await check.dblclick();
  const refused=await recovery;
  assert.equal(refused.status(),409);
  assert.equal((await refused.json()).error,'verified_native_coding_authority_unavailable');
  assert.equal(await check.isEnabled(),false);
  assert.deepEqual(posts,[{path:'/api/v1/dispatch',payload:{action:'codex-coding-read-owned',id:tracking,nativeRun:'b'.repeat(32),reviewed:true}}]);

  await select(completed,'原生轮次已结束，代码和测试尚未验收');
  await openDetails();
  assert.match(await record.innerText(),/终态证据来源：原生轮次结束通知/);
  assert.match(await record.innerText(),new RegExp('终态证据 SHA-256：'+completedReceipt));
  assert.equal((await taskAPI(completed)).nativeCoding.terminalIdentityVerified,true);
  assert.equal(await p.locator('#checkpoint').isEnabled(),false);
  if(output)await p.screenshot({path:path.join(output,'coding-evidence-synthetic-terminal.png'),fullPage:true});

  await p.setViewportSize({width:390,height:844});
  await select(interrupted,'该轮已中断，可能有残留改动');
  await openDetails();
  assert.match(await record.innerText(),/原线程只读复核/);
  assert.match(await record.innerText(),new RegExp('终态证据 SHA-256：'+interruptedReceipt));
  assert.equal((await taskAPI(interrupted)).nativeCoding.terminalIdentityVerified,true);
  assert.doesNotMatch(await record.innerText(),/尚未确认已停止/);
  assert.equal(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
  if(output)await p.screenshot({path:path.join(output,'coding-evidence-synthetic-interrupted-390px.png'),fullPage:true});

  const listBody=await ctx.request.get(base+'/api/v1/dispatch');
  assert.equal(listBody.status(),200);
  const taskList=await listBody.json();
  for(const id of [incomplete,swapLeft,swapRight,wrongTurn,transplant]){
   await select(id,'已记录阶段：尚未确认');
   const got=await taskAPI(id);
   assert.equal(got.phase,'verifying'); // Old rendering would claim the turn was over.
   assert.equal(got.nativeCoding.stage,'unknown');
   assert.notEqual(got.nativeCoding.terminalIdentityVerified,true);
   for(const k of ['nativeTerminal','nativeThread','nativeTurn','nativeSession','terminalSource','evidence']) assert.equal(got.nativeCoding[k],undefined);
   assert.equal(taskList.find(task=>task.id===id).nativeCoding.stage,'unknown');
   const option=drop.locator('option[value="'+id+'"]');
   assert.match(await option.innerText(),/待核实，请勿重跑/);
   assert.doesNotMatch(await option.innerText(),/已结束|已完成/);
   assert.match(await detail.innerText(),/待核实，请勿重跑/);
   assert.doesNotMatch(await detail.innerText(),/已结束|已完成|终态证据 SHA-256|原生线程：|原生轮次：|原生会话：/);
   for(const button of ['run','resume','reconcile','checkpoint']) assert.equal(await p.locator('#'+button).isEnabled(),false);
   assert.equal(await p.getByRole('button',{name:/开始.*编码|启动.*编码|请求停止|查询原轮/}).count(),0);
  }
  if(output) await p.screenshot({path:path.join(output,'coding-evidence-synthetic-transplanted-unknown.png'),fullPage:true});
  await select(unacknowledged,'已记录提交边界，供应商回执未确认');
  await openDetails();
  assert.doesNotMatch(await record.innerText(),/原生轮次：|原生轮次结果/);
  await select(notSubmitted,'未提交模型轮次');
  assert.doesNotMatch(await record.innerText(),/原生轮次：|收到回执|原生轮次结果/);
  assert.equal(await p.getByRole('button',{name:/开始.*编码|启动.*编码|请求停止|查询原轮/}).count(),0);
  assert.doesNotMatch(await detail.innerText(),/SYNTHETIC_ONLY_DO_NOT_DISPLAY|marker-fixture|scope-fixture|binding-fixture/);
  assert.deepEqual(errors,[]);assert.deepEqual(external,[]);assert.equal(posts.length,1);
  console.log('PASS desktop ticket -> real SQLite synthetic native evidence in zh-CN, split acknowledgement/stop/terminal/test verification, swapped receipts, wrong turn and transplanted row with wrong ACK stay unknown in detail and list, refresh GET only, one explicit same-run POST refused by stock host, 390px no overflow. No provider calls.');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
