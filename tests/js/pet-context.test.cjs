// SPDX-License-Identifier: AGPL-3.0-only
const {test}=require('node:test'), assert=require('node:assert/strict');
const {resolve,tariff}=require('../../internal/web/static/pet-context.js');
test('official time window, weekend and China holiday, and unknown calendar',()=>{
  assert.equal(tariff(new Date('2026-12-08T01:00:00Z')).peak,true);
  assert.equal(tariff(new Date('2026-12-08T04:00:00Z')).offPeak,true);
  assert.equal(tariff(new Date('2026-10-02T02:00:00Z')).offPeak,true);
  assert.equal(tariff(new Date('2027-02-05T02:00:00Z')).offPeak,true);
  assert.equal(tariff(new Date('2026-12-06T02:00:00Z')).offPeak,true);
  assert.deepEqual(tariff(new Date('2028-12-08T02:00:00Z')),{});
});
test('wallet only from a fresh explicit CNY row and Claude needs installation evidence',()=>{
  const base={id:'deepseek-harness',account_wallet:{source:'deepseek-harness-account',stale:false,balances:[{currency:'CNY',balance:'4.9'}],bonus_balances:[{currency:'CNY',balance:'500'}]}};
  assert.equal(resolve([base],'deepseek').balance.amount,4.9);
  assert.equal(resolve([{...base,account_wallet:{...base.account_wallet,stale:true}}],'deepseek').balance,undefined);
  assert.equal(resolve([{id:'claude-code',status:'history'}],'deepseek').claudeInstalled,false);
  assert.equal(resolve([{id:'claude-code',status:'no_sample',evidence:'Claude CLI found'}],'deepseek').claudeInstalled,true);
  assert.equal(resolve([{id:'codex',status:'history',remaining_percent:2}],'gpt').quota,undefined);
  assert.equal(resolve([],'deepseek',new Date('2026-12-08T02:00:00Z')).peak,undefined);
});

test('reset evidence requires two samples crossing a known unchanged provider/window boundary',()=>{
  const {resetsBetween}=require('../../internal/web/static/pet-context.js');
  const base={id:'codex',quota_window:'five_hour',status:'live',remaining_percent:20,last_updated:'2026-12-08T15:57:00Z',resets_at:'2026-12-08T16:00:00Z'};
  const next={...base,remaining_percent:81,last_updated:'2026-12-08T16:01:00Z',resets_at:'2026-12-08T21:00:00Z'};
  const t=new Date('2026-12-08T16:02:00Z'), evidence=resetsBetween([base],[next],t);
  assert.equal(resolve([next],'gpt',t,false,evidence).quotaReset,true);
  assert.deepEqual(resetsBetween([],[next],t),{});
  assert.deepEqual(resetsBetween([base],[{...next,quota_window:'weekly'}],t),{});
  assert.deepEqual(resetsBetween([base],[next],new Date('2026-12-08T16:05:00Z')),{});
});
