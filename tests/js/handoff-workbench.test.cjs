// SPDX-License-Identifier: AGPL-3.0-only
const {test} = require('node:test');
const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {join} = require('node:path');
const {runInNewContext} = require('node:vm');
test('from editor to reviewed handoff, without auto-sending or saving notes', async () => {
  const ids = new Map();
  ['workbench','goal','done','next','target','copy','status','preview'].forEach(k => ids.set('handoff-'+k, {
    value:'', textContent:'', addEventListener(n,h){this[n]=h;},
    focus(){this.focused=true;}, select(){this.selected=true;}
  }));
  const el = k => ids.get('handoff-'+k);
  const copies=[];
  runInNewContext(readFileSync(join(__dirname,'../../internal/web/static/handoff.js'),'utf8'), {
    document:{getElementById:k=>ids.get(k)},
    navigator:{clipboard:{writeText:async s=>{copies.push(s);}}},
    window:{},
    fetch(){throw new Error('handoff must never use network');},
    localStorage:{setItem(){throw new Error('notes must never persist automatically');}}
  });
  assert.equal(el('copy').disabled,true);
  el('target').value='Claude Code'; el('done').value='Go unit tests passed; Windows not tested.';
  el('next').value='Re-run the test on Windows.';
  el('goal').value='Verify installer behavior.'; el('goal').input();
  assert.match(el('preview').value,/Claude Code/);
  assert.match(el('preview').value,/Windows not tested/);
  assert.equal(copies.length,0);
  await el('copy').click();
  assert.equal(copies[0],el('preview').value);
  assert.match(el('status').textContent,/Copied/);
  el('done').value='api_key=sk-not-a-real-credential-for-this-test'; el('done').input();
  assert.equal(el('preview').value,'');
  assert.equal(el('copy').disabled,true);
  await el('copy').click();
  assert.equal(copies.length,1);
});
