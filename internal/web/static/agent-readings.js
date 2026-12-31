// SPDX-License-Identifier: AGPL-3.0-only
// No network. Balances are native observations, exchange rates are user references only.
(function(root){
  'use strict';
  const codes=['USD','CNY'];
  function reading(row,key) {
    const entry=row.windows?.[key];
    if(entry?.state==='not_applicable')return {na:true};
    const valid=n=>Number.isFinite(n)&&n>=0&&n<=100;
    if (entry?.state === 'known' && valid(entry.remaining_percent)) {
      return {
        pct: entry.remaining_percent,
        fresh: entry.fresh === true,
        ...(entry.observed_at ? {observedAt: entry.observed_at} : {}),
        ...(entry.resets_at ? {resetsAt: entry.resets_at} : {}),
      };
    }
    if (!entry && row.quota_window === key && valid(row.remaining_percent)) {
      return {
        pct: row.remaining_percent,
        fresh: row.status === 'live' && Number.isFinite(row.age_seconds) &&
          row.age_seconds >= 0 && row.age_seconds <= 900 &&
          Number.isFinite(row.seconds_remaining) && row.seconds_remaining >= 0,
        ...(row.last_updated ? {observedAt: row.last_updated} : {}),
        ...(row.resets_at ? {resetsAt: row.resets_at} : {}),
      };
    }
    return {};
  }
  function below(pct, threshold) {
    return pct <= 1 || pct < threshold;
  }
  function health(short,week,threshold) {
    if(!Number.isFinite(threshold)||threshold<0||threshold>100)return 'unknown';
    if(week.fresh && week.pct===0)return 'weekEmpty';
    if(short.fresh && short.pct===0)return 'shortEmpty';
    if(week.fresh && below(week.pct,threshold))return 'weekLow';
    if(short.fresh && below(short.pct,threshold))return 'shortLow';
    if(!(short.fresh||short.na)||!(week.fresh||week.na)||short.na&&week.na)return 'unknown';
    return 'windowsPass';
  }
  function referenceValid(rate,day,now){
    const stamp=Date.parse(String(day)+'T00:00:00Z');
    if(!Number.isFinite(stamp)||new Date(stamp).toISOString().slice(0,10)!==day)return false;
    return Number.isFinite(rate)&&rate>0&&rate<=1000&&now>=stamp&&now-stamp<7*86400000;
  }
  function money(amount,original,opts,locale,now) {
    if(!codes.includes(original)||!Number.isFinite(amount))return '';
    function fmt(n,c){return new Intl.NumberFormat(locale,{style:'currency',currency:c,currencyDisplay:'code',minimumFractionDigits:2,maximumFractionDigits:4}).format(n);}
    const base=fmt(amount,original),dest=opts?.currency;
    if(!codes.includes(dest)||original===dest||!referenceValid(opts.rate,opts.day,now))return base;
    return '≈ '+fmt(original==='USD'?amount*opts.rate:amount/opts.rate,dest)+' ('+base+')';
  }
  function orderRows(rows,rank){const byID=new Map(rows.map(r=>[r.id,r]));const ids=new Set(Array.isArray(rank)?rank:[]);return [...[...ids].filter(id=>byID.has(id)).map(id=>byID.get(id)),...rows.filter(r=>!ids.has(r.id))];}
  root.OrbitAgentReadings={reading,health,below,money,referenceValid,orderRows};
  if(typeof module==='object'&&module.exports)module.exports=root.OrbitAgentReadings;
})(typeof window==='undefined'?globalThis:window);
