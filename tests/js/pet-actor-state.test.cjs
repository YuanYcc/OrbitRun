// SPDX-License-Identifier: AGPL-3.0-only
const {test} = require('node:test');
const assert = require('node:assert/strict');
const {create, matches, ACTIONS} = require('../../internal/web/static/pet-actor-state.js');

const catalog = {
  characters: {
    deepseek: {lines: [{text: '哦鲸鲸'}, {text: '要没白饭了....', when: 'lowCny'}], action: {id: 'whale-wave'}, daydream: {id: 'whale-dream'}},
    claude: {lines: [{text: '折个纸角'}], action: {id: 'paper-fold'}, daydream: {id: 'paper-nap'}}
  }, randomLines: ['一起散步吗'], encounters: [['嗨', '嗨呀'], ['走这边', '好']],
  eventLines: [{text: '天黑了', when: 'night'}, {text: '并排走！', when: 'encounter'}]
};

test('three taps speak; fourth starts a precise 1-second lock; quota is separate', () => {
  const engine = create({catalog, random: () => 0});
  const one = engine.tap('deepseek', {localMinutes: 600}, 100);
  assert.deepEqual(one, {id: 'deepseek', kind: 'thought', text: '哦鲸鲸', action: 'daydream', actionId: 'whale-dream', until: 1700});
  assert.equal(engine.quota('deepseek').available, false);
  assert.equal(engine.tap('deepseek', {}, 400).kind, 'thought');
  assert.equal(engine.tap('deepseek', {}, 900).kind, 'thought');
  const lock = engine.tap('deepseek', {}, 1000);
  assert.equal(lock.kind, 'cooldown');
  assert.equal(lock.text, '别摸啦！');
  assert.equal(lock.until, 2000);
  assert.equal(engine.tap('deepseek', {}, 1999).kind, 'blocked');
  assert.equal(engine.snapshot('deepseek', 1999).cooldownUntil, 2000);
  assert.equal(engine.tap('deepseek', {}, 2000).kind, 'thought');
  assert.equal(engine.tap('deepseek', {}, 2010).kind, 'thought');
  assert.equal(engine.tap('deepseek', {}, 2011).kind, 'thought');
  assert.equal(engine.tap('deepseek', {}, 2012).kind, 'cooldown');
});

test('tap burst excludes exact boundary and actors have independent state', () => {
  const e = create({catalog, random: () => 0});
  [0, 120, 250].forEach((t) => e.tap('claude', {}, t));
  assert.equal(e.tap('deepseek', {}, 251).kind, 'thought');
  assert.equal(e.tap('claude', {}, 1500).kind, 'thought');
  assert.equal(e.tap('claude', {}, 1501).kind, 'cooldown');
  assert.equal(e.tap('deepseek', {}, 1501).kind, 'thought');
});

test('night wraps, outside periods and ambiguous balances never activate triggers', () => {
  for (const localMinutes of [1320, 1439, 0, 329]) assert.equal(matches('night', {localMinutes}, 0), true);
  for (const localMinutes of [330, 1319]) assert.equal(matches('night', {localMinutes}, 0), false);
  assert.equal(matches('lowCny', {balance: {amount: 4.99, currency: 'CNY'}}, 0), true);
  for (const balance of [null, {amount: '3', currency: 'CNY'}, {amount: 3, currency: 'USD'}, {amount: 5, currency: 'CNY'}, {amount: -1, currency: 'CNY'}, {amount: NaN, currency: 'CNY'}]) {
    assert.equal(matches('lowCny', {balance}, 0), false);
  }
  assert.equal(matches('claude', {claudeInstalled: true}, 0), true);
  assert.equal(matches('claude', {claudeInstalled: 'yes'}, 0), false);
  assert.equal(matches('peak', {}, 0), false);
  assert.equal(matches('offPeak', {offPeak: true, peak: true}, 0), false);
  assert.equal(matches('offPeak', {offPeak: true}, 0), true);
  assert.equal(matches('made-up', {choice: true}, 0), false);
  const e = create({catalog, random: () => 0});
  assert.equal(e.tap('deepseek', {localMinutes: 600, balance: {amount: 3, currency: 'CNY'}}, 0).text, '要没白饭了....');
  assert.equal(e.tap('claude', {localMinutes: 1320}, 0).text, '天黑了');
});

test('quota shows only explicit trusted numeric quantities; zero is valid', () => {
  const e = create({catalog, random: () => 0});
  assert.deepEqual(e.quota('deepseek', {quota: {remainingPercent: 0}, balance: {amount: 0, currency: 'CNY'}}),
    {id: 'deepseek', kind: 'quota', available: true, remainingPercent: 0, balance: {amount: 0, currency: 'CNY'}});
  assert.equal(e.quota('deepseek', {quota: {remainingPercent: '9'}, balance: {amount: 0, currency: '¥'}}).available, false);
});

test('canonical encounters emit once per boundary, assign two lines and enforce cooldown', () => {
  const e = create({catalog, random: () => 0, encounterCooldownMs: 6000});
  const first = e.encounter('deepseek', 'claude', true, {localMinutes: 550}, 0);
  assert.deepEqual(first.ids, ['claude', 'deepseek']);
  assert.deepEqual(first.lines.map(({id, text, actionId}) => [id, text, actionId]),
    [['claude', '嗨', 'paper-fold'], ['deepseek', '嗨呀', 'whale-dream']]);
  assert.equal(e.encounter('claude', 'deepseek', true, {}, 1), null);
  e.encounter('claude', 'deepseek', false, {}, 400);
  assert.equal(e.encounter('claude', 'deepseek', true, {}, 500), null);
  assert.equal(e.encounter('claude', 'deepseek', true, {}, 7000), null);
  e.encounter('claude', 'deepseek', false, {}, 7001);
  const next = e.encounter('claude', 'deepseek', true, {}, 7002);
  assert.deepEqual(next.lines.map((entry) => entry.text), ['走这边', '好']);
  assert.equal(e.encounter('claude', 'claude', true, {}, 9000), null);
});

test('custom lines are sanitized, capped, deduplicated and local', () => {
  const e = create({catalog, random: () => 0});
  const lines = e.setCustomLines('claude', ['\u202e 夜晚  来了 ', '\u0001', '夜晚 来了', '鲸'.repeat(120), ...Array.from({length: 30}, (_, i) => '台词' + i)]);
  assert.deepEqual(lines.slice(0, 2), ['夜晚 来了', '鲸'.repeat(100)]);
  assert.equal(lines.length, 24);
  assert.deepEqual(e.snapshot('deepseek', 0).custom, []);
});

test('AI requires explicit opt-in and intent and can only select six fixed actions', () => {
  const e = create({catalog, random: () => 0.999});
  assert.deepEqual(ACTIONS, ['idle', 'walk', 'daydream', 'signature', 'finished', 'error']);
  assert.equal(e.applyAI('claude', 'signature', {enabled: true}), null);
  assert.equal(e.applyAI('claude', 'signature', {intent: true}), null);
  assert.equal(e.applyAI('claude', {command: 'signature'}, {enabled: true, intent: true}), null);
  assert.equal(e.applyAI('claude', 'arbitrary', {enabled: true, intent: true}), null);
  assert.deepEqual(e.applyAI('claude', 'signature', {enabled: true, intent: true, at: 100}), {id: 'claude', kind: 'ai-action', action: 'signature', actionId: 'paper-fold', until: 1700});
  assert.equal(e.snapshot('claude', 1700).action, 'idle');
  assert.equal(e.randomAction('claude', 1800).actionId, 'paper-fold');
});

test('five exclusive pair pools keep the speaker when slots are swapped and never bleed into other pairs', () => {
  const canon = require('../../internal/web/static/pet-personalities.js');
  const engine = require('../../internal/web/static/pet-actor-state.js');
  const ex = Object.entries(canon.specialEncounters);
  assert.equal(ex.length, 5);
  for (const [key, entries] of ex) {
    const [a,b] = key.split('|');
    assert.equal(entries.length,2);
    const controller=engine.create({catalog:canon,random:()=>0,encounterCooldownMs:0});
    const first=controller.encounter(b,a,true,{},0);
    assert.equal(first.special,true);
    assert.deepEqual(Object.fromEntries(first.lines.map(l=>[l.id,l.text])),entries[0]);
    assert.equal(controller.encounter(a,b,true,{},3000),null);
    controller.encounter(a,b,false,{},3001);
    const again=controller.encounter(a,b,true,{},3002);
    assert.deepEqual(Object.fromEntries(again.lines.map(l=>[l.id,l.text])),entries[1]);
  }
  const other=engine.create({catalog:canon,random:()=>0}).encounter('qwen','gpt',true,{},0);
  assert.equal(other.special,false);
  assert.deepEqual(other.lines.map(l=>l.text),canon.encounters[0]);
});

test('rare nighttime refill needs verified reset and >=80% on the same pet, then still uses an 8% draw', () => {
  const canon = require('../../internal/web/static/pet-personalities.js');
  const engine = require('../../internal/web/static/pet-actor-state.js');
  const a='deepseek', b='gemini';
  const fixture=(random, localMinutes, participants)=>{
    const controller=engine.create({catalog:canon,random});
    return controller.encounter(b,a,true,{localMinutes,participants},0);
  };
  const good={[b]:{quotaReset:true,quota:{remainingPercent:80}}};
  const hit=fixture(()=>0,1320,good);
  assert.equal(hit.rare,'night-refill');
  assert.equal(hit.lines.find(l=>l.id===b).text,canon.rareEncounters[0].exchanges[0].refilled);
  assert.equal(fixture(()=>0,330,good).rare,null);
  assert.equal(fixture(()=>0,1320,{[b]:{quotaReset:true},[a]:{quota:{remainingPercent:100}}}).rare,null);
  assert.equal(fixture(()=>0,1320,{[b]:{quota:{remainingPercent:80}}}).rare,null);
  assert.equal(fixture(()=>0.09,1320,good).rare,null);
  assert.equal(fixture(()=>0,1320,{[b]:{quotaReset:true,quota:{remainingPercent:79.9}}}).rare,null);
});

test('head taps keep personal voice below the shared rarity threshold', () => {
  const canon=require('../../internal/web/static/pet-personalities.js');
  const base={localMinutes:900};
  const want=new Set(canon.characters.gpt.lines.filter(x=>!x.when).map(x=>x.text));
  const pool=new Set(canon.randomLines);
  assert.ok(want.has(create({catalog:canon,random:()=>0.17}).tap('gpt',base,0).text));
  assert.ok(pool.has(create({catalog:canon,random:()=>0.18}).tap('gpt',base,0).text));
});

test('journal unlocks are very rare, first-tap/actual-encounter only, and never duplicate', () => {
  const canon = require('../../internal/web/static/pet-personalities.js');
  const engine = require('../../internal/web/static/pet-actor-state.js');
  const e=engine.create({catalog:canon,random:()=>0});
  assert.equal(e.tap('deepseek',{localMinutes:1320},0).badge.code,'night-knock');
  assert.equal(e.tap('deepseek',{localMinutes:1320},100).badge,undefined);
  assert.equal(e.tap('deepseek',{localMinutes:1320},60001).badge,undefined);
  assert.equal(e.tap('gpt',{localMinutes:600},0).badge.code,'hour-knock');
  assert.equal(e.encounter('claude','deepseek',true,{demo:true},70000).badge,undefined);
  e.encounter('deepseek','claude',false,{},70001);
  assert.equal(e.encounter('deepseek','claude',true,{},80000).badge.code,'duet-meeting');
  assert.equal(e.encounter('deepseek','claude',true,{},260000),null);
  const low=engine.create({catalog:canon,random:()=>.006});
  assert.equal(low.tap('kimi',{localMinutes:1320},0).badge,undefined);
  const order=[.26,.0024];
  const walk=engine.create({catalog:canon,random:()=>order.shift()??.26});
  assert.equal(walk.randomAction('kimi',0).badge.code,'lucky-walk');
  assert.equal(walk.randomAction('kimi',300001).badge,undefined);
});

test('exact-match pair still falls back to the shared dialogue 94% of the time', () => {
  const canon=require('../../internal/web/static/pet-personalities.js');
  const first = r => create({catalog:canon,random:()=>r}).encounter('grok','gpt',true,{localMinutes:750},0);
  assert.equal(first(.059).special,true);
  assert.equal(first(.06).special,false);
  assert.equal(first(.99).special,false);
  assert.ok(canon.encounters.some(pair=>pair.every((line,i)=>line===first(.06).lines[i].text)));
});
