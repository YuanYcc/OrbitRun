// SPDX-License-Identifier: AGPL-3.0-only
(function (root,factory) {
  const value=factory();
  if(typeof module==='object'&&module.exports)module.exports=value;
  else root.OrbitPetMotion=value;
}(typeof globalThis==='object'?globalThis:this,function(){
  'use strict';
  const DURATION=1600;
  const profiles={
    deepseek:[-49,32,.74],claude:[-30,58,.62],gpt:[-60,21,.43],gemini:[-73,14,.28],
    kimi:[-26,50,.80],glm:[-48,41,.54],qwen:[-34,24,.67],grok:[-72,26,.47]
  };
  const randomRange=(a,b,random)=>a+(b-a)*Math.min(1,Math.max(0,random()));
  function newMotion(){return {manual:null,activity:'sit',next:0};}
  function preview(m,now,approach=0){m.manual={start:now,approach,end:now+approach+DURATION};return m.manual;}
  function stop(m){m.manual=null;m.activity='sit';m.next=0;}
  function sample(m,now,roam,random=Math.random){
    if(m.manual&&now<m.manual.end){const t=now-m.manual.start;if(t<m.manual.approach)return {type:'walk',until:m.manual.end,phase:t/m.manual.approach,approach:true};return {type:'signature',until:m.manual.end,phase:(t-m.manual.approach)/DURATION};}
    if(m.manual){
      // A manual demo always ends in a visible rest, not an immediate walk.
      stop(m);
    }
    if(!roam){stop(m);return {type:'sit',until:0,phase:0};}
    if(!m.next)m.next=now+randomRange(20000,34000,random);
    if(now>=m.next){
      m.activity=m.activity==='sit'?'walk':'sit';
      const duration=m.activity==='walk'?randomRange(2700,4700,random):randomRange(20000,34000,random);
      m.next=now+duration;
      if(m.activity==='walk')m.walkStart=now;
    }
    return {type:m.activity,until:m.next,phase:m.activity==='walk'?(now-m.walkStart)%1060/1060:0};
  }
  function angles(role,t){
    const [arm,elbow,hold]=profiles[role]||profiles.deepseek;
    const u=Math.max(0,Math.min(1,t));
    const v=u<hold?u/hold:(1-u)/(1-hold);
    const e=(1-Math.cos(Math.PI*v))*.5;
    return [arm*e,elbow*e];
  }
  return Object.freeze({newMotion,preview,stop,sample,angles});
}));
