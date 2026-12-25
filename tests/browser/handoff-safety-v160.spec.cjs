// SPDX-License-Identifier: AGPL-3.0-only
// Actual desktop dashboard and local read handler, routing failures and API replies
// intercepted as synthetic responses. Never configure or contact a real provider.
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright'),assert=require('node:assert/strict');
const base=process.env.ORBITRUN_TEST_URL,ticket=process.env.ORBITRUN_DESKTOP_TICKET;
const locale=process.env.ORBITRUN_TEST_LOCALE||'zh-CN';
const lang=require('../../internal/web/static/i18n/'+locale+'.json');
const sample=(name,model,text)=>({sources:[{provider:name,model}],messages:[{role:'user',text:'Fixture question'},{role:'assistant',model:{provider:name,model},text}]});
const localA=sample('Codex','source-1','fixture previous answer'),localB=sample('Gemini','source-2','fixture newer answer');
(async()=>{
  const b=await chromium.launch({executablePath:process.env.CHROMIUM_BIN,headless:true,args:['--no-sandbox','--disable-background-networking']});
  const context=await b.newContext({locale,viewport:{width:1200,height:950},serviceWorkers:'block'});
  const errors=[],transfers=[],external=[],allPaths=[];
  let mode='fresh';
  const rows=[
    {id:'codex',provider:'codex',name:'Codex CLI',status:'live',age_seconds:5,seconds_remaining:1800,installation:{detected:false},windows:{five_hour:{state:'known',fresh:true,remaining_percent:60},seven_day:{state:'known',fresh:true,remaining_percent:70}}},
    {id:'gemini',provider:'gemini',name:'Gemini CLI',status:'history',windows:{five_hour:{state:'known',fresh:false,remaining_percent:99}}},
    {id:'antigravity',provider:'antigravity',name:'Antigravity',status:'unavailable'},
  ];
  // A synthetic dashboard response plus one real source import from the local service.
  await context.route('**/*',async r=>{
    const url=new URL(r.request().url());
    if(url.protocol==='blob:'||url.protocol==='data:')return r.continue();
    if(url.origin!==base){external.push(url.origin);return r.abort('blockedbyclient');}
    const path=url.pathname;allPaths.push(path);
    if(path==='/api/update/check')return r.fulfill({json:{available:false}});
    if(path==='/api/v1/agents'){
      if(mode==='offline')return r.abort('connectionfailed');
      if(mode==='auth')return r.fulfill({status:401,json:{error:'fixture'}});
      if(mode==='server')return r.fulfill({status:503,json:{error:'fixture'}});
      if(mode==='empty')return r.fulfill({json:{agents:[]}});
      return r.fulfill({json:{agents:rows}});
    }
    if(path==='/api/v1/handoff/models')return r.fulfill({json:{routes:[{id:'Fixture API',models:['target-1']}]}});
    if(path==='/api/v1/handoff/transfer'){
      transfers.push(r.request().postDataJSON());
      return r.fulfill({json:{target:'Fixture API',model:'target-1',response:'synthetic model reply'}});
    }
    return r.continue();
  });
  const p=await context.newPage(),e=s=>p.locator(s);
  p.on('pageerror',err=>errors.push(err.message));
  p.setDefaultTimeout(12000);
  try{
    await p.goto(base+'/_orbitrun/desktop/'+ticket);
    await e('[data-agent-id=codex]').waitFor();
    assert((await e('[data-agent-id=codex]').textContent()).includes(lang['agents.codex.recent']));
    assert(!(await e('[data-agent-id=codex]').textContent()).includes(lang['agents.online']));
    assert((await e('[data-agent-id=codex]').textContent()).includes(lang['agents.codex.notFound']));
    await e('[data-agent-id=gemini]').filter({hasText:lang['agents.state.history']}).waitFor().catch(async err=>{console.error('Gemini observed:',await e('[data-agent-id=gemini]').textContent());throw err;});
    const summary=e('#agent-compare-summary');
    for(const state of ['auth','server','offline','empty']){
      mode=state;await p.reload();
      const key={auth:'auth',server:'server',offline:'network',empty:'empty'}[state];
      await p.waitForFunction(expected=>document.querySelector('#agent-compare-summary').textContent===expected,lang['agents.load.'+key]);
      assert.equal(await e('.agent-row').count(),0);
    }
    mode='fresh';await p.reload();
    await e('[data-agent-id=codex] [data-agent-continue]').waitFor();
    await e('[data-agent-id=codex] [data-agent-continue]').click();
    assert.equal(await e('#handoff-target').inputValue(),'Codex');
    assert.equal(await e('#handoff-target-model').inputValue(),'');
    assert.equal(await e('#handoff-copy').isDisabled(),true);
    await e('#handoff-goal').fill('Owner written synthetic goal.');
    await e('#handoff-target-model').fill('fixture-1');
    await e('.handoff-optional-fields summary').click();
    await e('#handoff-decisions').fill('Use fixture only; no account.');
    await e('#handoff-rejected').fill('Do not execute an external model.');
    await e('#handoff-package').click();
    await e('#handoff-package-status').filter({hasText:/SHA-256: [a-f0-9]{64}/}).waitFor();
    assert.match(await e('#handoff-preview').inputValue(),/Use fixture only/);
    await e('[data-orbit-page=agents]').click();
    await e('[data-agent-id=gemini] [data-agent-continue]').click();
    assert.equal(await e('#handoff-target').inputValue(),'Gemini');
    assert.equal(await e('#handoff-target-model').inputValue(),'');
    assert.equal(await e('#handoff-goal').inputValue(),'Owner written synthetic goal.');
    assert.equal(await e('#handoff-decisions').inputValue(),'Use fixture only; no account.');
    assert.equal(await e('#handoff-package').isDisabled(),true);
    assert.equal(await e('#handoff-copy').isDisabled(),true);
    assert.equal(transfers.length,0);
    const upload=(name,body)=>e('#transfer-file').setInputFiles({name,mimeType:'application/json',buffer:Buffer.from(JSON.stringify(body))});
    await upload('first.json',localA);
    await p.waitForFunction(()=>document.querySelector('#transfer-source').value==='0');
    assert.match(await e('#transfer-selection').innerText(),/Codex \/ source-1.*2.*first\.json/);
    await e('#transfer-load-routes').click();await e('#transfer-provider').selectOption('Fixture API');await e('#transfer-model').selectOption('target-1');
    p.once('dialog',async d=>{assert.match(d.message(),/Codex \/ source-1.*2[\s\S]*first\.json[\s\S]*Fixture API \/ target-1/);await d.dismiss();});
    await e('#transfer-send').click();assert.equal(transfers.length,0);
    p.once('dialog',d=>d.accept());await e('#transfer-send').click();await e('#transfer-output').waitFor();
    assert.equal(transfers.length,1);
    await e('#transfer-file').setInputFiles({name:'oversize.zip',mimeType:'application/zip',buffer:Buffer.alloc(12*1024*1024+1)});
    assert.equal(await e('#transfer-send').isDisabled(),true);
    assert.equal(await e('#transfer-save-source').isDisabled(),true);
    assert.equal(await e('#transfer-export').isDisabled(),true);
    assert.equal(await e('#transfer-output').isHidden(),true);
    assert.equal(await e('#transfer-preview').textContent(),'');
    assert.match(await e('#transfer-status').textContent(),/12 MiB/);
    await upload('second.json',localB);
    await p.waitForFunction(()=>document.querySelector('#transfer-source').value==='0');
    assert.match(await e('#transfer-selection').innerText(),/Gemini \/ source-2.*2.*second\.json/);
    assert.equal(await e('#transfer-export').isDisabled(),true);
    await e('#transfer-file').setInputFiles({name:'bad.json',mimeType:'application/json',buffer:Buffer.from('not valid JSON')});
    await p.waitForFunction(()=>document.querySelector('#transfer-status').dataset.i18n==='transfer.sourceError');
    assert.equal(await e('#transfer-send').isDisabled(),true);
    assert.equal(await e('#transfer-save-source').isDisabled(),true);
    assert.equal(await e('#transfer-preview').textContent(),'');
    for(const width of [390,768,1200]){
      await p.setViewportSize({width,height:840});
      assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'handoff layout '+width);
    }
    assert.deepEqual(errors,[]);
    assert.deepEqual(external.filter(x=>x!=='null'),[],'no external browser network');
    console.log('PASS real local desktop dashboard: distinct quota states, target shortcut + local seal/edit invalidation, actual upload, explicit source/count confirmation, synthetic provider reply, oversized/invalid source clear, mobile layouts.');
  }finally{await b.close();}
})().catch(err=>{console.error(err);process.exit(1);});
