// SPDX-License-Identifier: AGPL-3.0-only
// Regression against a LOCAL OrbitRun configured with its experimental flag enabled.
// No provider or credentials are needed.
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assert=require('node:assert/strict');
(async()=>{
  const base=new URL(process.env.ORBITRUN_TEST_URL||'http://127.0.0.1:19387');
  assert.ok(base.protocol==='http:'&&base.hostname==='127.0.0.1');
  const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_BIN,args:['--no-sandbox']});
  try{
    const page=await browser.newPage({locale:'zh-CN'}),el=q=>page.locator(q);
    page.setDefaultTimeout(7000);
    await page.goto(base.origin+'/login');await el('#username').fill('orbitrun-test');await el('#password').fill('orbitrun-local-preview-only');
    await el('form.login-form button[type=submit]').click();await el('[data-orbit-page=handoff]').click();
    assert.equal(await el('#auto-handoff').count(),0);
    for(const [method,path] of [['GET','auto-rule'],['PUT','auto-rule'],['DELETE','auto-rule'],['POST','auto-event']]){
      const r=await page.request.fetch(base.origin+'/api/v1/handoff/'+path,{method,headers:{'X-Requested-With':'soundingline'},data:method==='GET'?undefined:{}});
      assert.equal(r.status(),410);
      assert.deepEqual(await r.json(),{error:'legacy_automatic_handoff_retired'});
      assert.equal(r.headers()['cache-control'],'no-store');
    }
    console.log('PASS old browser controls absent; authenticated HTTP endpoints permanently retired.');
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exit(1)});
