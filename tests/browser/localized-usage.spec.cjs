// SPDX-License-Identifier: AGPL-3.0-only
// TestLocalBrowserQuotaAcceptance seeds synthetic snapshots through the production
// tracker. No English strings or translated HTTP responses are mocked in the browser.
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assert=require('node:assert/strict'),path=require('node:path'),fs=require('node:fs');
(async()=>{
 const b=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});
 try {
  const p=await b.newPage({locale:'zh-CN'}),url=process.env.ORBITRUN_TEST_URL+'/?provider=codex';
  p.setDefaultTimeout(15000);const errors=[];p.on('pageerror',e=>errors.push(e.message));
  await p.goto(url); const cards=p.locator('#quota-grid-codex'), stats=p.locator('#insights-stats'), insights=p.locator('#insights-cards');
  await p.locator('[data-orbit-page="quota"]').click();
  await p.locator('.insights-panel').first().scrollIntoViewIfNeeded();
  await p.waitForFunction(()=>document.querySelector('#insights-cards [data-key="weekly_pace"]'));
  const forbidden=/\b(?:Plan|5-HOUR LIMIT|WEEKLY ALL-MODEL|Utilization|Healthy|Critical|just now|Delta|Current|Peak|Burn Rate|Analyzing|by reset|Weekly Pace|over pace|in reserve|Usage Graphs|Currently at|Collecting more snapshots|Weekly usage|Review Request Pace)\b/i;
  async function verifyChinese(){
   await p.waitForFunction(()=>document.querySelector('#insights-stats')?.textContent.includes('套餐'));
   const cardText=await cards.innerText();
   for(const expected of ['5 小时额度','每周全模型额度','使用率','正常','接近上限']) assert.ok(cardText.includes(expected),expected+': '+cardText);
   const raw=await insights.textContent(),st=await stats.textContent();
   assert.ok(st.includes('Plus')&&st.includes('峰值 0.0%')&&st.includes('用量增幅（本周期）')&&st.includes('峰值（本周期）'),st);
   for(const token of ['5 小时额度消耗速度','每周全模型额度消耗速度','预计重置时已用 0%','分析中','每周用量进度','比预期快 28 个百分点','本周实际已用 100%'])assert.ok(raw.includes(token),token+' / '+raw);
   assert.doesNotMatch([cardText,st,raw,await p.locator('.chart-section .section-header').first().textContent()].join(' '),forbidden);
   assert.ok((await p.locator('.chart-section .section-title').first().textContent()).includes('用量图表'));
   assert.equal((await p.locator('.chart-section button[data-range]').allTextContents()).join(','),'1 小时,6 小时,24 小时,7 天,30 天');
   await p.locator('.chart-section button[data-range="7d"]').click();
   await p.waitForFunction(()=>{const c=window.Chart?.getChart(document.getElementById('usage-chart'));return c?.options.scales.x.time.unit==='day' && c.scales.x.ticks.length && c.data.datasets.some(d=>d.orbitQuota==='five_hour')});
   const graph=await p.evaluate(()=>{const c=Chart.getChart(document.getElementById('usage-chart')); return {legend:c.data.datasets.map(x=>x.label),ticks:c.scales.x.ticks.map(t=>t.label),points:c.data.datasets[0].data.length,tooltip:c.options.plugins.tooltip.callbacks.title([{parsed:{x:Date.now()}}])}});
   assert.ok(graph.points>=2&&graph.legend.includes('5 小时额度')&&graph.legend.includes('每周全模型额度'),JSON.stringify(graph));
   assert.ok(graph.ticks.length>0&&graph.ticks.every(t=>/\d.*月/.test(t))&&graph.tooltip.includes('月'),JSON.stringify(graph));
  }
  await verifyChinese();
  if(process.env.ORBITRUN_SCREENSHOTS){fs.mkdirSync(process.env.ORBITRUN_SCREENSHOTS,{recursive:true});await p.locator('.insights-panel').first().screenshot({path:path.join(process.env.ORBITRUN_SCREENSHOTS,'17-codex-insights-zh.png')});}
  const select=p.locator('.lang-switch').first();await select.selectOption('en',{force:true});
  await p.waitForFunction(()=>document.querySelector('#insights-stats').textContent.includes('Plan'));
  assert.ok((await stats.textContent()).includes('Plus'));
  assert.match(await insights.textContent(),/weekly pace/i);assert.match(await cards.textContent(),/5-hour limit/i);
  assert.match(await p.locator('.chart-section .section-title').first().textContent(),/usage graphs/i);
  await select.selectOption('ja',{force:true});await p.waitForFunction(()=>document.querySelector('#insights-stats').textContent.includes('プラン'));
  assert.ok((await insights.textContent()).includes('週間使用ペース'));assert.ok((await stats.textContent()).includes('Plus'));
  await select.selectOption('zh-CN',{force:true});await verifyChinese();
  assert.deepEqual(errors,[]);
  console.log('PASS cold zh-CN + en → ja → zh-CN without reload: production SQLite Codex current, insights/statistics, expanded descriptions, 28-point weekly pace, real history chart legends/ticks/ranges/tooltip; genuine Plus name preserved');
 }finally{await b.close()}
})().catch(e=>{console.error(e);process.exit(1)});
