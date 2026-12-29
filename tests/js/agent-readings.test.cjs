// SPDX-License-Identifier: AGPL-3.0-only
const test=require('node:test'),assert=require('node:assert/strict');
const {reading,health,money,referenceValid}=require('../../internal/web/static/agent-readings.js');
const yes=pct=>({fresh:true,pct});
test('weekly exhausted, critical or unobserved never passes because short is full',()=>{
  assert.equal(health(yes(100),yes(0),20),'weekEmpty');
  assert.equal(health(yes(100),yes(1),0),'weekLow');
  assert.equal(health(yes(100),{},20),'unknown');
  assert.equal(health(yes(100),{pct:100,fresh:false},20),'unknown');
  assert.equal(health(yes(100),{na:true},20),'windowsPass');
  assert.equal(health({na:true},{na:true},0),'unknown');
  assert.equal(health(yes(20),yes(21),20),'windowsPass');
});
test('missing, stale and plan-excluded windows are distinct',()=>{
  const r={status:'live',quota_window:'five_hour',remaining_percent:100,seconds_remaining:10,age_seconds:1};
  assert.deepEqual(reading(r,'seven_day'),{});
  assert.deepEqual(reading({...r,windows:{seven_day:{state:'not_applicable'}}},'seven_day'),{na:true});
  assert.deepEqual(reading({...r,age_seconds:901},'five_hour'),{pct:100,fresh:false});
});
test('native balances survive zero, conversion, rounding and stale/missing rates',()=>{
 const day='2026-05-06',now=Date.parse(day+'T13:15:00Z'),rate=7.1;
 const f=(a,c,d,opts={})=>money(a,c,{currency:d,rate,day,...opts},'en-US',now).replace(/\s+/g,' ');
 assert.equal(f(0,'USD','original'),'USD 0.00');
 assert.equal(f(0,'USD','CNY'),'≈ CNY 0.00 (USD 0.00)');
 assert.equal(f(14.2,'CNY','USD'),'≈ USD 2.00 (CNY 14.20)');
 assert.equal(f(2,'USD','CNY'),'≈ CNY 14.20 (USD 2.00)');
 for(const opts of [{day:'2026-05-07'},{day:'2026-04-29'},{rate:0},{rate:NaN},{day:'bad'}])
   assert.equal(f(2,'USD','CNY',opts),'USD 2.00');
 assert.equal(money(null,'USD',{},'zh-CN',now),'');assert.equal(referenceValid(7,'2026-02-31',now),false);
});
test('resets belong to the observed window and never spill into an explicitly unknown window', () => {
  const row = {
    quota_window: 'five_hour', status: 'live', age_seconds: 5, seconds_remaining: 60,
    remaining_percent: 18, resets_at: '2026-12-30T08:00:00Z',
    windows: {seven_day: {state: 'known', remaining_percent: 55, fresh: true, resets_at: '2027-01-03T08:00:00Z'}},
  };
  assert.equal(reading(row, 'five_hour').resetsAt, row.resets_at);
  assert.equal(reading(row, 'seven_day').resetsAt, row.windows.seven_day.resets_at);
  row.windows.five_hour = {state: 'unknown'};
  assert.deepEqual(reading(row, 'five_hour'), {});
});
