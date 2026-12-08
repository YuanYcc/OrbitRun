// SPDX-License-Identifier: AGPL-3.0-only
(function (global) {
  'use strict';
  const area=document.getElementById('pet-actors');
  if(!area || !global.OrbitPetPersonalities || !global.OrbitPetState || !global.OrbitPetContext || !global.OrbitPetMotion)return;
  const catalog=global.OrbitPetPersonalities, bridge=global.OrbitPetContext, motion=global.OrbitPetMotion;
  const state=global.OrbitPetState.create({catalog,encounterCooldownMs:12000});
  const locale={
    en:{none:'One pet only',head:'Tap {name} on the head',quota:'View quota',unknown:'No confirmed quota',percent:'{n}% remaining',balance:'DSH account wallet: ¥{n} (not a subscription quota)',packError:'Could not open this pet pack.',ready:'Loaded {name}',choose:'Select a character',sample:'Add a second pet first.',noPair:'This pair has no exclusive dialogue.',playing:'Playing signature',done:'Seated',legacy:'This older pack has only walking frames. Signature previews use the built-in character.'},
    zh:{none:'不显示第二只',head:'点一下{name}的头',quota:'查看额度',unknown:'暂无已确认的额度',percent:'剩余 {n}%',balance:'DSH 钱包余额：¥{n}（不是订阅额度）',packError:'桌宠包打不开，请检查格式。',ready:'已导入 {name}',choose:'选择角色',sample:'先选第二只桌宠。',noPair:'这对没有专属对白。',playing:'正在播放专属动作',done:'已回到坐姿',legacy:'这个旧包只有行走帧。预览专属动作时用内置角色。'}
  };
  const templ=(key,params={})=>(locale[(document.documentElement.lang||'en').startsWith('zh')?'zh':'en'][key]||key).replace(/\{(\w+)\}/g,(_,k)=>params[k]??'');
  const symbols={deepseek:['◒','♨','#457ed5'],gpt:['◇','▤','#8875c7'],claude:['❑','◉','#c17854'],gemini:['✧','⁕','#8f71dc'],kimi:['☾','◐','#6787c9'],glm:['▥','◇','#697d88'],qwen:['❀','❀','#576cd0'],grok:['⟐','♢','#a57d50']};
  const pref='orbitrun.pet-preview.v1';
  let prefs={selection:['deepseek',''],custom:{},badges:[]};
  try {
    const copy=JSON.parse(localStorage.getItem(pref));
    if(copy && Array.isArray(copy.selection) && copy.custom && typeof copy.custom==='object')prefs={selection:copy.selection.slice(0,2),custom:copy.custom,badges:Array.isArray(copy.badges)?copy.badges.slice(0,100):[]};
  }catch(_){}
  const known=id=>typeof id==='string'&&Object.prototype.hasOwnProperty.call(catalog.characters,id);
  const input=(s)=>area.querySelector(s);
  const progress=input('[data-pet-progress]');
  const track=input('[data-pet-track]');
  const stage=input('[data-pet-roam]');
  const declared=input('[data-pet-official-tariff]');
  const customize=input('[data-pet-custom-role]');
  const lines=input('[data-pet-custom-lines]');
  const saved=input('[data-pet-custom-saved]');
  const reduced=matchMedia('(prefers-reduced-motion: reduce)');
  const displays=[...area.querySelectorAll('[data-pet-slot]')].map((box,i)=>({
      i,box,id:'',choice:box.querySelector('select'),avatar:box.querySelector('[data-pet-avatar]'),
      head:box.querySelector('[data-pet-head]'), bubble:input('[data-pet-speech="'+i+'"]'),
      tail:area.querySelectorAll('.pet-bubble-tails path')[i], rig:box.querySelector('[data-pet-rig]'),
      legs:box.querySelectorAll('[data-pet-legs] path'), arm:box.querySelector('[data-pet-arm]'),
      elbow:box.querySelector('[data-pet-elbow]'), status:box.querySelector('[data-pet-motion-label]'), figure:box.querySelector('.pet-figure'),
      canvas:box.querySelector('canvas'), file:box.querySelector('input'), pack:null, sheet:null,
      pos:i?70:30,dir:i?-1:1, line:'', bubbleUntil:0, loadSeq:0, frame:-1, motion:motion.newMotion()
  }));
  let agentRows=[], resets={}, readAt=0, requested=null, animation=0, idleWake=0, last=0, lastDraw=0;
  // No perpetual polling. Load only the local app's existing aggregate view
  // when the user opens this preview or uses a tap; never make provider calls.
  async function refresh() {
    if (Date.now()-readAt<35000||requested||area.dataset.offline==='true')return;
    const base=document.querySelector('meta[name=base-path]')?.content || '';
    if(!/^\/(?!\/)/.test(base)&&base!=='')return;
    readAt=Date.now();
    requested=fetch(base+'/api/v1/agents',{credentials:'same-origin',cache:'no-store',headers:{'X-Requested-With':'soundingline'}})
      .then(r=>r.ok?r.json():null).then(r=>{
        const fresh=Array.isArray(r?.agents)?r.agents:[];
        resets={...resets,...bridge.resetsBetween(agentRows,fresh)};
        agentRows=fresh;
      })
      .catch(()=>{agentRows=[];}).finally(()=>{requested=null;});
    return requested;
  }
  function ctx(id,at=Date.now()) {return bridge.resolve(agentRows,id,new Date(at),declared.checked,resets);}
  function encounterCtx(a,b,at=Date.now()) {
    return {...ctx(a,at),participants:{[a]:ctx(a,at),[b]:ctx(b,at)}};
  }
  function save(){try{localStorage.setItem(pref,JSON.stringify(prefs));}catch(_){}}
  function options(select,selected,blank) {
    select.replaceChildren();
    if(blank)select.add(new Option(templ('none'),''));
    for(const [id,c] of Object.entries(catalog.characters))select.add(new Option(c.name,id));
    select.value=selected;
  }
  function badgeList() {
    const list=input('[data-pet-badges]');
    list.replaceChildren();
    for(const badge of prefs.badges) {
      if(!badge?.actors?.length || !Array.isArray(badge.actors) || !badge.actors.every(known))continue;
      const meta=catalog.achievements?.[badge.code];
      if(!meta||!Object.prototype.hasOwnProperty.call(catalog.achievements,badge.code))continue;
      const node=document.createElement('li');
      node.textContent=meta.title+' · '+badge.actors.map(id=>catalog.characters[id].name).join(' × ')+' — '+meta.note;
      list.append(node);
    }
  }
  function unlock(out) {
    const badge=out?.badge;
    if(!badge||!catalog.achievements?.[badge.code]||prefs.badges.length>=100)return;
    if(prefs.badges.some(b=>b?.code===badge.code&&Array.isArray(b.actors)&&b.actors.join('|')===badge.actors.join('|')))return;
    prefs.badges.push(badge);save();badgeList();
  }
  function put(d,id) {
    const old=d.id, partner=displays[1-d.i]?.id;
    if(old&&partner&&old!==partner)state.encounter(old,partner,false);
    d.id=id; d.box.querySelector('[data-pet-show-signature]').disabled=!id; d.file.disabled=!id; ++d.loadSeq;d.line='';d.bubbleUntil=0;motion.stop(d.motion);
    d.avatar.hidden=!id;d.bubble.hidden=true;
    d.status.textContent=''; d.pack=null; d.sheet=null; d.frame=-1; d.canvas.hidden=true;d.figure.removeAttribute('hidden');d.figure.removeAttribute('style');
    d.avatar.style.setProperty('--pet-ink',symbols[id]?.[2]||'currentColor');
    d.head.setAttribute('aria-label',templ('head',{name:catalog.characters[id]?.name||''}));
    d.avatar.querySelector('[data-pet-identity]').textContent=catalog.characters[id]?.name||'';
    d.pos=d.i?70:30;d.dir=d.i?-1:1;d.rendered=null;
    schedule();layout();
  }
  function lineResult(result) {
    if(!result)return;
    unlock(result);
    const d=displays.find(x=>x.id===result.id);
    if(!d||result.kind==='blocked')return;
    if(result.text){
      d.line=result.text.replace(/[「」]/g,'');d.bubble.dataset.view='line';d.bubble.textContent=d.line;d.bubble.hidden=false;
      d.bubbleUntil=result.kind==='cooldown'?result.until:Math.max(result.until,Date.now()+4900);
    }
    layout();schedule();
  }
  function quotaFormat(q) {
    if(!q?.available)return templ('unknown');
    const values=[];
    if(q.remainingPercent!==null)values.push(templ('percent',{n:Math.round(q.remainingPercent*10)/10}));
    if(q.balance)values.push(templ('balance',{n:q.balance.amount.toLocaleString(document.documentElement.lang ||'en',{maximumFractionDigits:2})}));
    return values.join(' · ');
  }
  function layout(){
    const width=track.clientWidth,height=track.clientHeight;if(!width||!height)return;
    const actors=displays.filter(d=>d.id).sort((a,b)=>a.pos-b.pos||a.i-b.i);
    for(const d of actors)d.visual=width*d.pos/100;
    if(actors.length===2){
      const [l,r]=actors, sep=Math.min(138,width*.48), limit=Math.min(69,width*.22);
      if(r.visual-l.visual<sep){
        l.visual=Math.max(limit,Math.min(width-limit-sep,(l.visual+r.visual-sep)/2));r.visual=l.visual+sep;
      }
    }
    for(const d of actors)d.avatar.style.left=d.visual+'px';
    const cards=actors.filter(d=>!d.bubble.hidden).map(d=>({d,w:d.bubble.offsetWidth,h:d.bubble.offsetHeight}));
    for(const d of displays)if(!cards.some(x=>x.d===d))d.tail.removeAttribute('d');
    const clamp=(x,a,b)=>Math.max(a,Math.min(b,x)), pad=8,gap=12;
    for(const c of cards)c.left=clamp(c.d.visual-c.w/2,pad,width-pad-c.w);
    if(cards.length===2){
      const [l,r]=cards;
      if(r.left<l.left+l.w+gap){l.left=clamp((l.d.visual+r.d.visual-l.w-r.w-gap)/2,pad,width-pad-l.w-r.w-gap);r.left=l.left+l.w+gap;}
    }
    for(const {d,w,h,left} of cards){
      const head=height-(d.avatar.dataset.state==='sit'?120:145), bottom=height-171;
      const root=clamp(d.visual,left+13,left+w-13);
      const y=Math.max(120,bottom-h);
      d.bubble.style.left=left+'px';d.bubble.style.top=y+'px';
      const edge=y+h-1, x=d.visual;
      d.tail.setAttribute('d','M '+(root-5)+' '+edge+' Q '+root+' '+(edge+11)+' '+x+' '+head+' Q '+(root+8)+' '+(edge+10)+' '+(root+6)+' '+edge+' Z');
      d.tail.classList.toggle('quota',d.bubble.dataset.view==='quota');
    }
  }
  function robot(d,s){
    const stateName=s.type, cycle=s.phase*2*Math.PI;
    const [arm,elbow]=stateName==='signature'?motion.angles(d.id,s.phase):
      stateName==='walk'?[14*Math.sin(cycle),6*Math.sin(cycle)]:[0,0];
    const seat=stateName==='sit'?1:stateName==='signature'?1-Math.sin(Math.PI*s.phase)**.76:0;
    const lift=seat*23, mix=(stand,rest)=>stand+(rest-stand)*seat;
    d.rig.setAttribute('transform','translate(0 '+lift+')');
    d.arm.setAttribute('transform','rotate('+arm+' 73 71)');
    d.elbow.setAttribute('transform','rotate('+elbow+' 83 86)');
    const stride=stateName==='walk'?Math.sin(cycle)*15:0;
    d.legs[0].setAttribute('d','M43 93 '+mix(44,24)+' '+mix(112,99)+' '+(mix(35,24)+stride)+' '+(133-lift-Math.max(0,stride*.35)));
    d.legs[1].setAttribute('d','M65 93 '+mix(64,80)+' '+mix(112,99)+' '+(mix(73,80)-stride)+' '+(133-lift-Math.max(0,-stride*.35)));
  }
  function render(d,s){
    if(!d.id)return;
    const before=d.avatar.dataset.state, phase=s.type==='sit'?0:Math.round(s.phase*96);
    if(d.rendered===s.type+':'+phase+':'+d.dir)return;
    d.rendered=s.type+':'+phase+':'+d.dir;
    d.avatar.dataset.state=s.type;
    if(before!==s.type){
      if(s.type==='signature')d.status.textContent=catalog.characters[d.id].action.label;
      else if(before==='signature'){d.status.textContent=templ('done');if(!displays.some(x=>x.motion.manual))progress.textContent=templ('done');}
    }
    const clip=d.pack?.pose;
    const hasArt=Boolean(d.pack&&d.sheet), useArt=hasArt&&(s.type!=='signature'||clip);
    d.canvas.hidden=!useArt;d.figure.toggleAttribute('hidden',useArt);
    if(!useArt){
      d.figure.style.transform=d.dir<0?'scaleX(-1)':'';
      robot(d,s);return;
    }
    const pack=d.pack;
    const frame=s.type==='walk'?Math.min(pack.walkFrames-1,Math.floor(s.phase*pack.walkFrames)):
      s.type==='signature'?clip.gestureStart+Math.round((clip.gestureCount-1)*Math.sin(Math.PI*s.phase)**2):
      clip?.seat??0;
    if(frame===d.frame&&d.frameDir===d.dir)return;
    d.frame=frame;d.frameDir=d.dir;
    const {width,height,columns}=pack,g=d.canvas.getContext('2d');
    g.setTransform(1,0,0,1,0,0);g.clearRect(0,0,width,height);
    if(d.dir<0)g.setTransform(-1,0,0,1,width,0);
    g.drawImage(d.sheet,(frame%columns)*width,Math.floor(frame/columns)*height,width,height,0,0,width,height);
  }
  function cancelTasks(){
    cancelAnimationFrame(animation);clearTimeout(idleWake);animation=0;idleWake=0;
  }
  function schedule(){
    if(!area.open||document.hidden||animation)return;
    clearTimeout(idleWake);idleWake=0;animation=requestAnimationFrame(loop);
  }
  function loop(t){
    animation=0;
    if(document.hidden||!area.open)return;
    const now=Date.now(), roam=stage.checked&&!reduced.matches;
    if(lastDraw&&t-lastDraw<1000/24){schedule();return;}
    const elapsed=last?Math.min(90,t-last):0;last=t;lastDraw=t;
    let due=Infinity,active=false,walking=false;
    for(const d of displays){
      if(!d.id)continue;
      const sample=motion.sample(d.motion,now,roam);
      if(!d.bubble.hidden){
        if(now>=d.bubbleUntil)d.bubble.hidden=true;
        else due=Math.min(due,d.bubbleUntil);
      }
      if(sample.type==='walk'){
        walking=true;d.pos+=d.dir*elapsed*.0105;
        if(d.pos<13||d.pos>87){d.dir=-d.dir;d.pos=Math.min(87,Math.max(13,d.pos));}
      }
      if(sample.type!=='sit')active=true;
      else if(sample.until)due=Math.min(due,sample.until);
      render(d,sample);
    }
    const [a,b]=displays;
    if(a.id&&b.id){
      const meet=roam&&walking&&Math.abs(a.pos-b.pos)<14;
      const result=state.encounter(a.id,b.id,meet,encounterCtx(a.id,b.id,now),now);
      if(meet){if(a.pos<=b.pos){a.dir=-1;b.dir=1;}else{a.dir=1;b.dir=-1;}}
      if(result){unlock(result);for(const entry of result.lines)lineResult(entry);}
    }
    layout();
    if(active)schedule();
    else {last=0;if(Number.isFinite(due)&&!animation)idleWake=setTimeout(schedule,Math.max(10,due-now));}
  }
  function stopAll(){
    stage.checked=false;for(const d of displays)motion.stop(d.motion);
    last=0;lastDraw=0;cancelTasks();schedule();
  }
  function onVisibility(){
    cancelTasks();last=0;lastDraw=0;
    if(area.open&&!document.hidden){void refresh();schedule();}
    else for(const d of displays)motion.stop(d.motion);
  }
  function play(d){
    if(!d.id)return;
    motion.preview(d.motion,Date.now());d.rendered=null;
    progress.textContent=templ('playing');schedule();
  }
  function bitmap(png) {
    return new Promise((resolve,reject)=>{
      const read=new FileReader();read.onerror=reject;
      read.onload=()=>{const img=new Image();img.onload=()=>resolve(img);img.onerror=reject;img.src=read.result;};
      read.readAsDataURL(new Blob([png],{type:'image/png'}));
    });
  }
  for(const d of displays) {
    const preferred=prefs.selection[d.i];
    options(d.choice,known(preferred)?preferred:d.i?'':'deepseek',Boolean(d.i));
    if(d.i && d.choice.value===displays[0].id)d.choice.value='';
    put(d,d.choice.value);
    d.choice.addEventListener('change',()=>{
      if(d.choice.value&&d.choice.value===displays[1-d.i].id){
        if(d.i)d.choice.value='';
        else{displays[1].choice.value='';prefs.selection[1]='';put(displays[1],'');}
      }
      prefs.selection[d.i]=d.choice.value;save();put(d,d.choice.value);
    });
    d.head.addEventListener('click',()=>{
      if(!d.id)return;
      void refresh();
      lineResult(state.tap(d.id,ctx(d.id)));
    });
    d.bubble.addEventListener('click',async()=>{
      const current=d.id, original=d.line;
      if(!current||d.bubble.hidden||!original)return;
      await refresh();if(d.id!==current||d.line!==original||d.bubble.hidden)return;
      const isQuota=d.bubble.dataset.view==='quota';
      d.bubble.textContent=isQuota ? original : quotaFormat(state.quota(current,ctx(current)));
      d.bubble.dataset.view=isQuota?'line':'quota';
      d.bubbleUntil=Date.now()+5000;layout();schedule();
    });
    d.box.querySelector('[data-pet-show-signature]').addEventListener('click',()=>play(d));
    d.file.addEventListener('change',async()=>{
      const selected=d.file.files?.[0],token=++d.loadSeq,role=d.id;
      d.file.value='';if(!role||!selected)return;
      try{
        if(!global.OrbitPetPack||selected.size>global.OrbitPetPack.limit)throw Error();
        const next=global.OrbitPetPack.openPack(new Uint8Array(await selected.arrayBuffer()));
        const img=await bitmap(next.png);if(token!==d.loadSeq||role!==d.id)return;
        d.pack=next;d.sheet=img;d.canvas.width=next.width;d.canvas.height=next.height;
        d.frame=-1;d.rendered=null;d.status.textContent=next.pose?templ('ready',{name:next.name}):templ('legacy');schedule();
      }catch(_){if(token===d.loadSeq)d.status.textContent=templ('packError');}
    });
  }
  for(const id of Object.keys(catalog.characters))state.setCustomLines(id,Array.isArray(prefs.custom[id])?prefs.custom[id]:[]);
  const edit=()=>{lines.value=(Array.isArray(prefs.custom[customize.value])?prefs.custom[customize.value]:[]).join('\n');saved.hidden=true;};
  options(customize,'deepseek',false);customize.addEventListener('change',edit);edit();
  input('[data-pet-save-lines]').addEventListener('click',()=>{
    const id=customize.value; if(!known(id))return;
    prefs.custom[id]=state.setCustomLines(id,lines.value);
    lines.value=prefs.custom[id].join('\n');save();saved.hidden=false;
  });
  function demo(only){
    const [a,b]=displays;
    if(!a.id||!b.id){progress.textContent=templ('sample');return;}
    const id=[a.id,b.id].sort().join('|');
    if(only&&!catalog.specialEncounters[id]?.length){progress.textContent=templ('noPair');return;}
    const c=only?{...catalog,encounters:[],rareEncounters:[]}:catalog;
    const demoState=global.OrbitPetState.create({catalog:c});
    const result=demoState.encounter(a.id,b.id,true,{...encounterCtx(a.id,b.id),demo:true});
    if(!result)return;
    for(const entry of result.lines)lineResult(entry);
    if(only){play(a);play(b);}
  }
  input('[data-pet-try-encounter]').addEventListener('click',()=>demo(false));
  input('[data-pet-exclusive]').addEventListener('click',()=>demo(true));
  input('[data-pet-stop]').addEventListener('click',()=>{stopAll();progress.textContent=templ('done');});
  stage.addEventListener('change',()=>{if(!stage.checked)stopAll();else schedule();});
  reduced.addEventListener?.('change',()=>{if(reduced.matches){for(const d of displays)if(!d.motion.manual)motion.stop(d.motion);}schedule();});
  if(typeof ResizeObserver==='function')new ResizeObserver(layout).observe(track);
  badgeList();
  area.addEventListener('toggle',onVisibility);
  onVisibility();
  document.addEventListener('visibilitychange',onVisibility);
  track.addEventListener('keydown',e=>{if(e.key==='Escape'){for(const d of displays){d.bubble.hidden=true;}layout();}});
}(window));
