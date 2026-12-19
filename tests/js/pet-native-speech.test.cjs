// SPDX-License-Identifier: AGPL-3.0-only
const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const root=path.resolve(__dirname,'../..'),catalog=require(root+'/internal/web/static/pet-personalities.js'),native=require(root+'/internal/desktoppet/speech_catalog.json');
test('native ships exactly the dashboard unconditional dialogue and exact digest identities, never time or account claims',()=>{
  const src=fs.readFileSync(root+'/internal/web/static/pet-actors.js','utf8');
  const digests=Object.fromEntries([...src.matchAll(/"([a-f0-9]{64})": "([a-z]+)"/g)].map(m=>[m[1],m[2]]));
  assert.deepEqual(native.digests,digests);assert.deepEqual(native.generic,catalog.randomLines);
  assert.deepEqual(native.lines,Object.fromEntries(Object.entries(catalog.characters).map(([k,v])=>[k,v.lines.filter(x=>!x.when).map(x=>x.text)])));
});
test('manual gait samples both legs and returns to stationary rest when roaming is off',()=>{
  const m=require(root+'/internal/web/static/pet-motion.js'),s=m.newMotion();m.preview(s,1000,1040);
  const frames=Array.from({length:16},(_,i)=>Math.floor(16*m.sample(s,1000+65*i,false).phase));assert.deepEqual(frames,Array.from({length:16},(_,i)=>i));
  assert.equal(m.sample(s,2040,false).type,'signature');assert.equal(m.sample(s,3640,false).type,'sit');
  assert.equal(m.sample(s,4000,false).type,'sit');
});
