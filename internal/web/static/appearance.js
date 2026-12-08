(function () {
  var KEY = 'soundingline-theme';
  var presets = {
    harbour: { mode: 'system', accent: '', background: '', backgroundMode: 'system', glass: 100, blur: 0, font: 100, density: 1, radius: 1, motion: 'on', perf: 'off' },
    paper: { mode: 'light', accent: '#3D7F96', background: '#F3F7F8', glass: 100, blur: 0, font: 100, density: 0.92, radius: 0.5, motion: 'on', perf: 'off' },
    mist: { mode: 'light', accent: '#7785DD', background: '#EBEFFA', glass: 68, blur: 16, font: 106, density: 1.08, radius: 1.35, motion: 'on', perf: 'off' },
    night: { mode: 'dark', accent: '#98AFFF', background: '#141821', glass: 78, blur: 16, font: 100, density: 1, radius: 1, motion: 'on', perf: 'off' }
  };

  function read() {
    try { return JSON.parse(localStorage.getItem(KEY) || 'null') || Object.assign({}, presets.harbour); }
    catch (e) { return Object.assign({}, presets.harbour); }
  }
  function write(state) {
    try { localStorage.setItem(KEY, JSON.stringify(state)); } catch (e) { /* apply without persistence */ }
    apply(state);
  }
  function apply(state) {
    var root = document.documentElement;
    var prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
    if (!state.backgroundMode && state.background) state.backgroundMode = state.mode === 'dark' && /^(#0E1C22|#141821)$/i.test(state.background) ? 'dark' : 'light';
    var theme = state.mode === 'dark' || state.mode === 'light' ? state.mode : (prefersDark ? 'dark' : 'light');
    root.setAttribute('data-theme', theme);
    try { localStorage.setItem('onwatch-theme', theme); } catch (e) { /* optional */ }
    root.setAttribute('data-orbit-glass', state.blur > 0 && state.glass < 100 && state.perf !== 'low' ? 'on' : 'off');
    root.setAttribute('data-perf', state.perf === 'low' ? 'low' : 'off');
    if (state.perf !== 'low') root.removeAttribute('data-perf');
    if (state.motion === 'off') root.setAttribute('data-motion', 'off');
    else root.removeAttribute('data-motion');
    var set = function (name, value) {
      if (value === '' || value == null) root.style.removeProperty(name);
      else root.style.setProperty(name, value);
    };
    set('--accent-teal', state.accent);
    set('--surface-page', state.backgroundMode && state.backgroundMode !== theme ? null : state.background);
    set('--glass', state.glass + '%');
    set('--glass-blur', state.blur + 'px');
    set('--font-scale', String(state.font / 100));
    set('--density', String(state.density));
    set('--radius-scale', String(state.radius));
    var warn = document.getElementById('appearance-contrast');
    if (warn) {
      warn.textContent = contrastWarning(state.accent);
    }
  }
  function contrastWarning(accent) {
    if (!accent) return '';
    var ratio = contrast('#0B1220', accent);
    if (ratio >= 4.5) return '';
    var k = 'appearance.contrastWarning';
    var msg = window.slT ? window.slT(k, {ratio:ratio.toFixed(1)}) : k;
    return msg === k ? 'Accent contrast is ' + ratio.toFixed(1) + ':1 against button text.' : msg;
  }
  function contrast(fg, bg) {
    function lum(hex) {
      var h = hex.replace('#', '');
      if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
      var ch = [0, 2, 4].map(function (i) {
        var v = parseInt(h.slice(i, i + 2), 16) / 255;
        return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
      });
      return 0.2126 * ch[0] + 0.7152 * ch[1] + 0.0722 * ch[2];
    }
    var a = lum(fg), b = lum(bg);
    var hi = Math.max(a, b), lo = Math.min(a, b);
    return (hi + 0.05) / (lo + 0.05);
  }
  function formState() {
    return {
      mode: value('appearance-mode'),
      accent: value('appearance-accent'),
      background: value('appearance-background'),
      backgroundMode: document.documentElement.dataset.theme,
      glass: num('appearance-glass', 82),
      blur: num('appearance-blur', 14),
      font: num('appearance-font', 100),
      density: num('appearance-density', 1),
      radius: num('appearance-radius', 1),
      motion: document.getElementById('appearance-motion').checked ? 'on' : 'off',
      perf: document.getElementById('appearance-perf').checked ? 'low' : 'off'
    };
  }
  function value(id) {
    var el = document.getElementById(id);
    return el ? el.value : '';
  }
  function num(id, fallback) {
    var n = parseFloat(value(id));
    return isNaN(n) ? fallback : n;
  }
  function fill(state) {
    setVal('appearance-mode', state.mode || 'system');
    setVal('appearance-accent', state.accent || '#7EB8C8');
    setVal('appearance-background', state.background || '#E7F2F5');
    setVal('appearance-glass', state.glass);
    setVal('appearance-blur', state.blur);
    setVal('appearance-font', state.font);
    setVal('appearance-density', state.density);
    setVal('appearance-radius', state.radius);
    var motion = document.getElementById('appearance-motion');
    var perf = document.getElementById('appearance-perf');
    if (motion) motion.checked = state.motion !== 'off';
    if (perf) perf.checked = state.perf === 'low';
  }
  function setVal(id, v) {
    var el = document.getElementById(id);
    if (el && v != null) el.value = v;
  }
  function open() {
    var dialog = document.getElementById('appearance-dialog');
    if (!dialog) return;
    fill(read());
    opener = document.activeElement;
    dialog.hidden = false;
    dialog.querySelector('[data-appearance-close]').focus();
  }
  function close() {
    var dialog = document.getElementById('appearance-dialog');
    if (dialog && !dialog.hidden) {
      dialog.hidden = true;
      if (opener) opener.focus();
    }
  }
  var opener;
  var dialog = document.getElementById('appearance-dialog');
  if (!dialog) return;
  var state = read();
  try {
    var priorMode = localStorage.getItem('onwatch-theme');
    if (!localStorage.getItem(KEY) && (priorMode === 'light' || priorMode === 'dark')) state.mode = priorMode;
  } catch (e) {}
  apply(state);
  dialog.addEventListener('keydown', function (e) { if (e.key === 'Escape') close(); });
  document.querySelectorAll('[data-appearance-open]').forEach(function (btn) {
    btn.addEventListener('click', open);
  });
  dialog.querySelector('[data-appearance-close]').addEventListener('click', close);
  dialog.addEventListener('click', function (event) {
    if (event.target === dialog) close();
  });
  function changeAppearance(event) {
    if (!event.target.matches('input[id^="appearance-"],select[id^="appearance-"]')) return;
    var next = formState(), prior = read();
    if (event.target.id !== 'appearance-background') {
      next.background = prior.background;
      next.backgroundMode = prior.backgroundMode;
    }
    if (event.target.id !== 'appearance-accent') next.accent = prior.accent;
    write(next);
  }
  dialog.addEventListener('input', changeAppearance);
  dialog.addEventListener('change', changeAppearance);
  window.addEventListener('orbitrun:language', function () {
    document.getElementById('appearance-contrast').textContent = contrastWarning(read().accent);
  });
  dialog.querySelectorAll('[data-preset]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      var state = Object.assign({}, presets[btn.getAttribute('data-preset')]);
      state.backgroundMode = state.mode;
      fill(state);
      write(state);
    });
  });
  document.getElementById('appearance-reset').addEventListener('click', function () {
    var state = Object.assign({}, presets.harbour);
    fill(state);
    write(state);
  });
  document.querySelectorAll('.theme-toggle').forEach(function (toggle) {
    toggle.addEventListener('click', function () {
      setTimeout(function () {
        var state = read();
        state.mode = document.documentElement.getAttribute('data-theme') === 'dark' ? 'dark' : 'light';
        write(state);
      }, 0);
    });
  });
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', function () {
    if (read().mode === 'system') apply(read());
  });
})();
