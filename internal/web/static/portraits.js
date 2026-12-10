// SPDX-License-Identifier: AGPL-3.0-only
(function () {
  'use strict';
  var root = document.getElementById('workspace-avatar-settings');
  if (!root) return;
  var variants = {'codex':'Codex CLI','claude-code':'Claude Code','gemini':'Gemini CLI','antigravity':'Antigravity','kimi':'Kimi Code','copilot':'GitHub Copilot','grok':'Grok CLI','minimax':'MiniMax','cursor':'Cursor','deepseek-harness':'DeepSeek Harness'};
  var id = document.getElementById('workspace-avatar-agent');
  var mode = document.getElementById('workspace-avatar-mode');
  var file = document.getElementById('workspace-avatar-file');
  var choose = document.getElementById('workspace-avatar-choose');
  choose.addEventListener('click', function () { file.click(); });
  var preview = document.getElementById('workspace-avatar-preview');
  var status = document.getElementById('workspace-avatar-status');
  var base = document.querySelector('meta[name=base-path]').content;
  var choices = Object.create(null);
  var endpoint = base + '/api/v1/portraits';
  var headers = {'X-Requested-With':'soundingline'};
  var inputVersion = 0;
  Object.keys(variants).forEach(function (key) { id.add(new Option(variants[key],key)); });
  function get(key) {
    if (!Object.hasOwn(variants,key)) return {};
    return choices[key] || {};
  }
  function source(key) {
    var saved = get(key);
    if (saved.mode === 'preset') {
      var variant = key === 'claude-code' ? 'ember' : key === 'codex' ? 'frost' : key === 'gemini' || key === 'antigravity' ? 'iris' : 'orbit';
      return base + '/static/icons/orbit-portrait-' + variant + '.svg';
    }
    if (saved.mode === 'custom' && typeof saved.image === 'string' && /^data:image\/(?:jpeg|png|webp);base64,[a-z0-9+/=]+$/i.test(saved.image)) return saved.image;
    return '';
  }
  function message(key, fallback) {
    var label = window.slT ? window.slT('workspace.' + key) : '';
    status.textContent = label && label !== 'workspace.' + key ? label : fallback;
    status.dataset.i18n = 'workspace.' + key;
  }
  function sync() {
    mode.value = get(id.value).mode || 'off';
    choose.hidden = mode.value !== 'custom';
    var src = source(id.value);
    preview.hidden = !src;
    if (src) preview.src = src; else preview.removeAttribute('src');
  }
  function renderRows() {
    document.querySelectorAll('.agent-identity[data-agent-id]').forEach(function (row) {
      var src = source(row.dataset.agentId);
      var image = row.querySelector('.workspace-mascot');
      if (!src) { if (image) image.remove(); return; }
      if (!image) {
        image = document.createElement('img');
        image.className = 'workspace-mascot';
        image.alt = '';
        image.width = image.height = 40;
        row.prepend(image);
      }
      if (image.getAttribute('src') !== src) image.src = src;
    });
  }
  async function save(key, entry) {
    mode.disabled = file.disabled = id.disabled = choose.disabled = true;
    try {
      var result = await fetch(endpoint + '?agent=' + encodeURIComponent(key), {
        method:'PUT', headers:Object.assign({'Content-Type':'application/json'},headers), body:JSON.stringify(entry)
      });
      if (!result.ok) throw new Error();
      choices[key] = await result.json();
      message('avatarSaved','Saved on this device.');
      sync(); renderRows();
    } catch (_) {
      message('avatarFailure','Could not save this image.');
      sync();
    } finally { mode.disabled = file.disabled = id.disabled = choose.disabled = false; }
  }
  id.addEventListener('change', function () { inputVersion++; file.value = ''; status.textContent = ''; delete status.dataset.i18n; sync(); });
  mode.addEventListener('change', function () {
    inputVersion++;
    file.value = '';
    if (mode.value !== 'custom') { save(id.value,{mode:mode.value}); return; }
    choose.hidden = false;
    message('avatarChoose','Choose an image to finish importing.');
  });
  file.addEventListener('change', async function () {
    var chosen = file.files[0], key = id.value, version = ++inputVersion;
    if (!chosen) return;
    try {
      if (chosen.size > 4 * 1024 * 1024 || !/^image\/(png|jpeg|webp)$/.test(chosen.type)) throw new Error();
      var bitmap = await createImageBitmap(chosen, {resizeWidth:192,resizeHeight:192});
      try {
        var canvas = document.createElement('canvas');
        canvas.width = canvas.height = 192;
        canvas.getContext('2d').drawImage(bitmap,0,0,192,192);
        if (version === inputVersion) await save(key,{mode:'custom',image:canvas.toDataURL('image/webp',0.84)});
      } finally { bitmap.close(); }
    } catch (_) {
      if (version === inputVersion) message('avatarFailure','Could not save this image.');
    } finally { if (version === inputVersion) file.value = ''; }
  });
  window.addEventListener('orbitrun:agents-rendered', renderRows);
  sync(); renderRows();
  mode.disabled = file.disabled = id.disabled = choose.disabled = true;
  fetch(endpoint, {headers:headers}).then(function (r) {
    if (!r.ok) throw new Error();
    return r.json();
  }).then(function (saved) {
    choices = saved; sync(); renderRows();
    mode.disabled = file.disabled = id.disabled = choose.disabled = false;
  }).catch(function () { message('avatarFailure','Could not load portrait settings.'); });
})();
