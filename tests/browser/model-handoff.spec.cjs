// SPDX-License-Identifier: AGPL-3.0-only
// Run against an isolated OrbitRun configured with a local deterministic model endpoint.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');
const fs = require('node:fs');
(async () => {
  const browser = await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});
  const page = await browser.newPage({locale:'zh-CN',viewport:{width:1160,height:780}});
  const url=process.env.ORBITRUN_TEST_URL || 'http://127.0.0.1:19387';
  const el=(selector)=>page.locator(selector);
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  try {
    await page.goto(url+'/login');
    await el('#username').fill('orbitrun-test');
    await el('#password').fill('orbitrun-local-preview-only');
    await el('form.login-form button[type=submit]').click();
    await el('.agent-identity[data-agent-id=deepseek-harness]').waitFor();
    await el('[data-orbit-page=handoff]').click();
    await el('#transfer-local:enabled').waitFor();
    await el('#transfer-local').selectOption({index:1});
    await el('#transfer-source option').nth(2).waitFor({state:'attached'});
    await el('#transfer-source').selectOption('1');
    assert.match(await el('#transfer-source option:checked').textContent(),/source-b/);
    await el('#transfer-review summary').click();
    assert.match(await el('#transfer-preview').textContent(),/second response/);
    assert.doesNotMatch(await el('#transfer-preview').textContent(),/first response/);
    await el('#transfer-load-routes').click();await el('#transfer-provider').selectOption('OpenAI-compatible');
    await el('#transfer-model').selectOption('fixture-destination');
    page.once('dialog',dialog=>dialog.dismiss());
    await el('#transfer-send').click();
    assert.equal(await el('#transfer-output').isHidden(),true);
    page.once('dialog',dialog=>{assert.match(dialog.message(),/fixture-destination/);void dialog.accept();});
    await el('#transfer-send').click();
    await el('#transfer-output').waitFor();
    assert.match(await el('#transfer-receipt').textContent(),/fixture-destination/);
    assert.match(await el('#transfer-response').textContent(),/verified destination reply/);
    const dt=page.waitForEvent('download');
    await el('#transfer-export').click();
    const file=await dt;
    const blob=JSON.parse(fs.readFileSync(await file.path(),'utf8'));
    assert.equal(blob.sources[0].model,'fixture-destination');
    assert.doesNotMatch(blob.messages[0].text,/first response/);
    await el('#transfer-file').setInputFiles({name:'OrbitRun-context.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(blob))});
    await page.waitForFunction(()=>document.querySelector('#transfer-source option:checked')?.textContent.includes('fixture-destination'));
    assert.deepEqual(errors,[]);
    if(process.env.ORBITRUN_HANDOFF_SCREENSHOT)await page.screenshot({path:process.env.ORBITRUN_HANDOFF_SCREENSHOT,fullPage:true});
    console.log('PASS: local DSH source + exact source model, cancel, confirm, exact destination, response and export/re-import.');
  } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
