// SPDX-License-Identifier: AGPL-3.0-only
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const catalog = require('../../internal/web/static/pet-personalities.js');

const knownConditions = new Set([
  'claude', 'lowCny', 'night', 'offPeak', 'peak', 'morning', 'noon',
  'evening', 'taskDone', 'taskError', 'quotaReset', 'encounter'
]);
const nonempty = text => typeof text === 'string' && text.trim().length > 0;
const validateLine = ({text, when}) => nonempty(text) && (when === undefined || knownConditions.has(when));

test('each of eight personas has unique signature and daydream actions and six or more lines', () => {
  const {characters} = catalog;
  assert.deepEqual(Object.keys(characters), ['deepseek','gpt','claude','gemini','kimi','glm','qwen','grok']);
  const ids = new Set();
  for (const persona of Object.values(characters)) {
    assert.ok(nonempty(persona.name));
    for (const value of [persona.action, persona.daydream]) {
      assert.match(value.id, /^[a-z][a-z-]*$/);
      assert.ok(nonempty(value.label));
      assert.ok(!ids.has(value.id), value.id);
      ids.add(value.id);
    }
    assert.ok(persona.lines.length >= 6);
    assert.ok(persona.lines.every(validateLine));
    assert.equal(new Set(persona.lines.map(x => x.text)).size, persona.lines.length);
  }
});

test('DeepSeek preserves supplied examples and exact gating keys', () => {
  const lines = new Map(catalog.characters.deepseek.lines.map(x => [x.text, x.when]));
  for (const key of ['哦鲸鲸', '大白饭...好吃...', 'DeepDeep']) {
    assert.ok(lines.has(key));
    assert.equal(lines.get(key), undefined);
  }
  assert.equal(lines.get('Claude会在干什么呢'), 'claude');
  assert.equal(lines.get('要没白饭了....'), 'lowCny');
  assert.equal(lines.get('DeepSleep'), 'night');
  assert.equal(lines.get('梁圣...是个内行'), 'offPeak');
  assert.equal(lines.get('好贵...'), 'peak');
});

test('50 unique general lines, 20 two-sided exchanges, and 10 gated event lines', () => {
  const {randomLines, encounters, eventLines} = catalog;
  assert.equal(randomLines.length, 50);
  assert.equal(new Set(randomLines).size, 50);
  assert.ok(randomLines.every(nonempty));
  assert.equal(encounters.length, 20);
  assert.ok(encounters.every(x => x.length === 2 && x.every(nonempty)));
  assert.equal(new Set(encounters.flat()).size, 40);
  assert.equal(eventLines.length, 10);
  assert.ok(eventLines.every(x => validateLine(x) && x.when));
  assert.equal(new Set(eventLines.map(x => x.when)).size, 10);
});

test('publishes the same catalog to the standalone browser global', () => {
  const window = {document: {}};
  const script = fs.readFileSync(require.resolve('../../internal/web/static/pet-personalities.js'), 'utf8');
  vm.runInNewContext(script, {window});
  assert.equal(JSON.stringify(window.OrbitPetPersonalities), JSON.stringify(catalog));
});

test('v3 preserves the three supplied quotes at their local time windows', () => {
  const {matches} = require('../../internal/web/static/pet-actor-state.js');
  for (const [actor, quote, gate, within, outside] of [
    ['kimi', '唔，该睡觉了... 晚上叫我', 'morning', 480, 1200],
    ['gpt', '今天天气真好，不过这不代表剩余时间没有变化', 'noon', 720, 540],
    ['gemini', '晚上了哦！看看看 看到双子座了没 这就是我喵！', 'evening', 1200, 720]
  ]) {
    assert.equal(catalog.characters[actor].lines.find(x => x.text === quote)?.when, gate);
    assert.ok(matches(gate, {localMinutes: within}, 0));
    assert.equal(matches(gate, {localMinutes: outside}, 0), false);
  }
  assert.equal(Object.values(catalog.characters).reduce((n, c) => n + c.lines.length, 0), 111);
});
