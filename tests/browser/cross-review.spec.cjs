// SPDX-License-Identifier: AGPL-3.0-only
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright'),{readFileSync,mkdirSync}=require('node:fs'),assert=require('node:assert/strict');
(async()=>{const url=process.env.ORBITRUN_TEST_URL,m=JSON.parse(readFileSync(0,'utf8'));const browser=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});try{
 const c=await browser.newContext({locale:'zh-CN',viewport:{width:1000,height:820}});await c.addCookies([{name:m.name,value:m.value,url}]);
 const p=await c.newPage(),actions=[],errors=[];p.on('pageerror',e=>errors.push(e.message));p.on('request',r=>{if(r.method()==='POST'&&r.url().endsWith('/api/v1/cross-review'))actions.push(r.postDataJSON().Action)});
 await p.goto(url+'/dispatch');await p.locator('#crossReviewWorkbench').click();await p.locator('#title').filter({hasText:'独立交叉审查'}).waitFor();
 await p.locator('#manualTitle').filter({hasText:'第二模型審查'}).or(p.locator('#manualTitle').filter({hasText:'第二模型审查'})).waitFor();
 const mDiff='diff --git a/math.txt b/math.txt\n--- a/math.txt\n+++ b/math.txt\n@@ -1 +1 @@\n-value = 1\n+value = 2';
 await p.fill('#manualAuthor','model-one');await p.fill('#manualReviewer','MODEL-ONE');await p.fill('#manualDiff',mDiff);
 assert(await p.locator('#manualPrepare').isDisabled());await p.check('#manualConsent');await p.click('#manualPrepare');
 assert.equal(await p.inputValue('#manualPacket'),'');await p.fill('#manualReviewer','model-two');
 assert(await p.locator('#manualPrepare').isDisabled());await p.check('#manualConsent');await p.click('#manualPrepare');
 assert((await p.inputValue('#manualPacket')).endsWith(mDiff));
 await p.fill('#manualResponse','<img src=x onerror=alert(1)>');await p.click('#manualView');
 assert((await p.locator('#manualReport').innerText()).includes('未验证模型身份'));
 assert.equal(await p.locator('#manualReport img').count(),0);assert.deepEqual(actions,[]);
 await p.click('#manualClear');assert.equal(await p.inputValue('#manualDiff'),'');assert.equal(await p.inputValue('#manualResponse'),'');
 await p.selectOption('#source',m.source);await p.fill('#base',m.base);await p.fill('#head',m.head);await p.fill('#files','math.txt');await p.fill('#reviewers','codex/ra/fixture-2\ngemini/rb/fixture-3');assert(await p.locator('#save').isDisabled());await p.click('#preview');await p.locator('#diff').filter({hasText:'value = 2'}).waitFor();let diff=await p.locator('#diff').innerText();assert(!diff.includes('not-for-review')&&!diff.includes('hidden'));assert.deepEqual(actions,['preview']);
 await p.check('#reviewed');await p.click('#save');await p.locator('#status').filter({hasText:'等待审查'}).waitFor();assert(await p.locator('#confirm').isDisabled());await p.click('#caseDiff');await p.locator('#casePreview').filter({hasText:'value = 2'}).waitFor();await p.check('#permission');await p.click('#confirm');await p.locator('#status').filter({hasText:'已通过'}).waitFor();await p.selectOption('#roles','gemini/rb/fixture-3');assert(await p.locator('#confirm').isDisabled());await p.check('#permission');await p.click('#confirm');await p.locator('#status').filter({hasText:'转人工决定'}).waitFor();assert((await p.locator('#status').innerText()).includes('math.txt:2'));assert(await p.locator('#confirm').isDisabled());const id=await p.inputValue('#cases');
 await p.reload();await p.locator('#status').filter({hasText:'转人工决定'}).waitFor();assert.equal(await p.inputValue('#cases'),id);assert.deepEqual(actions,['preview','create','preview','confirm','confirm']);assert.deepEqual(errors,[]);await p.setViewportSize({width:390,height:740});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
 const dir=process.env.ORBITRUN_REVIEW_SHOTS;if(dir){mkdirSync(dir,{recursive:true});await p.locator('#status').screenshot({path:dir+'/cross-review-verdicts-zh.png'})}
 console.log('PASS authenticated desktop UI: allowlisted diff, no hidden or unchanged lines; separate approval per exact reviewer; disagreement escalated, line evidence rendered; reload persisted; no extra POST; 390px. Synthetic reviewers only.')
 }finally{await browser.close()}})().catch(e=>{console.error(e);process.exit(1)});
