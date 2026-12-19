// SPDX-License-Identifier: AGPL-3.0-only
(function (global) {
  'use strict';
  const area=document.getElementById('pet-actors');
  if(!area || !global.OrbitPetPersonalities || !global.OrbitPetState || !global.OrbitPetContext || !global.OrbitPetMotion)return;
  const catalog=global.OrbitPetPersonalities, bridge=global.OrbitPetContext, motion=global.OrbitPetMotion;
  // Legacy official HD and source-native packs: trust exact bytes, never labels or names.
  const shipped={
  "2de296629d0b41585be1650ca0d8002d8ddeed70788305419376c4e3e6c410e5": "claude",
  "30e03b15b67b461c19419f29c8217f5f2dd16604e1ff57ce80b4eef7e3eedd5f": "claude",
  "61e74d5bbced639effb23169ae51952378ae8a184464fb78777b1909dc0148c8": "deepseek",
  "59fbf2cea3cfec49e3fca91dc6137ecf39ac8a008e50f0b6527afa0a98bfbc68": "deepseek",
  "9f51ead8bd0379ebae54ddb46f06546eea3bdcde0e5f9d4a9a0d024135beffa3": "gemini",
  "2486ed940fa59a0d7cd33912403341c32ded61c284b3a8d69c65f15036fafd93": "gemini",
  "0687a91b69c42718eea62d46ad19899737177c0a07daaee80b7cf6e4447ac872": "glm",
  "655b9c902af5eed4b37d4bc714a57d2626d3b4f85b89e12a634c16f46bdaef80": "glm",
  "7f07e3e2d8029b3ab5490fb53ac4f0781521b37531bc58b80d642ff4a0752127": "gpt",
  "2b70dcb77167c9f24c4874f31ecf6f727a5d737068415ef98b668852779b1815": "gpt",
  "2190a6a44eabea79dc5fe87ea503261a24c10ecbfed260bdc46204aa9d1237aa": "grok",
  "c448769d1e4212db96b869caf8b65fd77f815e8209046237af8e85dbabe36b56": "grok",
  "dc13928bb6b0cd64cddc36f6224f511dc108149d79c62e70bcc9fa2444815e08": "kimi",
  "dbd68082dac1aeb8f3e7b5d0673a872a26ca421cf45b130f02bdc6b6f070b2de": "kimi",
  "c1e9c0ec1f14b429971eea76f46359ba5869c3a003f0534f44d36d1790a81a25": "qwen",
  "03f922770231c559713c864fa7021e8ff8b0b146178ff4f0a16639d58ea4f40b": "qwen",
  "4cad72221d98e2d9aaf8385c231ca34a93bd78396e767cf1fbd1392c6237f533": "claude",
  "d98e17739d2c24db502679b5f0c555a69709bd98d3ea9ccacb5c30fe652f653a": "claude",
  "a04b57d3311e58b59e645716bd3242224782ad7e60ac83cc484664c0736d9b2b": "deepseek",
  "7b54e29157f117a577c2a741a09225c5a919a1799fa1df36b81b0144ae7c8447": "deepseek",
  "dbc25fcb8c155f1a28daa808237c3ad35e434a1f22c5cefb0b00a7d1a1a21ceb": "gemini",
  "1fa33f6a7a184abc5c179f57b43ec0614e0c79da3ee2775e104328cef90e0ff2": "gemini",
  "4079f9665ed7f57b4f7120a9eae4dadeef314defd7503b864bb220c15485ee8b": "glm",
  "e8e460490a5ae451799f04ac43fb9cab66f6bf89a54f26ddd91e40ff811d87a3": "glm",
  "68853577e24b8c773ee280f56a0102619b58674b43b3ee9943709454424d0e54": "gpt",
  "0bac303b7f09a4479fa2c12247fcc60d6c9636e63f27f7972d0968ac2a492e9e": "gpt",
  "f4f4fb3087563d220efcfb58d5b7875522fe14433c608fa1acf6d8193e70d4e4": "grok",
  "d79586d0f390d31b85b9f47ab354992ecee288c6115fa3227e1aaf1dd1070632": "grok",
  "78c8ff2b86f571688442e442486545bc96d7c2a3c423d4201ab1b63ba494cd4a": "kimi",
  "7f401652af99ffcc4129b822bc23a1e84ddc2693ae9d0f2d2ae801c7cb2aa165": "kimi",
  "6e44e7e54d6df7e044d1de2d1f836413f48bbe0c753f3594c0e1fac1b7efe5c4": "qwen",
  "f8e8c59e2a5f5fdadcdad3716f0e88a39a650bf5e26c97b4fe3de7405e1c3781": "qwen",
  "7c45837aa40b69a4d291c1bbfae9f4cfc2d1ef90751f7abef0639061b697ec47": "claude",
  "c759d8edcdfae1052e65a56bdffdd10efa360c73266d4e923d54448128559141": "claude",
  "de1d0e725d43d8bfb67eacd72c542b0c8bdf17f36d818797880d1c3de47cea16": "deepseek",
  "bff0a5d6f546210261cadd9820cba7215e8f8d11099348270447295435cd08fb": "deepseek",
  "6313740ce9dd17eef448fbbfa651d297480e0a78daf93c20f9346eeeab15d088": "gemini",
  "b607d8ebfea9222b44c30cee540d1b814befe4251910dbae43dcdabfd0f7df5b": "gemini",
  "1190fe51f5e407c619fbb83432fb2b64f81f93a88061e2fdac5a5ac2197039cc": "glm",
  "77646433b240f949d9a70225220d578a459fbf8d9d22e79e7f2a7ca7330259ee": "glm",
  "f3b6b0a51f2327b91da6cef34996c75d5a9fe7647854864055b4a307a239abe7": "gpt",
  "268ed8c736ef20cb57a2229a44590c49c2ddd365a034aa128060428d66b6f698": "gpt",
  "2c0ea23da70e0da321cc0fed7117ca42dce22a31955322b183f4b68b2ffbdd6a": "grok",
  "9a58906f2d888a9a4114acd5ad7dce80a4aa0b37517a9bcd3e58372556694f76": "grok",
  "090c0ecb744a36c4b3a5832175932f4698b8495f0cabab8b48b4c473f71b1c1e": "kimi",
  "89613df7753a3c62ce1252dbeee26a8dd93854db80cfa2e8815d9da0734c520e": "kimi",
  "1ff707feac61c96cbd90402c0d48848aa4c60e123930400d8da4e06f5754c8f4": "qwen",
  "e6dd4baa39bdf34019b56b31c94b8f0037ddbc764e15cf4eaa45fb8f2eb9229e": "qwen"
};
  async function packRole(bytes){if(!global.crypto?.subtle)return '';const digest=await global.crypto.subtle.digest('SHA-256',bytes);return shipped[Array.from(new Uint8Array(digest),v=>v.toString(16).padStart(2,'0')).join('')]||'';}
  const neutralCatalog={characters:Object.fromEntries(Object.keys(catalog.characters).map(k=>[k,{}])),randomLines:catalog.randomLines,encounters:catalog.encounters,eventLines:[],rareEncounters:[],specialEncounters:{}};
  const neutral=global.OrbitPetState.create({catalog:neutralCatalog,encounterCooldownMs:12000});
  const state=global.OrbitPetState.create({catalog,encounterCooldownMs:12000});
  const locale={
    en:{none:'One pet only',head:'Tap {name} on the head',quota:'View quota',unknown:'No confirmed quota',percent:'{n}% remaining',balance:'DSH account wallet: ¥{n} (not a subscription quota)',packError:'Could not open this pet pack.',ready:'Loaded {name}',choose:'Select a character',sample:'Add a second pet first.',noPair:'This pair has no exclusive dialogue.',playing:'Playing signature',done:'At rest',legacy:'This older pack has only walking frames. Signature previews use the built-in character.'},
    zh:{none:'不显示第二只',head:'点一下{name}的头',quota:'查看额度',unknown:'暂无已确认的额度',percent:'剩余 {n}%',balance:'DSH 钱包余额：¥{n}（不是订阅额度）',packError:'桌宠包打不开，请检查格式。',ready:'已导入 {name}',choose:'选择角色',sample:'先选第二只桌宠。',noPair:'这对没有专属对白。',playing:'正在播放专属动作',done:'已回到静止状态',legacy:'这个旧包只有行走帧。预览专属动作时用内置角色。'}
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
  const track=input('[data-pet-track]'),mockRig=input('[data-pet-sample-rig]');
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
  const original=area.querySelector('[data-pet-original-dialog]'),originalCanvas=original?.querySelector('canvas');let inspected=null;
  function copyOriginal(d){
    if(!original?.open||inspected!==d||!d.pack||d.canvas.hidden)return;
    const ratio=Math.max(1,window.devicePixelRatio||1);
    if(originalCanvas.width!==d.pack.width||originalCanvas.height!==d.pack.height){originalCanvas.width=d.pack.width;originalCanvas.height=d.pack.height;}
    originalCanvas.style.width=(d.pack.width/ratio)+'px';originalCanvas.style.height='auto';
    const g=originalCanvas.getContext('2d');g.clearRect(0,0,originalCanvas.width,originalCanvas.height);g.drawImage(d.canvas,0,0);
  }
  if(original){
    original.querySelector('[data-pet-original-close]').onclick=()=>original.close();
    original.querySelector('[data-pet-original-play]').onclick=()=>{if(inspected)play(inspected);};
    original.addEventListener('close',()=>{inspected=null;originalCanvas.height=1;originalCanvas.width=1;});
  }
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
    if(blank)select.add(new Option(global.slT?.('petActors.none')||templ('none'),''));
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
    d.id=id;delete d.box.dataset.packOrigin; d.box.querySelector('[data-pet-show-signature]').disabled=!id; d.file.disabled=!id; ++d.loadSeq;d.line='';d.bubbleUntil=0;motion.stop(d.motion);
    d.box.querySelector('[data-pet-actual]').disabled=true;if(inspected===d&&original?.open)original.close();
    d.avatar.hidden=!id;d.bubble.hidden=true;
    d.status.textContent=''; d.pack=null; d.sheet=null; d.frame=-1; d.canvas.hidden=true;d.figure.removeAttribute('hidden');d.figure.removeAttribute('style');
    d.avatar.style.setProperty('--pet-ink',symbols[id]?.[2]||'currentColor');
    d.head.setAttribute('aria-label',templ('head',{name:catalog.characters[id]?.name||''}));
    d.avatar.querySelector('[data-pet-identity]').textContent=catalog.characters[id]?.name||'';
    d.pos=d.i?70:30;d.dir=d.i?-1:1;d.rendered=null;
    d.trusted=false;presentation();schedule();layout();
  }
  function presentation(){
    let active=0;
    for(const d of displays){
      const show=Boolean(d.id&&(d.pack||mockRig.checked)),isSample=show&&!d.pack;
      if(show)active++;d.avatar.hidden=!show;
      d.box.querySelector('label:has(input[type=file])').hidden=!d.id;
      d.box.querySelector('[data-pet-empty]').hidden=!d.id||show;
      d.box.querySelector('[data-pet-actual]').hidden=!d.pack;
      d.box.querySelector('[data-pet-show-signature]').hidden=!show;
      d.status.hidden=!show;
      d.avatar.querySelector('[data-pet-identity]').textContent=isSample?global.slT('petActors.sampleLabel'):d.pack&&!d.trusted?d.pack.name:(catalog.characters[d.id]?.name||'');
    }
    track.dataset.visible=String(active);
    stage.disabled=active===0;input('[data-pet-stop]').hidden=active===0;
    const pair=active===2;
    const encounter=input('[data-pet-try-encounter]'),special=input('[data-pet-exclusive]');
    encounter.hidden=!pair;encounter.disabled=!pair;
    const hasSpecial=pair&&displays.every(x=>x.trusted)&&Boolean(catalog.specialEncounters[displays.map(x=>x.id).sort().join('|')]?.length);
    special.hidden=!hasSpecial;special.disabled=!hasSpecial;
    schedule();layout();
  }
  function lineResult(result) {
    if(!result)return;
    const d=displays.find(x=>x.id===result.id);
    if(!d||result.kind==='blocked'||d.avatar.hidden)return;if(d.trusted&&!result.neutral)unlock(result);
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
    const actors=displays.filter(d=>d.id&&!d.avatar.hidden).sort((a,b)=>a.pos-b.pos||a.i-b.i);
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
      if(s.type==='signature')d.status.textContent=d.trusted?catalog.characters[d.id].action.label:global.slT('petActors.genericAction');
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
    g.imageSmoothingEnabled=true;g.imageSmoothingQuality='high';
    g.setTransform(1,0,0,1,0,0);g.clearRect(0,0,width,height);
    if(d.dir<0)g.setTransform(-1,0,0,1,width,0);
    g.drawImage(d.sheet,(frame%columns)*width,Math.floor(frame/columns)*height,width,height,0,0,width,height);copyOriginal(d);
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
      if(!d.id||d.avatar.hidden)continue;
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
    if(a.id&&b.id&&!a.avatar.hidden&&!b.avatar.hidden){
      const meet=roam&&walking&&Math.abs(a.pos-b.pos)<14;
      const trusted=a.trusted&&b.trusted;const result=(trusted?state:neutral).encounter(a.id,b.id,meet,trusted?encounterCtx(a.id,b.id,now):{},now);
      if(meet){if(a.pos<=b.pos){a.dir=-1;b.dir=1;}else{a.dir=1;b.dir=-1;}}
      if(result){if(trusted)unlock(result);for(const entry of result.lines)lineResult({...entry,neutral:!trusted});}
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
    motion.preview(d.motion,Date.now(),reduced.matches?0:Math.min(1800,Math.max(550,d.pack?.period||1000)));d.rendered=null;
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
    d.head.addEventListener('click',(ev)=>{
      if(!d.id)return;
      void refresh();
      const result=(d.trusted?state:neutral).tap(d.id,d.trusted?ctx(d.id):{});
      if(result && result.kind==='thought'){const b=d.avatar.getBoundingClientRect();if(ev.detail && b.width)d.dir=ev.clientX<b.left+b.width/2?-1:1;play(d);}
      lineResult(result);
    });
    d.bubble.addEventListener('click',async()=>{
      const current=d.id, original=d.line;
      if(!current||d.bubble.hidden||!original)return;
      await refresh();if(d.id!==current||d.line!==original||d.bubble.hidden)return;
      const isQuota=d.bubble.dataset.view==='quota';
      d.bubble.textContent=isQuota ? original : d.trusted?quotaFormat(state.quota(current,ctx(current))):templ('unknown');
      d.bubble.dataset.view=isQuota?'line':'quota';
      d.bubbleUntil=Date.now()+5000;layout();schedule();
    });
    d.box.querySelector('[data-pet-actual]').onclick=()=>{if(!original?.showModal||!d.pack)return;inspected=d;original.showModal();copyOriginal(d);};
    d.box.querySelector('[data-pet-show-signature]').addEventListener('click',()=>play(d));
    d.file.addEventListener('change',async()=>{
      const selected=d.file.files?.[0],token=++d.loadSeq,role=d.id;
      d.file.value='';if(!role||!selected)return;
      try{
        if(!global.OrbitPetPack||selected.size>global.OrbitPetPack.limit)throw Error();
        const bytes=new Uint8Array(await selected.arrayBuffer()),next=global.OrbitPetPack.openPack(bytes);const verified=await packRole(bytes);
        const img=await bitmap(next.png);if(token!==d.loadSeq||role!==d.id)return;
        if(verified&&verified!==d.id){
          if(displays[1-d.i]?.id===verified)throw Error();
          d.choice.value=verified;prefs.selection[d.i]=verified;save();put(d,verified);
        }
        d.box.querySelector('[data-pet-actual]').disabled=!original?.showModal;
        d.trusted=Boolean(verified);d.pack=next;d.sheet=img;d.box.dataset.packOrigin=verified?"shipped":"custom";presentation();d.canvas.width=next.width;d.canvas.height=next.height;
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
    const trusted=a.trusted&&b.trusted;if(only&&!trusted)return;const c=!trusted?neutralCatalog:only?{...catalog,encounters:[],rareEncounters:[]}:catalog;
    const demoState=global.OrbitPetState.create({catalog:c});
    const result=demoState.encounter(a.id,b.id,true,{...encounterCtx(a.id,b.id),demo:true});
    if(!result)return;
    for(const entry of result.lines)lineResult({...entry,neutral:!trusted});
    if(only){play(a);play(b);}
  }
  input('[data-pet-try-encounter]').addEventListener('click',()=>demo(false));
  input('[data-pet-exclusive]').addEventListener('click',()=>demo(true));
  input('[data-pet-stop]').addEventListener('click',()=>{stopAll();progress.textContent=templ('done');});
  mockRig.addEventListener('change',()=>{presentation();stopAll();});
  stage.addEventListener('change',()=>{if(!stage.checked)stopAll();else schedule();});
  reduced.addEventListener?.('change',()=>{if(reduced.matches){for(const d of displays)if(!d.motion.manual)motion.stop(d.motion);}schedule();});
  if(typeof ResizeObserver==='function')new ResizeObserver(layout).observe(track);
  global.addEventListener('orbitrun:language',()=>{
    presentation();
    for(const d of displays){
      options(d.choice,d.id,Boolean(d.i));
      d.head.setAttribute('aria-label',templ('head',{name:catalog.characters[d.id]?.name||''}));
    }
  });
  badgeList();
  area.addEventListener('toggle',onVisibility);
  onVisibility();
  document.addEventListener('visibilitychange',onVisibility);
  track.addEventListener('keydown',e=>{if(e.key==='Escape'){for(const d of displays){d.bubble.hidden=true;}layout();}});
}(window));
