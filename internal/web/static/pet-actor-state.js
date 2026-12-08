/* SPDX-License-Identifier: AGPL-3.0-only */
(function (root, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else root.OrbitPetState = factory();
}(typeof globalThis === 'object' ? globalThis : this, function () {
  'use strict';

  const ACTIONS = Object.freeze(['idle', 'walk', 'daydream', 'signature', 'finished', 'error']);
  const actionSet = new Set(ACTIONS);
  const conditions = new Set(['claude', 'lowCny', 'night', 'offPeak', 'peak', 'morning', 'noon', 'evening', 'taskDone', 'taskError', 'quotaReset', 'encounter']);
  const actionDurations = Object.freeze({idle: 0, walk: 1100, daydream: 1600, signature: 1600, finished: 1250, error: 1250});
  const MAX_CUSTOM_LINES = 24;
  const MAX_LINE_LENGTH = 100;
  const cooldownText = '别摸啦！';
  const cleanText = (value) => typeof value === 'string' ? [...value.replace(/[\u0000-\u001f\u007f-\u009f\u202a-\u202e\u2066-\u2069]/gu, ' ').replace(/\s+/gu, ' ').trim()].slice(0, MAX_LINE_LENGTH).join('') : '';

  function minutesFrom(context, at) {
    if (context && Number.isInteger(context.localMinutes) && context.localMinutes >= 0 && context.localMinutes < 1440) {
      return context.localMinutes;
    }
    const date = new Date(at);
    return date.getHours() * 60 + date.getMinutes();
  }

  function validBalance(balance) {
    return !!balance && typeof balance.currency === 'string' &&
      /^[A-Z]{3}$/.test(balance.currency) && typeof balance.amount === 'number' &&
      Number.isFinite(balance.amount) && balance.amount >= 0;
  }

  function matches(when, context, at) {
    if (when === undefined || when === null) return true;
    if (!conditions.has(when)) return false;
    const input = context || {};
    const minutes = minutesFrom(input, at);
    switch (when) {
      case 'claude': return input.claudeInstalled === true;
      case 'lowCny': return validBalance(input.balance) && input.balance.currency === 'CNY' && input.balance.amount < 5;
      case 'night': return minutes >= 1320 || minutes < 330;
      case 'morning': return minutes >= 330 && minutes < 630;
      case 'noon': return minutes >= 660 && minutes < 840;
      case 'evening': return minutes >= 1050 && minutes < 1320;
      case 'offPeak': return input.offPeak === true && input.peak !== true;
      case 'peak': return input.peak === true && input.offPeak !== true;
      default: return input[when] === true;
    }
  }

  // No timers, fetching, automatic model calls, storage or UI mutation.
  // Set clock/RNG for deterministic tests; all timestamps and durations use ms.
  function create({catalog = {}, random = Math.random, now = Date.now, burstMs = 1500, encounterCooldownMs = 6000} = {}) {
    const characters = catalog.characters || {};
    const selected = new Map();
    const contacts = new Map();
    const time = (at) => Number.isFinite(at) ? at : now();
    const usable = (value, fallback) => Number.isFinite(value) && value >= 0 ? value : fallback;
    const burst = usable(burstMs, 1500);
    const reunion = usable(encounterCooldownMs, 6000);

    const unlocks = new Set(), draws = new Map();
    function achievement(code, ids, probability, cooldown, stamp, gate) {
      if (!gate || !Object.prototype.hasOwnProperty.call(catalog.achievements || {},code)) return {};
      const key=JSON.stringify([code,...ids]);
      if (unlocks.has(key) || stamp-(draws.get(key)??-Infinity)<cooldown) return {};
      draws.set(key,stamp);
      if (scalar()>=probability) return {};
      unlocks.add(key);
      return {badge:{code,actors:ids.slice(),at:stamp}};
    }

    function has(id) {
      return typeof id === 'string' && Object.prototype.hasOwnProperty.call(characters, id);
    }

    function actor(id) {
      if (!has(id)) return null;
      if (!selected.has(id)) {
        selected.set(id, {headTaps: [], cooldownUntil: -Infinity, lastTapAt: -Infinity, action: 'idle', actionUntil: 0, lastText: '', custom: []});
      }
      return selected.get(id);
    }

    function scalar() {
      const result = random();
      return Number.isFinite(result) ? Math.min(Math.max(result, 0), 1 - Number.EPSILON) : 0;
    }

    function pick(list, avoid) {
      if (list.length === 0) return '';
      const choices = list.length > 1 && avoid ? list.filter((text) => text !== avoid) : list;
      const pool = choices.length ? choices : list;
      return pool[Math.floor(scalar() * pool.length)];
    }

    function textOf(entry) {
      return cleanText(typeof entry === 'string' ? entry : entry && entry.text);
    }

    function actionOf(id, name) {
      const meta = characters[id] && (name === 'signature' || name === 'daydream') ? characters[id][name === 'signature' ? 'action' : 'daydream'] : null;
      return meta && typeof meta.id === 'string' && /^[a-zA-Z0-9_-]{1,42}$/.test(meta.id) ? meta.id : name;
    }

    function perform(id, a, name, at, duration) {
      a.action = name;
      a.actionUntil = at + (duration === undefined ? actionDurations[name] : duration);
      return {action: name, actionId: actionOf(id, name), until: a.actionUntil};
    }

    function line(id, a, context, at) {
      const role = Array.isArray(characters[id].lines) ? characters[id].lines : [];
      const events = Array.isArray(catalog.eventLines) ? catalog.eventLines : [];
      const own = role.filter((entry) => entry && !entry.when).map(textOf);
      const timely = role.concat(events).filter((entry) => entry && entry.when && matches(entry.when, context, at)).map(textOf);
      const generic = Array.isArray(catalog.randomLines) ? catalog.randomLines.map(textOf) : [];
      const personal = [...new Set(own.concat(a.custom).filter(Boolean))];
      const shared = [...new Set(generic.filter(Boolean))];
      const gated = [...new Set(timely.filter(Boolean))];
      // Character voice must not be drowned out by the larger shared pool.
      const ordinary = personal.length && (!shared.length || scalar() < 0.18) ? personal : shared;
      const value = gated.length && (!ordinary.length || scalar() < 0.08) ?
        pick(gated, a.lastText) : pick(ordinary, a.lastText);
      return value || '……';
    }

    function tap(id, context, at) {
      const a = actor(id);
      if (!a) return null;
      const stamp = Math.max(time(at), a.lastTapAt);
      a.lastTapAt = stamp;
      if (stamp < a.cooldownUntil) {
        return {id, kind: 'blocked', text: cooldownText, action: 'error', actionId: 'error', until: a.cooldownUntil};
      }
      a.headTaps = a.headTaps.filter((t) => stamp - t < burst);
      a.headTaps.push(stamp);
      if (a.headTaps.length >= 4) {
        a.cooldownUntil = stamp + 1000;
        a.headTaps.length = 0;
        return {id, kind: 'cooldown', text: cooldownText, ...perform(id, a, 'error', stamp, 1000)};
      }
      const text = line(id, a, context, stamp);
      a.lastText = text;
      const minute=minutesFrom(context,stamp);
      const firstTap=a.headTaps.length===1;
      const badge=matches('night',context,stamp)
        ? achievement('night-knock',[id],.006,60000,stamp,firstTap)
        : achievement('hour-knock',[id],.004,60000,stamp,firstTap&&minute%60===0);
      return {id, kind: 'thought', text, ...perform(id, a, 'daydream', stamp), ...badge};
    }

    // A distinct button opens this snapshot without adding to the head-tap count.
    function quota(id, context) {
      if (!actor(id)) return null;
      const input = context || {};
      const supplied = input.quota && typeof input.quota === 'object' ? input.quota : {};
      const percent = supplied.remainingPercent;
      const remainingPercent = typeof percent === 'number' && Number.isFinite(percent) && percent >= 0 && percent <= 100 ? percent : null;
      const balance = validBalance(input.balance) ? {currency: input.balance.currency, amount: input.balance.amount} :
        validBalance(supplied.balance) ? {currency: supplied.balance.currency, amount: supplied.balance.amount} : null;
      return {id, kind: 'quota', available: remainingPercent !== null || balance !== null, remainingPercent, balance};
    }

    function setCustomLines(id, lines) {
      const a = actor(id);
      if (!a) return [];
      const array = Array.isArray(lines) ? lines : typeof lines === 'string' ? lines.split(/\r?\n/u) : [];
      a.custom = [...new Set(array.slice(0, 200).map(cleanText).filter(Boolean))].slice(0, MAX_CUSTOM_LINES);
      return a.custom.slice();
    }

    function randomAction(id, at) {
      const a = actor(id);
      if (!a) return null;
      const stamp = time(at);
      if (stamp < a.cooldownUntil) return null;
      const next = pick(['idle', 'walk', 'daydream', 'signature']);
      return {id, kind: 'local-action', ...perform(id, a, next, stamp), ...achievement('lucky-walk',[id],.0025,300000,stamp,next==='walk')};
    }

    function previewAction(id, action, at) {
      if (action !== 'signature' && action !== 'daydream') return null;
      const a = actor(id);
      const stamp = time(at);
      if (!a || stamp < a.cooldownUntil) return null;
      return {id, kind:'local-action', ...perform(id, a, action, stamp)};
    }

    function applyAI(id, action, {enabled = false, intent = false, at} = {}) {
      if (enabled !== true || intent !== true || !actionSet.has(action)) return null;
      const a = actor(id);
      const stamp = time(at);
      if (!a || stamp < a.cooldownUntil) return null;
      return {id, kind: 'ai-action', ...perform(id, a, action, stamp)};
    }

    // Caller sends overlap=true while intersecting and false after exiting.
    // An overlapping pair emits once, even if its cooldown expires in place.
    // A blocked re-entry stays silent until it separates and re-enters again.
    function encounter(first, second, overlap, context, at) {
      if (first === second || !has(first) || !has(second) || typeof overlap !== 'boolean') return null;
      const ids = first < second ? [first, second] : [second, first];
      const key = JSON.stringify(ids);
      if (!contacts.has(key)) contacts.set(key, {touching: false, last: -Infinity, indices: {shared: -1, special: -1}});
      const state = contacts.get(key);
      const entered = overlap && !state.touching;
      state.touching = overlap;
      const stamp = time(at);
      const participants = ids.map(actor);
      if (!entered || stamp - state.last < reunion || participants.some((a) => stamp < a.cooldownUntil)) return null;
      const only = catalog.specialEncounters?.[ids.join('|')];
      const exclusive = Array.isArray(only)
        ? only.map(dialogue => ids.map(id => dialogue?.[id])).filter(lines => lines.every(cleanText))
        : [];
      const shared = (Array.isArray(catalog.encounters) ? catalog.encounters : []).filter((entry) =>
        Array.isArray(entry) && entry.length === 2 && entry.every((text) => cleanText(text)));
      const useSpecial=exclusive.length > 0 && (!shared.length || scalar() < .06);
      const category=useSpecial?'special':'shared';
      const pairs=useSpecial?exclusive:shared;
      if (!pairs.length) return null;
      const previous=state.indices[category];
      let index = Math.floor(scalar() * (pairs.length > 1 && previous >= 0 ? pairs.length - 1 : pairs.length));
      if(pairs.length > 1 && previous >= 0 && index >= previous)index++;
      const info = context || {};
      const high = ids.find(id => {
        const result = info.participants?.[id];
        return result?.quotaReset === true &&
          typeof result.quota?.remainingPercent === 'number' &&
          result.quota.remainingPercent >= 80 && result.quota.remainingPercent <= 100;
      });
      const nightBonus = high && matches('night', info, stamp)
        && Array.isArray(catalog.rareEncounters)
        && catalog.rareEncounters.find(x => x?.when === 'nightRefill' && Number.isFinite(x.chance) && x.chance > 0 && x.chance <= .1);
      let pair = pairs[index], rare = null;
      if (nightBonus && scalar() < nightBonus.chance) {
        const exchanges = (Array.isArray(nightBonus.exchanges) ? nightBonus.exchanges : [])
          .filter(e => cleanText(e?.refilled) && cleanText(e?.other));
        if (exchanges.length) {
          const chosen = exchanges[Math.floor(scalar() * exchanges.length)];
          pair = ids.map(id => id === high ? chosen.refilled : chosen.other);
          rare = nightBonus.id;
        }
      }
      state.last = stamp;
      if (!rare) state.indices[category] = index;
      const ready = context || {};
      const events = (Array.isArray(catalog.eventLines) ? catalog.eventLines : [])
        .filter((entry) => entry && matches(entry.when, {...ready, encounter: true}, stamp)).map(textOf).filter(Boolean);
      return {
        kind: 'encounter', ids, special: !rare && useSpecial, rare,
        ...achievement('duet-meeting',ids,.005,120000,stamp,useSpecial && !rare && info.demo!==true),
        triggeredAt: stamp, eventText: events.length ? pick(events) : null,
        lines: ids.map((id, i) => {
          const a = participants[i];
          const text = cleanText(pair[i]);
          a.lastText = text;
          return {id, text, ...perform(id, a, i === 0 ? 'signature' : 'daydream', stamp)};
        })
      };
    }

    function snapshot(id, at) {
      const a = actor(id);
      if (!a) return null;
      const stamp = time(at);
      const active = a.actionUntil > stamp;
      const action = active ? a.action : 'idle';
      return {id, action, actionId: actionOf(id, action), until: active ? a.actionUntil : null,
        cooldownUntil: stamp < a.cooldownUntil ? a.cooldownUntil : null, custom: a.custom.slice()};
    }

    return Object.freeze({tap, quota, randomAction, previewAction, setCustomLines, encounter, applyAI, snapshot});
  }

  return Object.freeze({ACTIONS, create, matches, cleanText});
}));
