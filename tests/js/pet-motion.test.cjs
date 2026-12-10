// SPDX-License-Identifier: AGPL-3.0-only
const {test}=require('node:test');
const assert=require('node:assert/strict');
const M=require('../../internal/web/static/pet-motion.js');
test('natural rest is longer than a short walk and reset returns immediately to sitting',()=>{
 const m=M.newMotion(), s=t=>M.sample(m,t,true,()=>0);
 assert.equal(s(0).type,'sit');assert.equal(s(19999).type,'sit');assert.equal(s(20000).type,'walk');
 assert.equal(s(22700).type,'sit');
 M.stop(m);assert.equal(M.sample(m,25000,false).type,'sit');
});
test('explicit signature plays for 1.6s without autoplay then clears to an exact stationary pose',()=>{
 const m=M.newMotion();M.preview(m,1000);
 assert.equal(M.sample(m,1400,false).type,'signature');assert.notDeepEqual(M.angles('claude',.25),M.angles('deepseek',.25));
 assert.equal(M.sample(m,2600,false).type,'sit');assert.equal(m.manual,null);
 assert.deepEqual(M.angles('claude',1).map(x=>Math.abs(x)),[0,0]);
 M.preview(m,2700);M.stop(m);assert.equal(M.sample(m,2750,true).type,'sit');
});
