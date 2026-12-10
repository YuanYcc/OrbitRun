// SPDX-License-Identifier: AGPL-3.0-only
// Production desktop ticket -> actual dashboard -> real API. No mock responses.
const assert=require('node:assert/strict'),fs=require('node:fs/promises');
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
(async()=>{
 const base=process.env.ORBITRUN_TEST_URL, shim=process.env.ORBITRUN_FIXTURE_SHIM;
 const b=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});
 try{
  const ctx=await b.newContext({locale:'zh-CN',serviceWorkers:'block'});
  const p=await ctx.newPage(), external=[], errors=[];p.on('pageerror',e=>errors.push(e.message));
  await ctx.route('**/*',route=>{
   const u=new URL(route.request().url());
   if(/^https?:$/.test(u.protocol)&&u.origin!==base){external.push(u.origin);return route.abort()}return route.continue()
  });
  await p.goto(base+'/_orbitrun/desktop/'+process.env.ORBITRUN_DESKTOP_TICKET);
  const ids=['antigravity','claude-code','codex','copilot','cursor','deepseek-harness','gemini','grok','kimi','minimax'].sort();
  const card=p.locator('.agent-row').filter({has:p.locator('[data-agent-id="codex"]')});
  p.setDefaultTimeout(6500);
  for (const installed of [true,false]){
   if(!installed){await fs.unlink(shim);await p.reload()}
   const res=await ctx.request.get(base+'/api/v1/agents');assert.equal(res.status(),200);
   const body=await res.json();assert.deepEqual(body.agents.map(r=>r.id).sort(),ids);
   const row=body.agents.find(r=>r.id==='codex');assert.equal(row.installation.detected,installed);
   await card.getByText(installed?'已检测到 CLI':'未检测到 CLI',{exact:true}).waitFor().catch(async e=>{throw Error('card='+await card.textContent()+' page='+p.url().replace(/desktop\/.*/,'desktop/fixture')+' errors='+errors+'; '+e.message)});
   assert.deepEqual((await p.locator('.agent-row [data-agent-id]').evaluateAll(nodes=>nodes.map(n=>n.dataset.agentId))).sort(),ids);
   await card.getByText('账户未验证',{exact:true}).waitFor();
   if(installed)await card.getByText('暂无额度样本',{exact:true}).waitFor();
   assert.equal(row.installation.source,installed?'path':undefined);assert.equal(row.account_status,'unverified');
   assert.equal(row.status,installed?'no_sample':'not_detected');assert.equal(row.samples,0);
   for(const k of ['remaining_percent','resets_at','account_wallet','api_wallet'])assert.equal(row[k],undefined);
   assert.doesNotMatch(await card.innerText(),/在线|\d+\s*%/);
  }
  assert.deepEqual(external,[]);assert.deepEqual(errors,[]);
  console.log('PASS desktop ticket -> Chinese Codex card: fresh private profile, CLI found through custom PATH; remove CLI then refresh -> not found. Both unverified, no quota. All 10 cards retained; loopback only.');
 }finally{await b.close()}
})().catch(e=>{console.error(e);process.exit(1)});
