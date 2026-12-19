// SPDX-License-Identifier: AGPL-3.0-only
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const base=process.env.ORBITRUN_TEST_URL,mode=process.env.ORBITRUN_CLAUDE_FIXTURE;
const out=process.env.ORBITRUN_SCREENSHOTS;
async function main(){
 if(out)fs.mkdirSync(out,{recursive:true});
 const browser=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,args:['--no-sandbox']});
 try{
  const page=await browser.newPage({locale:'zh-CN',viewport:{width:1160,height:820},permissions:['clipboard-read','clipboard-write']});
  page.setDefaultTimeout(12000);
  const e=q=>page.locator(q),errors=[];
  let external=0,send=0;
  page.on('pageerror',r=>errors.push(r.message));
  await page.route('**/*',r=>{
   const u=r.request().url();
   if(!u.startsWith(base+'/')){external++;return r.abort();}
   if(u.endsWith('/api/v1/handoff/transfer')){send++;return r.abort();}
   return r.continue();
  });
  const shot=n=>out?page.screenshot({path:path.join(out,n+'.png')}):Promise.resolve();
  const exists=await page.request.get(base+'/api/v1/ui-claude-manual',{maxRedirects:0});
  assert.ok([302,401,403].includes(exists.status()),'unauthenticated endpoint');
  await page.goto(base+'/_orbitrun/desktop/'+process.env.ORBITRUN_DESKTOP_TICKET);
  await e('.workspace-nav').waitFor();
  const card=e('#claude-manual'),target=e('#handoff-target'),ack=e('#claude-manual-ack'),open=e('#claude-manual-enable'),hide=e('#claude-manual-suppress'),state=e('#claude-manual-state');
  const data=async()=>{const r=await page.request.get(base+'/api/v1/ui-claude-manual');assert.ok(r.ok());return r.json()};
  const waitFor=enabled=>page.waitForFunction(on=>window.orbitClaudeManualAllowed?.()===on,enabled);
  const suppressed=on=>page.waitForFunction(v=>document.getElementById('claude-manual-suppress').checked===v&&!document.getElementById('claude-manual-suppress').disabled,on);
  const choose=async value=>{await target.selectOption(value);};
  const prepareClaude=async()=>{
   await e('#handoff-target-model').fill('claude-sonnet-4-5');
   await e('#handoff-package').click();
   await page.waitForFunction(()=>!document.getElementById('handoff-copy').disabled);
  };
  assert.equal(await card.isVisible(),false,'not a startup prompt');
  assert.equal(await card.getAttribute('open'),null);
  await e('[data-orbit-page=handoff]').click();
  await e('#handoff-goal').fill('A test note for local copying.');
  await choose('Gemini');
  assert.equal(await card.getAttribute('open'),null);
  assert.equal(await e('#handoff-copy').isEnabled(),true);
  if(mode==='initial'){
   const initial=await data();assert.equal(initial.enabled,false);assert.equal(initial.suppressTip,false);
   await choose('Claude Code');
   assert.notEqual(await card.getAttribute('open'),null);
   assert.equal(await e('#handoff-copy').isEnabled(),false);
   assert.equal(await e('#handoff-download').isEnabled(),false);
   assert.equal(await open.isEnabled(),false);
   assert.equal(await hide.isVisible(),false);
   const details=await card.innerText();
   assert.match(details,/未经修改的官方 Claude Code/);
   assert.match(details,/消耗额度或产生费用/);
   assert.match(details,/不能证明模型已收到或执行/);
   const failed=await page.request.put(base+'/api/v1/ui-claude-manual',{headers:{Origin:base,'X-Requested-With':'OrbitRun-Claude-Manual'},data:{enabled:true,acknowledged:false,suppressTip:false,riskVersion:initial.riskVersion}});
   assert.equal(failed.status(),400);
   const packageBefore=await page.request.post(base+'/api/v1/handoff/export-source?mode=manual',{headers:{Origin:base,'X-Requested-With':'soundingline'},data:{
     source:{provider:'Manual',model:'user-authored'},destination:{provider:'Claude Code',model:'claude-sonnet-4-5'},text:'Only local review.'
   }});
   assert.equal(packageBefore.status(),403,'backend also gates Claude package without opt-in');
   await card.scrollIntoViewIfNeeded();
   await shot('claude-manual-risk-default-off-zh');
   await ack.check();assert.equal(await open.isEnabled(),true);
   await open.click();await waitFor(true);
   assert.equal(await hide.isChecked(),false);
   await choose('Claude Code');
   await prepareClaude();
   await e('#handoff-copy').click();
   assert.match(await page.evaluate(()=>navigator.clipboard.readText()),/A test note for local copying/);
   await hide.click();await suppressed(true);
   assert.deepEqual(await data(),{enabled:true,suppressTip:true,riskVersion:initial.riskVersion});
   await shot('claude-manual-tip-suppressed-zh');
   console.log('PASS default off, only Claude prompts, explicit check + separate enable + separate tip suppress, local copy and no send');
  }else{
   await waitFor(true);
   assert.equal(await card.getAttribute('open'),null);
   await choose('Claude Code');
   assert.equal(await card.getAttribute('open'),null,'suppressed after new origin/profile re-open');
   await prepareClaude();
   await card.locator('summary').click();await suppressed(true);
   assert.match(await state.innerText(),/本机配置已开启/);
   await hide.click();await suppressed(false);
   await card.locator('summary').click();
   await choose('Codex');await choose('Claude Code');
   assert.notEqual(await card.getAttribute('open'),null,'tip opens once chosen again');
   const saved=page.waitForResponse(r=>r.url().endsWith('/api/v1/ui-claude-manual')&&r.request().method()==='PUT');
   await e('#claude-manual-disable').click();
   assert.equal((await saved).ok(),true);
   await waitFor(false);
   assert.equal(await e('#handoff-copy').isEnabled(),false);
   const result=await data();assert.equal(result.enabled,false);assert.equal(result.suppressTip,false);
   assert.equal(await ack.isChecked(),false);
   assert.equal(await open.isEnabled(),false);
   await choose('Codex');await e('#handoff-target-model').fill('');assert.equal(await e('#handoff-copy').isEnabled(),true);
   await page.setViewportSize({width:390,height:780});
   assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
   console.log('PASS clean browser and new loopback origin retain opt-in and independent suppression; notice remains accessible; disable resets both and does not gate Codex');
  }
  assert.equal(send,0);assert.equal(external,0);assert.deepEqual(errors,[]);
 }finally{await browser.close();}
}
main().catch(err=>{console.error(err);process.exit(1)});
