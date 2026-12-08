// SPDX-License-Identifier: AGPL-3.0-only
(function () {
  var KEY = 'soundingline-lang';
  var catalogs = {};
  function saved() {
    try { return localStorage.getItem(KEY) || 'auto'; } catch (e) { return 'auto'; }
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
  function apply(table) {
    document.documentElement.lang = detect();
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
    window.dispatchEvent(new Event('orbitrun:language'));
  }
  function fill(lang, table) {
    catalogs[lang] = table;
    if (lang === detect()) apply(table);
  }
  window.slT = function (key, vars) {
    var table = catalogs[detect()] || catalogs.en || {};
    var text = table[key] != null ? table[key] : (catalogs.en && catalogs.en[key]) || key;
    if (vars) {
      Object.keys(vars).forEach(function (name) {
        text = text.split('{' + name + '}').join(vars[name]);
      });
    }
    return text;
  };
  window.slLang = detect;
  function load(lang) {
    var base = document.querySelector('meta[name=base-path]');
    return fetch((base ? base.content : '') + '/static/i18n/' + lang + '.json', { headers: { 'X-Requested-With': 'soundingline' } })
      .then(function (res) { return res.ok ? res.json() : {}; })
      .then(function (table) { fill(lang, table); });
  }
  document.querySelectorAll('.lang-switch').forEach(function (sel) {
    sel.addEventListener('change', function () {
      try { localStorage.setItem(KEY, sel.value); } catch (e) {}
      document.querySelectorAll('.lang-switch').forEach(function (other) { other.value = sel.value; });
      var lang = detect();
      if (catalogs[lang]) apply(catalogs[lang]);
      else load(lang);
    });
  });
  Promise.all([load('en'), load('zh-CN'), load('zh-TW'), load('ja')]).catch(function () {});
})();
