// SPDX-License-Identifier: AGPL-3.0-only
(function(){
  'use strict';
  const byId=id=>document.getElementById(id), box=byId('wallet-settings');
  if(!box)return;
  const base=document.querySelector('meta[name=base-path]')?.content||'';
  const endpoint=base+'/api/v1/wallet-preferences';
  const feedback=byId('wallet-feedback'), check=byId('wallet-dsh-read'), home=byId('wallet-dsh-home');
  const amount=byId('wallet-minimax-cash'), currency=byId('wallet-minimax-currency');
  const translate=(k)=>window.slT?.('wallet.'+k)||k;
  let latest=null,busy=false,note='';
  function locale(){
    if(latest)byId('wallet-dsh-detection').textContent=translate(latest.detected?'detected':'notDetected');
    feedback.textContent=note?translate(note):'';
  }
  async function refresh(){
    const r=await fetch(endpoint,{cache:'no-store'});
    if(!r.ok)throw Error();
    latest=await r.json();
    check.checked=latest.dsh?.read===true;
    home.value=latest.dsh?.home||'';
    const m=latest.minimax?.amounts?.[0];
    amount.value=m&&Number.isFinite(m.cash)?String(m.cash):'';
    currency.value=m?.currency||'CNY';
    locale();
  }
  async function update(payload){
    if(busy)return;
    busy=true;note='saving';locale();
    try{
      const r=await fetch(endpoint,{method:'PUT',headers:{'Content-Type':'application/json','X-Requested-With':'soundingline'},body:JSON.stringify(payload)});
      if(!r.ok){
        const detail=await r.json();
        note=['invalid_home','invalid_amount'].includes(detail.code)?detail.code:'failed';return;
      }
      note='saved';await refresh();
    }catch(_){note='failed';}
    finally{busy=false;locale();}
  }
  byId('wallet-dsh-save').onclick=()=>update({action:'dsh',dsh:{read:check.checked,home:home.value}});
  byId('wallet-minimax-save').onclick=()=>update({action:'minimax',amount:amount.value,currency:currency.value});
  byId('wallet-minimax-clear').onclick=()=>update({action:'clear_minimax'});
  window.addEventListener('orbitrun:language',locale);
  box.addEventListener('toggle',()=>{if(box.open&&!latest)refresh().catch(()=>{note='failed';locale();});});
})();
