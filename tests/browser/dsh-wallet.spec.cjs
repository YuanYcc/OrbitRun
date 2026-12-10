// SPDX-License-Identifier: AGPL-3.0-only
// Real authenticated desktop entry and real agent API with temporary, synthetic wallet files.
// No patched network responses and no external traffic.
const assert=require('node:assert/strict'),fs=require('node:fs/promises');
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
(async()=>{
 const base=process.env.ORBITRUN_TEST_URL, file=process.env.ORBITRUN_DSH_WALLET_FILE;
 const b=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});
 try {
  const ctx=await b.newContext({locale:'zh-CN',viewport:{width:1160,height:800},acceptDownloads:true,serviceWorkers:'block'});
  const p=await ctx.newPage(), out=[],errors=[],mutations=[];
  p.on('request',req=>{if(req.url().endsWith('/dsh-wallet-connection')&&req.method()==='POST')mutations.push(req.postDataJSON())});
  p.on('pageerror',e=>errors.push(e.message));
  await ctx.route('**/*',route=>{const u=new URL(route.request().url()); if(/^https?:$/.test(u.protocol)&&u.origin!==base){out.push(u.origin);return route.abort()}return route.continue()});
  await p.goto(base+'/_orbitrun/desktop/'+process.env.ORBITRUN_DESKTOP_TICKET);
  const card=p.locator('.agent-row').filter({has:p.locator('[data-agent-id="deepseek-harness"]')});
  const snap=(time,balances,bonus=[])=>JSON.stringify({version:1,source:'deepseek-harness-account',observed_at:new Date(time).toISOString(),balances,bonus_balances:bonus});
  async function state(label,detail) {
   await card.waitFor({state:'visible'});
   await card.getByText(label,{exact:true}).first().waitFor({state:'visible'});
   assert.match(await card.innerText(),/不适用/);
   const drawer=card.locator('details');if(!(await drawer.evaluate(e=>e.open)))await drawer.locator('summary').click();
   await drawer.locator('[data-dsh-wallet]').waitFor({state:'visible'});
   if(detail)assert.match(await drawer.innerText(),detail);
  }
  if(['managed','missingcli'].includes(process.env.ORBITRUN_DSH_CASE)){
   await card.waitFor({state:'visible'});const drawer=card.locator('details');
   const open=async()=>{if(!await drawer.evaluate(e=>e.open))await drawer.locator('summary').click()};
   await open();
   const action=a=>card.locator('[data-dsh-action="'+a+'"]');
   const status=card.locator('[data-dsh-status]');
   const expectState=async(s)=>{await card.getByText(s,{exact:false}).first().waitFor({state:'visible'})};
   const mode=process.env.ORBITRUN_DSH_CASE,dir=process.env.ORBITRUN_DSH_FIXTURE_SCOPE;
   if(mode==='missingcli'){
    await expectState('未能确认官方 CLI/Node');assert.equal(await action('connect').count(),0);await action('detect').click();await expectState('未能确认官方 CLI/Node');assert.ok(mutations.every(x=>x.action==='detect'));
   }else{
    const receipt=dir+'/fixture-receipt.json';await expectState('已找到支持的 DSH CLI');
    await action('connect').click();await expectState('其他用户、自定义配置');await action('cancel').click();
    assert.deepEqual(mutations,[]);await assert.rejects(fs.stat(receipt),{code:'ENOENT'});
    await action('connect').click();await action('approve').click();await expectState('当前默认 DSH Web/CLI 账户未登录');
    const first=JSON.parse(await fs.readFile(receipt));assert.equal(first.launches,1);
    assert.match(first.dir,/OrbitRun-DSH-wallet-/);
    await action('disconnect').click();await expectState('已断开，不再查询账户');
    await assert.rejects(fs.stat(first.dir),{code:'ENOENT'});assert.equal(await fs.readFile(dir+'/do-not-remove.json','utf8'),'unrelated');
    await fs.writeFile(dir+'/fixture-signed-in','synthetic only');
    await action('connect').click();await action('approve').click();await expectState('内置余额桥已收到官方账户响应');
    await expectState('CNY 0');await expectState('USD 4.25');
    const second=JSON.parse(await fs.readFile(receipt));assert.equal(second.launches,2);assert.notEqual(first.dir,second.dir);
    await action('disconnect').click();await expectState('已断开，不再查询账户');
    await assert.rejects(fs.stat(second.dir),{code:'ENOENT'});assert.equal(await fs.readFile(dir+'/do-not-remove.json','utf8'),'unrelated');
    assert.deepEqual(mutations.map(x=>x.action),['connect','disconnect','connect','disconnect']);
    assert.equal(await card.locator('a[data-dsh-download], input[type=file], input[type=text]').count(),0);
    console.log('PASS consent cancel → no process; signed-out state; disconnect + cleanup; reconnect fresh own bridge → zero / bonus; disconnect. No manual files or external requests.');
   }
  } else if(process.env.ORBITRUN_DSH_CASE==='off') {
   await state('钱包未连接');
   assert.equal(await card.locator('[data-dsh-download]').count(),0,'ordinary users should not need a separate ZIP');
   assert.doesNotMatch(await card.innerText(),/暂无额度样本/);
  }else {
   assert.ok(file?.endsWith('wallet.json'));
   await state('等待钱包快照文件',/同一个快照文件/);
   const set=async(v)=>{await fs.writeFile(file,v,{mode:0o600});await p.reload()};
   await set(snap(Date.now(),[{currency:'CNY',balance:'0'}],[{currency:'USD',balance:'2.50'}]));
   await state('CNY 0',/USD 2\.50/);
   assert.match(await card.innerText(),/CNY 0/);assert.match(await card.innerText(),/已收到钱包快照/);
   assert.match(await card.innerText(),/暂无已核实的 API 余额|未.*API.*余额|无.*API.*余额/);
   await set(snap(Date.now()-360001,[{currency:'CNY',balance:'999'}]));
   await state('钱包快照已过期',/CNY 999/);
   assert.equal(await card.locator(':scope > div > b').allTextContents().then(v=>v.includes('CNY 999')),false);
   await set(snap(Date.now(),[]));await state('账户未返回金额（不等于 0）');
   await set('{"secret":"DO-NOT-RENDER"}');await state('钱包文件无效（需本机的标准余额快照）');
   assert.doesNotMatch(await card.innerText(),/DO-NOT-RENDER/);
   await fs.unlink(file);await p.reload();await state('等待钱包快照文件');
  }
  assert.deepEqual(out,[]);assert.deepEqual(errors,[]);
  console.log('PASS actual desktop → Agent → DSH row → details:',process.env.ORBITRUN_DSH_CASE,'(loopback only, synthetic)');
 } finally {await b.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
