// SPDX-License-Identifier: AGPL-3.0-only
const {test} = require('node:test');
const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {runInNewContext} = require('node:vm');
const {join} = require('node:path');

test('Agent comparison distinguishes recent, stale, exhausted and missing samples', async () => {
  const toggle = {value: '20', addEventListener(name, fn) { this[name] = fn; }};
  const list = {querySelectorAll: () => [], addEventListener(name, fn) { this[name] = fn; }};
  const summary = {};
  const elements = {'agent-min-remaining': toggle, 'agent-list': list, 'agent-compare-summary': summary};
  const fresh = {windows:{seven_day:{state:'known',fresh:true,remaining_percent:30,observed_at:'2026-01-01T12:00:00Z'}},name: 'Fresh <agent>', last_updated:'2026-01-02T12:00:00Z', remaining_percent: 20, age_seconds: 900, status: 'live', seconds_remaining: 3600, quota_window: 'five_hour'};
  const rows = [fresh, {...fresh, name: 'Stale', age_seconds: 901, remaining_percent: 99},
    {...fresh, name: 'Missing reset', seconds_remaining: null},
    {...fresh, name: 'Exhausted', remaining_percent: 0}, {name: 'No sample'}];
  const requests = [];
  runInNewContext(readFileSync(join(__dirname,'../../internal/web/static/v1.js'), 'utf8'), {
    Event: class {},window: {OrbitAgentReadings:require("../../internal/web/static/agent-readings.js"),addEventListener() {},dispatchEvent() {}},
    document: {getElementById(id) { return elements[id]; }},
    fetch(url) {
      requests.push(url);
      return Promise.resolve({ok: true, json: () => Promise.resolve({agents: rows})});
    }
  });
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(requests, ['api/v1/agents']);
  assert.equal(summary.textContent, '1 meet the threshold · 2 comparable · 3 unknown');
  assert.match(list.innerHTML, /Fresh &lt;agent&gt;/);
  assert.match(list.innerHTML, /7-day window/);
  for (const stamp of [fresh.last_updated, fresh.windows.seven_day.observed_at]) {
    assert.ok(list.innerHTML.includes('Stored platform reading · Recorded: ' +
      new Date(stamp).toLocaleString().replace(/&/g, '&amp;')), 'uses the window-specific recorded time');
  }
  toggle.value = '0';
  toggle.input();
  assert.equal(summary.textContent, '1 meet the threshold · 2 comparable · 3 unknown');
  toggle.value = '101';
  toggle.input();
  assert.equal(summary.textContent, 'Enter a percentage from 0 to 100.');
  assert.equal(requests.length, 1, 'typing must not call providers or reload the API');
});

test('empty data, dashboard auth, backend and network failures are distinct',async()=>{
  const cases=[
    [()=>({ok:true,json:async()=>({agents:[]})}),/No recorded quota rows/],
    [()=>({ok:false,status:401}),/Dashboard session expired/],
    [()=>({ok:false,status:403}),/Dashboard session expired/],
    [()=>({ok:false,type:'opaqueredirect'}),/Dashboard session expired/],
    [()=>({ok:false,status:503}),/Local quota service failed/],
    [()=>({ok:true,json:async()=>{throw Error('corrupt');}}),/Invalid quota response/],
    [()=>({ok:true,json:async()=>({agents:'no'})}),/Invalid quota response/],
    [()=>{throw Error('offline');},/Could not reach the local quota service/],
  ];
  for(const [respond,expected] of cases){
    const summary={},list={querySelectorAll:()=>[],addEventListener(){},replaceChildren(){this.innerHTML='';}};
    const elements={'agent-min-remaining':{value:'20',addEventListener(){}},'agent-list':list,'agent-compare-summary':summary};
    runInNewContext(readFileSync(join(__dirname,'../../internal/web/static/v1.js'),'utf8'),{
      Event:class{},window:{OrbitAgentReadings:require("../../internal/web/static/agent-readings.js"),addEventListener(){},dispatchEvent(){}},
      document:{getElementById:id=>elements[id]},fetch:async()=>respond()
    });
    await new Promise(setImmediate);
    assert.match(summary.textContent,expected);
    assert.equal(list.innerHTML,'');
  }
});
