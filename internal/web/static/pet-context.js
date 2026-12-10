// SPDX-License-Identifier: AGPL-3.0-only
(function (root, init) {
  if (typeof module === 'object' && module.exports) module.exports = init();
  else root.OrbitPetContext = init();
}(globalThis, function () {
  'use strict';
  // Holiday dates follow the China State Council notices for 2026 and 2027.
  // Pricing reference: https://api-docs.deepseek.com/quick_start/pricing/
  const holidays = Object.freeze({
    2026: [[101,103],[215,223],[404,406],[501,505],[619,621],[925,927],[1001,1007]],
    2027: [[101,103],[205,213],[403,405],[501,505],[609,609],[915,915],[1001,1007]]
  });
  const agent = {deepseek:'deepseek-harness',gpt:'codex',claude:'claude-code',gemini:'gemini',kimi:'kimi',glm:'glm',qwen:'qwen',grok:'grok'};
  function tariff(at) {
    if (!(at instanceof Date) || !Number.isFinite(at.getTime())) return {};
    const china = new Date(at.getTime() + 8 * 3600000);
    const day = china.getUTCMonth() * 100 + 100 + china.getUTCDate();
    const ranges = holidays[china.getUTCFullYear()];
    if (!ranges) return {};
    const h = at.getUTCHours(), weekday = at.getUTCDay();
    const holiday = ranges.some(([from,to]) => day >= from && day <= to);
    const peak = !holiday && weekday >= 1 && weekday <= 5 && ((h >= 1 && h < 4) || (h >= 6 && h < 10));
    return {peak, offPeak:!peak};
  }
  // Do not treat a high reading as a reset. Require two observations with
  // a crossed reset boundary and the same provider/window.
  function resetsBetween(previous, current, at=new Date()) {
    const oldRows=Array.isArray(previous)?previous:[];
    current=Array.isArray(current)?current:[];
    const now=at.getTime(), resetMap={};
    for(const row of current) {
      const orig=oldRows.find(r=>r?.id===row?.id&&r?.quota_window&&r.quota_window===row?.quota_window);
      if(!orig||row.status!=='live'||!Number.isFinite(row.remaining_percent)||row.remaining_percent<80||
         row.remaining_percent>100||!Number.isFinite(orig.remaining_percent)||row.remaining_percent<=orig.remaining_percent)continue;
      const before=Date.parse(orig.last_updated), old=Date.parse(orig.resets_at);
      const sample=Date.parse(row.last_updated), next=Date.parse(row.resets_at);
      if(before<=old&&old<=sample&&sample<=now&&now-old<300000&&next>old)resetMap[row.id]=old+300000;
    }
    return resetMap;
  }
  function resolve(rows, id, at=new Date(), useOfficialTariff=false, resetMap={}) {
    rows = Array.isArray(rows) ? rows : [];
    const row = rows.find(r=>r?.id===agent[id]) || {};
    const out = {localMinutes: at.getHours()*60+at.getMinutes(), claudeInstalled: rows.some(r=>r?.id==='claude-code' && Boolean(r.evidence) && r.status!=='not_detected')};
    if (row.status==='live' && typeof row.remaining_percent==='number') out.quota={remainingPercent:row.remaining_percent};
    if (out.quota && resetMap[agent[id]]>at.getTime()) out.quotaReset=true;
    if (id==='deepseek') {
      const wallet=row.account_wallet;
      if (wallet?.source==='deepseek-harness-account' && wallet.stale===false && Array.isArray(wallet.balances)) {
        const balances=wallet.balances.filter(b=>b?.currency==='CNY' && typeof b.balance==='string' && /^[+-]?(?:\d+(?:\.\d+)?|\.\d+)(?:[eE][+-]?\d+)?$/.test(b.balance));
        if (balances.length===1 && Number.isFinite(+balances[0].balance) && +balances[0].balance>=0) out.balance={currency:'CNY',amount:+balances[0].balance};
      }
      if(useOfficialTariff) Object.assign(out,tariff(at));
    }
    return out;
  }
  return {tariff,resolve,resetsBetween};
}));
