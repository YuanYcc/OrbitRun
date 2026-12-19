// SPDX-License-Identifier: AGPL-3.0-only
(function () {
  var KEY = 'soundingline-lang';
  var catalogs = {}, pending = {};
  var desktop = document.querySelector('meta[name=orbitrun-ui-language]');
  var base = (document.querySelector('meta[name=base-path]') || {}).content || '';
  var choice = desktop && desktop.content ? desktop.content : '';
  var writes = Promise.resolve();
  var applied = '';
  function saved() {
    if (choice) return choice;
    try {
      var local = localStorage.getItem(KEY);
      if (local) return local;
    } catch (e) {}
    var match = String(document.cookie || '').match(/(?:^|; )orbitrun-ui-lang=([a-zA-Z-]+)(?:;|$)/);
    return match ? match[1] : 'auto';
  }
  // Match the four shipped catalogs; unrecognized tags fall back to English.
  function matchLocale(tag) {
    var t = String(tag || '').toLowerCase().replace(/_/g, '-');
    var dot = t.indexOf('.');
    if (dot >= 0) t = t.slice(0, dot);
    if (!t || t === 'c' || t === 'posix') return '';
    if (t === 'en' || t.indexOf('en-') === 0) return 'en';
    if (t === 'zh-tw' || t === 'zh-hant' || t === 'zh-hk' || t.indexOf('zh-hant-') === 0) return 'zh-TW';
    if (t === 'zh' || t === 'zh-cn' || t === 'zh-hans' || t.indexOf('zh-hans-') === 0) return 'zh-CN';
    if (t === 'ja' || t.indexOf('ja-') === 0) return 'ja';
    return '';
  }
  function detect() {
    var choice = saved();
    if (choice && choice !== 'auto') return matchLocale(choice) || 'en';
    var tags = navigator.languages || [navigator.language || ''];
    for (var i = 0; i < tags.length; i++) {
      var matched = matchLocale(tags[i]);
      if (matched) return matched;
    }
    return 'en';
  }
  function apply(table, lang) {
    if (lang !== detect()) return;
    var changed = applied !== lang;
    applied = lang;
    document.documentElement.lang = lang;
    var title = document.querySelector('.settings-title [data-i18n]');
    if (title && table['settings.title']) document.title = table['settings.title'] + ' - OrbitRun';
    if (document.querySelector('.workspace-api-reports') && table['workspace.api']) document.title = table['workspace.api'] + ' - OrbitRun';
    document.querySelectorAll('[data-i18n]').forEach(function (el) {
      var text = table[el.getAttribute('data-i18n')];
      if (text == null) return;
      if (el.children.length === 0) el.textContent = text;
    });
    document.querySelectorAll('[data-i18n-aria]').forEach(function (el) {
      var text = table[el.getAttribute('data-i18n-aria')];
      if (text != null) el.setAttribute('aria-label', text);
    });
    document.querySelectorAll('[data-i18n-placeholder]').forEach(function (el) {
      var text = table[el.getAttribute('data-i18n-placeholder')];
      if (text != null) el.setAttribute('placeholder', text);
    });
    document.querySelectorAll('[data-i18n-title]').forEach(function (el) {
      var text = table[el.getAttribute('data-i18n-title')];
      if (text != null) el.setAttribute('title', text);
    });
    document.querySelectorAll('.lang-switch').forEach(function (sel) { sel.value = saved(); });
    if (changed) window.dispatchEvent(new Event('orbitrun:language'));
  }
  function fill(lang, table) {
    catalogs[lang] = table;
    if (lang === detect()) apply(table, lang);
  }
  window.slT = function (key, vars, fallback) {
    var table = catalogs[detect()] || catalogs.en || {};
    var text = table[key] != null ? table[key] : (catalogs.en && catalogs.en[key]) || fallback || key;
    if (vars) {
      Object.keys(vars).forEach(function (name) {
        text = text.split('{' + name + '}').join(vars[name]);
      });
    }
    return text;
  };
  window.slLang = detect;
  function load(lang) {
    if (pending[lang]) return pending[lang];
    pending[lang] = fetch(base + '/static/i18n/' + lang + '.json', {
      cache: 'no-cache', headers: {'X-Requested-With':'soundingline'}
    }).then(function (res) {
      if (!res.ok) throw new Error('Language catalog not available');
      return res.json();
    }).then(function (table) { fill(lang, table); })
      .catch(function () {}).finally(function () { delete pending[lang]; });
    return pending[lang];
  }
  function saveLocale(value) {
    choice = value;
    try { localStorage.setItem(KEY, value); } catch (e) {}
    if (!desktop) {
      if (/^(?:auto|en|zh-CN|zh-TW|ja)$/.test(value) && /^(?:\/[a-zA-Z0-9._/-]*)?$/.test(base)) {
        document.cookie = 'orbitrun-ui-lang='+value+'; Path='+(base||'/')+'; Max-Age=31536000; SameSite=Lax';
      }
      return;
    }
    writes = writes.catch(function () {}).then(function () {
      return fetch(base + '/api/v1/ui-language', {
        method:'PUT', keepalive:true, headers:{'Content-Type':'application/json','X-Requested-With':'soundingline'},
        body:JSON.stringify({language:value})
      }).then(function (res) {
        if (!res.ok) throw new Error('Language preference was not saved');
      });
    });
    writes.catch(function () {});
  }
  document.querySelectorAll('.lang-switch').forEach(function (sel) {
    sel.addEventListener('change', function () {
      saveLocale(sel.value);
      document.querySelectorAll('.lang-switch').forEach(function (other) { other.value = sel.value; });
      var lang = detect();
      if (catalogs[lang]) apply(catalogs[lang], lang);
      else load(lang);
    });
  });
  var current = detect();
  var seed=document.getElementById('orbitrun-catalog');
  if(seed){try{var serverLang=document.documentElement.lang,table=JSON.parse(seed.textContent);
    if(table && typeof table==='object')fill(serverLang,table);
  }catch(e){}}
  if(!catalogs[current])load(current);
})();
