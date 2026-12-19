// SPDX-License-Identifier: AGPL-3.0-only
// Two independent local desktop services with isolated stores, one owner-written fixture; no models.
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright'),assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs'),path=require('node:path');
(async()=>{
 const S=process.env, b=await chromium.launch({executablePath:S.CHROMIUM_BIN,headless:true,args:['--no-sandbox']});
 const origins=[S.MANUAL_APP_A,S.MANUAL_APP_B],network=[],errors=[],sealed=[];const snap=async(p,n)=>{if(S.ORBITRUN_MANUAL_SHOTS){fs.mkdirSync(S.ORBITRUN_MANUAL_SHOTS,{recursive:true});await p.screenshot({path:path.join(S.ORBITRUN_MANUAL_SHOTS,n+'.png')});}};
 async function open(base,t){
  const ctx=await b.newContext({locale:'zh-CN',viewport:{width:1100,height:850},permissions:['clipboard-read','clipboard-write']});
  await ctx.route('**/*',r=>{const u=new URL(r.request().url());if(u.protocol==='blob:'||u.protocol==='data:')return r.continue();if(!origins.includes(u.origin)){network.push('external: '+u.origin);return r.abort()}return r.continue()});
  const p=await ctx.newPage();p.on('pageerror',e=>errors.push(e.message));p.on('request',r=>{const u=new URL(r.url());if(u.pathname.endsWith('/handoff/transfer')||u.pathname.endsWith('/handoff/auto-event')||u.pathname.endsWith('/handoff/auto-rule')||u.pathname.endsWith('/handoff/models'))network.push(u.pathname);if(u.search==='?mode=manual'&&r.method()==='POST')sealed.push(r.postDataJSON())});
  await p.goto(base+'/_orbitrun/desktop/'+t);await p.locator('[data-orbit-page=handoff]').click();assert.equal(await p.locator('#auto-handoff').count(),0);return p;
 }
 const visible='The owner reviewed the public test result. Next: independently verify the fixture.', confidential='strip-original-private-id', other='unselected-source-private-text', sid='EXAMPLE-NATIVE-SESSION-NOT-IN-EXPORT', fake='password: entirelyprivatefixture123';
 const user=text=>({type:'user/message',surfaceOp:'append',data:{source:{kind:'user'},content:[{type:'text',text}]}});
 const agent=(p,m,text)=>({type:'assistant/message',surfaceOp:'append',data:{message:{source:{provider:p,model:m},content:[{type:'text',text}]}}});
 const fixture=[{type:'session',version:4,id:sid},user('first private user turn'),agent('Other','excluded-1',other),user('Review synthetic public note'),agent('Codex','source-2','Fixture public summary. '+confidential+' '+fake)].map(x=>JSON.stringify(x)).join('\n');
 const upload=(p,name,body)=>p.locator('#transfer-file').setInputFiles({name,mimeType:name.endsWith('.md')?'text/markdown':'application/x-ndjson',buffer:Buffer.from(body)});
 try {
  const a=await open(origins[0],S.MANUAL_TICKET_A);
  const optional=a.locator('.handoff-grid-compact .handoff-optional-fields');
  assert(await a.locator('#handoff-goal').isVisible());assert(!(await a.locator('#handoff-done').isVisible()));
  await optional.locator('summary').click();await a.locator('#handoff-done').fill('short draft detail');
  await optional.locator('summary').click();await optional.locator('summary').click();
  assert.equal(await a.locator('#handoff-done').inputValue(),'short draft detail');
  await a.locator('#handoff-done').clear();await optional.locator('summary').click();
  for(const width of [390, 768, 1100]){
    await a.setViewportSize({width,height:730});
    assert(await a.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
    assert(await a.evaluate(()=>{ const r=document.querySelector('#handoff-preview').getBoundingClientRect(); return r.height>=64&&r.height<=121&&getComputedStyle(document.querySelector('#handoff-preview')).resize==='vertical'; }));
    assert(await a.evaluate(()=>document.querySelector('#handoff-package').getBoundingClientRect().bottom<=document.querySelector('#handoff-preview').getBoundingClientRect().top));
    await a.locator('#handoff-package').scrollIntoViewIfNeeded();await snap(a,'compact-'+width);
  }
  await upload(a,'owned-source.jsonl',fixture);
  await a.locator('#transfer-source option').nth(2).waitFor({state:'attached'});await a.locator('#transfer-source').selectOption('1');
  await a.locator('#transfer-review > summary').click();assert((await a.locator('#transfer-preview').innerText()).includes(confidential));assert(!(await a.locator('#transfer-preview').innerText()).includes(other));
  await a.locator('#transfer-prepare-manual').click();assert((await a.locator('#handoff-context').inputValue()).includes(fake));
  await a.locator('#handoff-target').selectOption('Gemini');await a.locator('#handoff-target-model').fill('gemini-fixture-2');
  assert(await a.locator('#handoff-package').isDisabled());assert(await a.locator('#handoff-copy').isDisabled());
  await a.locator('#handoff-context').fill(visible);await a.locator('#handoff-package').click();await a.locator('#handoff-package-status').filter({hasText:/SHA-256: [a-f0-9]{64}/}).waitFor();
  // A change invalidates the prepared document; the owner must explicitly prepare again.
  await a.locator('#handoff-target-model').fill('gemini-fixture-3');assert(await a.locator('#handoff-copy').isDisabled());await a.locator('#handoff-package').click();await a.locator('#handoff-package-status').filter({hasText:/SHA-256: [a-f0-9]{64}/}).waitFor();
  const doc=await a.locator('#handoff-preview').inputValue();assert(doc.includes(visible)&&doc.includes('gemini-fixture-3'));for(const x of [fake,confidential,other,sid,'first private user turn'])assert(!doc.includes(x));assert.equal(sealed.length,2);
  for(const post of sealed){assert.deepEqual(Object.keys(post).sort(),['destination','source','text']);assert.equal(post.source.model,'source-2');assert(post.text.includes(visible));for(const x of [fake,confidential,other,sid])assert(!JSON.stringify(post).includes(x))}
  const match=doc.match(/^SHA-256: ([a-f0-9]{64})$/m);assert(match);assert.equal(crypto.createHash('sha256').update(doc.replace(/^SHA-256: [a-f0-9]{64}\n/m,'')).digest('hex'),match[1]);
  await a.locator('#handoff-copy').click();assert.equal(await a.evaluate(()=>navigator.clipboard.readText()),doc);
  const d=a.waitForEvent('download');await a.locator('#handoff-download').click();const download=await d;assert.equal(download.suggestedFilename(),'OrbitRun-handoff.md');assert.equal(fs.readFileSync(await download.path(),'utf8'),doc);
  await a.locator('#handoff-package-status').scrollIntoViewIfNeeded();await snap(a,'sender-reviewed');
  const receiver=await open(origins[1],S.MANUAL_TICKET_B);await upload(receiver,'OrbitRun-handoff.md',doc);
  await receiver.locator('#handoff-import-result').waitFor();assert.equal(await receiver.locator('#handoff-import-route').innerText(),'Codex / source-2 → Gemini / gemini-fixture-3');assert((await receiver.locator('#handoff-import-digest').innerText()).includes(match[1]));assert((await receiver.locator('#handoff-import-text').innerText()).includes(visible));assert(await receiver.locator('#transfer-send').isDisabled());assert(await receiver.locator('#transfer-prepare-manual').isDisabled());
  await receiver.locator('#handoff-import-result').scrollIntoViewIfNeeded();await snap(receiver,'receiver-verified');
  await upload(receiver,'changed.md',doc.replace('gemini-fixture-3','gemini-fixture-4'));await receiver.waitForFunction(()=>document.querySelector('#handoff-import-result').hidden&&!document.querySelector('#handoff-import-digest').textContent&&document.querySelector('#transfer-status').dataset.i18n==='transfer.manualUnreadable');
  await receiver.setViewportSize({width:385,height:740});assert(await receiver.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
  assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('PASS two isolated authenticated desktop handlers and real browser actions: source/model selection; user redaction; explicit target; edit invalidation; identical clipboard and downloaded Markdown; fresh-instance import and checksum; tampering blocked. 0 provider, API discovery, auto, or external browser requests. Imported source is an owner-edited note, not a provider receipt.');
 }finally{await b.close()}
})().catch(e=>{console.error(e);process.exit(1)});
