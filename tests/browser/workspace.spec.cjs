// SPDX-License-Identifier: AGPL-3.0-only
// Run against a fresh, loopback-only OrbitRun test instance with Playwright installed.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
(async () => {
  const url = process.env.ORBITRUN_TEST_URL || 'http://127.0.0.1:19387';
  const output = process.env.ORBITRUN_SCREENSHOTS || '/tmp/orbitrun-test001-shots';
  fs.mkdirSync(output,{recursive:true});
  const browser = await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});
  const context = await browser.newContext({ viewport:{width:1160,height:780}, locale:'zh-CN', colorScheme:'light', reducedMotion:'reduce', permissions:['clipboard-read','clipboard-write'] });
  const page = await context.newPage();
  const errors = [];
  page.on('pageerror', err => errors.push(err.message));
  const el = (q) => page.locator(q);
  const nav = (v) => el('[data-orbit-page="'+v+'"]').click();
  const shot = (name) => page.screenshot({path:path.join(output,name+'.png'),animations:'disabled'});
  async function noOverflow() {
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1),'unexpected page horizontal overflow at '+page.url());
  }
  try {
    await page.goto(url+'/login');
    await el('#username').fill(process.env.ORBITRUN_TEST_USER || 'orbitrun-test');
    await el('#password').fill(process.env.ORBITRUN_TEST_PASS || 'orbitrun-local-preview-only');
    await el('form.login-form button[type=submit]').click();
    await el('.agent-row').first().waitFor();
    assert.equal(await el('.orbit-workspace').getAttribute('data-orbit-view'),'agents');
    assert.equal(await el('#agent-monitor-title').textContent(),'对比 Agent 额度');
    await page.waitForFunction(()=>document.querySelector('#last-updated').textContent.startsWith('更新于'));
    await noOverflow(); await shot('01-Agents');

    await nav('quota');
    await el('.workspace-reports').waitFor();
    assert(await el('#reset-planner').isHidden());
    assert(await el('#v1-strip').isHidden());
    await noOverflow(); await shot('02-Usage');
    await el('.workspace-api-link').click();
    await el('#api-integrations-setup-section summary').waitFor();
    await el('#api-integrations-setup-section summary').click();
    await el('.ingest-steps li').first().waitFor();
    await page.waitForFunction(() => /[\u4e00-\u9fff]/.test(document.querySelector('.ingest-steps li')?.textContent || ''));
    await noOverflow(); await shot('03-API');

    await nav('handoff');
    await el('#handoff-goal').fill('验证工作区预览与交接');
    await el('#handoff-done').fill('界面应保留原来的实用功能');
    assert.match(await el('#handoff-preview').inputValue(),/验证工作区预览与交接/);
    assert.match(await el('#handoff-preview').inputValue(),/任务交接|交接/);
    await el('#handoff-copy').click();
    assert.match(await page.evaluate(()=>navigator.clipboard.readText()),/验证工作区预览与交接/);
    await el('#handoff-goal').fill('api_key=example_placeholder_token_12345');
    assert.ok(await el('#handoff-copy').isDisabled());
    assert.equal(await el('#handoff-preview').inputValue(),'');
    await el('#handoff-goal').fill('验证工作区预览与交接');
    const download = page.waitForEvent('download');
    await el('#handoff-download').click();
    const md = await download;
    assert.equal(md.suggestedFilename(),'OrbitRun-handoff.md');
    assert.match(fs.readFileSync(await md.path(),'utf8'),/验证工作区预览与交接/);
    await shot('04-Handoff');
    await el('.app-header .lang-switch').selectOption('ja');
    await page.waitForFunction(()=>document.querySelector('#handoff-preview').value.includes('引き継ぎ'));
    await el('.app-header .lang-switch').selectOption('zh-CN');
    await page.waitForFunction(()=>document.querySelector('#handoff-preview').value.includes('任务交接'));


    await nav('queue');
    await el('#v1-strip').waitFor();
    assert(await el('.workspace-reports').isHidden());
    assert.match(await el('.workspace-queue').textContent(),/不会运行任务/);
    assert.equal(await el('#queue-form').count(),0);
    await shot('05-Scheduling');

    await el('.workspace-settings-link').click();
    await el('.settings-page[data-ready=true]').waitFor();
    await el('.settings-tab[data-tab=providers]').click();
    assert.ok(await el('#panel-providers').isVisible());
    await noOverflow(); await shot('06-Settings');

    await el('[data-appearance-open]').click();
    await el('#workspace-avatar-mode:enabled').waitFor();
    await el('#workspace-avatar-mode').selectOption('preset');
    await el('#workspace-avatar-preview').waitFor();
    assert.match(await el('#workspace-avatar-preview').getAttribute('src'),/orbit-portrait-frost/);
    await el('#workspace-avatar-preview').scrollIntoViewIfNeeded();
    await shot('09-Portraits');
    await el('#workspace-avatar-mode').selectOption('custom');
    const png=await page.evaluate(()=>{const c=document.createElement('canvas');c.width=c.height=30;c.getContext('2d').fillRect(0,0,30,30);return c.toDataURL().split(',')[1]});
    await el('#workspace-avatar-file').setInputFiles({name:'test.png',mimeType:'image/png',buffer:Buffer.from(png,'base64')});
    await page.waitForFunction(()=>document.querySelector('#workspace-avatar-preview').src.startsWith('data:image/'));
    const saved=await context.request.get(url+'/api/v1/portraits');
    assert.equal((await saved.json()).codex.mode,'custom');
    await el('[data-appearance-close]').click();
    await el('.workspace-brand').click();
    await el('.agent-identity[data-agent-id=codex] img').waitFor();
    assert.match(await el('.agent-identity[data-agent-id=codex] img').getAttribute('src'),/^data:image\//);
    const bad=await context.request.put(url+'/api/v1/portraits?agent=codex',{headers:{'X-Requested-With':'soundingline'},data:{mode:'custom',image:'data:image/svg+xml;base64,PHN2Zz4='}});
    assert.equal(bad.status(),400);
    const badCsrf=await context.request.put(url+'/api/v1/portraits?agent=codex',{data:{mode:'off'}});
    assert.equal(badCsrf.status(),403);
    const other=await browser.newContext();
    assert.equal((await other.request.get(url+'/api/v1/portraits',{maxRedirects:0})).status(),401);
    await other.close();
    await el('[data-appearance-open]').click();
    await el('#workspace-avatar-mode:enabled').waitFor();
    await el('#workspace-avatar-mode').selectOption('off');
    await page.waitForFunction(()=>!document.querySelector('.agent-identity[data-agent-id=codex] img'));
    await el('[data-appearance-close]').click();

    await page.setViewportSize({width:500,height:720});
    await el('.workspace-toggle').click();
    assert.equal(await el('.workspace-toggle').getAttribute('aria-expanded'),'true');
    await shot('07-Narrow');
    await page.keyboard.press('Escape');
    assert.equal(await el('.workspace-toggle').getAttribute('aria-expanded'),'false');
    await noOverflow();
    await page.setViewportSize({width:1160,height:780});
    await el('#theme-toggle').click();
    assert.equal(await el('html').getAttribute('data-theme'),'dark');
    await page.waitForFunction(()=>getComputedStyle(document.querySelector('.orbit-workspace')).backgroundColor === 'rgb(20, 24, 33)');
    await shot('08-Dark');
    assert.deepEqual(errors,[]);
    console.log('PASS: local login, default Agents, quota/API, localized handoff copy and secret-block, scheduling off, Settings, portrait save/import/disable, API guards, narrow drawer, dark.');
  } finally { await browser.close(); }
})().catch(err=>{ console.error(err);process.exitCode=1; });
