// SPDX-License-Identifier: AGPL-3.0-only
(function (exports) {
  'use strict';
  const limit = 6 * 1024 * 1024;
  function openPack(bytes) {
    const bad = () => { throw new Error('invalid OrbitRun pet pack'); };
    if (!(bytes instanceof Uint8Array) || bytes.length < 43 || bytes.length > limit) bad();
    if (String.fromCharCode(...bytes.subarray(0, 6)) !== 'OPET1\n') bad();
    const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
    const length = view.getUint32(6, true);
    if (length < 20 || length > 1024 || 10 + length + 33 > bytes.length) bad();
    let match;
    try { match = JSON.parse(new TextDecoder('utf-8', {fatal: true}).decode(bytes.subarray(10, 10 + length))); } catch (_) { bad(); }
    if (!match || typeof match !== 'object' || Array.isArray(match)) bad();
    const {name, width, height, columns, frames, period, step} = match;
    const range = (n, lo, hi) => Number.isInteger(n) && n >= lo && n <= hi;
    if (typeof name !== 'string' || !name.trim() || name.length > 56 || /[\u0000-\u001f\u007f]/.test(name) ||
        !range(width, 24, 512) || !range(height, 32, 512) || !range(columns, 1, 12) ||
        !range(frames, 2, 96) || columns > frames || !range(period, 450, 6000) ||
        !range(step, 0, width)) bad();
    const walkFrames=match.walkFrames??frames;
    if(!range(walkFrames,2,frames))bad();
    let pose=null;
    if(match.pose!==undefined){
      const {seat,gestureStart,gestureCount}=match.pose||{};
      if(!range(gestureStart,walkFrames,frames-1)||!range(gestureCount,2,frames-gestureStart)||
          (seat!=null&&(!range(seat,walkFrames,frames-1)||(seat>=gestureStart&&seat<gestureStart+gestureCount))))bad();
      pose={seat:seat??null,gestureStart,gestureCount};
    }
    const pos = 10 + length;
    if ([137, 80, 78, 71, 13, 10, 26, 10].some((v, i) => bytes[pos + i] !== v) ||
        view.getUint32(pos + 8) !== 13 || view.getUint32(pos + 12) !== 0x49484452 ||
        bytes[pos + 24] !== 8 || bytes[pos + 25] !== 6 || bytes[pos + 28] !== 0) bad();
    const w = width * columns, h = height * Math.ceil(frames / columns);
    if (w > 4096 || h > 4096 || w * h > 5 * 1024 * 1024 ||
        w !== view.getUint32(pos + 16) || h !== view.getUint32(pos + 20)) bad();
    // Reject APNG/control data, metadata, trailing bytes, and unknown chunks.
    let cursor = pos + 8, image = false, ended = false;
    while (cursor + 12 <= bytes.length) {
      const count = view.getUint32(cursor);
      const type = view.getUint32(cursor + 4);
      if (count > bytes.length - cursor - 12) bad();
      if (cursor === pos + 8 && type === 0x49484452) { /* checked above */ }
      else if (type === 0x49444154) image = true;
      else if (type === 0x49454e44 && count === 0 && image) ended = true;
      else bad();
      cursor += 12 + count;
      if (ended) break;
    }
    if (!ended || cursor !== bytes.length) bad();
    return {name, width, height, columns, frames, walkFrames, period, step, pose, png: bytes.subarray(pos)};
  }
  function previewFrame(pack, ms) {
    const index = Math.min(pack.walkFrames - 1, Math.floor((ms % pack.period) / pack.period * pack.walkFrames));
    const x = pack.step ? pack.width * .12 + ((ms / pack.period) * pack.step) % (pack.width * .70) : pack.width * .5;
    return {index, x: Math.round(x)};
  }
  if (typeof module !== 'undefined' && module.exports) module.exports = {openPack, limit, previewFrame};
  if (!exports.document) return;
  exports.OrbitPetPack = Object.freeze({openPack, limit});
  const area = document.getElementById('pet-studio');
  if (!area) return;
  const file = area.querySelector('input[type=file]');
  const button = area.querySelector('[data-pet-toggle]');
  const reset = area.querySelector('[data-pet-reset]');
  const status = area.querySelector('[data-pet-status]');
  const canvas = area.querySelector('canvas');
  const context = canvas.getContext('2d');
  if (!context) { file.disabled = true; return; }
  let pack, sheet, running = false, started = 0, elapsed = 0, animation = 0, revision = 0;
  const t = label => typeof exports.slT === 'function' ? exports.slT('petStudio.'+label) : label;
  function controls() {
    button.disabled = !pack;
    reset.disabled = !pack;
    button.textContent = t(running ? 'pause' : 'play');
    button.setAttribute('aria-pressed', String(running));
  }
  let lastFrame = null;
  function draw(ms) {
    const {index, x} = previewFrame(pack, ms);
    if (lastFrame?.index === index && lastFrame.x === x) return;
    lastFrame = {index, x};
    context.clearRect(0, 0, canvas.width, canvas.height);
    context.drawImage(sheet, (index%pack.columns)*pack.width, Math.floor(index/pack.columns)*pack.height,
      pack.width, pack.height, x, 0, pack.width, pack.height);
  }
  function loop(now) {
    if (!running || !pack) return;
    draw(elapsed + now - started);
    animation = requestAnimationFrame(loop);
  }
  function pause() {
    if (running) elapsed += performance.now() - started;
    running = false;
    cancelAnimationFrame(animation);
    controls();
  }
  function dataURL(blob) {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(reader.result);
      reader.onerror = () => reject(new Error('read failed'));
      reader.readAsDataURL(blob);
    });
  }
  function load(url) {
    return new Promise((resolve, reject) => {
      const img = new Image();
      img.onload = () => resolve(img);
      img.onerror = () => reject(new Error('image failed'));
      img.src = url;
    });
  }
  file.addEventListener('change', async () => {
    const selected = file.files && file.files[0];
    file.value = '';
    if (!selected) return;
    const token = ++revision;
    pause(); status.textContent = t('loading');
    try {
      if (selected.size > limit) throw new Error('too large');
      const next = openPack(new Uint8Array(await selected.arrayBuffer()));
      const png = new Blob([next.png], {type:'image/png'});
      const art = await load(await dataURL(png));
      if (token !== revision) return;
      pack = next; sheet = art; elapsed = 0; lastFrame = null;
      canvas.width = pack.width * 2; canvas.height = pack.height;
      canvas.hidden = false; status.textContent = pack.name;
      draw(0); controls();
    } catch (_) {
      if (token === revision) status.textContent = t('invalid');
    }
  });
  button.addEventListener('click', () => {
    if (!pack) return;
    if (running) { pause(); return; }
    running = true; started = performance.now(); controls();
    animation = requestAnimationFrame(loop);
  });
  reset.addEventListener('click', () => {
    ++revision; pause(); pack = null; sheet = null; elapsed = 0; lastFrame = null;
    canvas.hidden = true; canvas.width = 1; canvas.height = 1;
    status.textContent = ''; controls();
  });
  area.addEventListener('toggle', () => { if (!area.open) pause(); });
  document.addEventListener('visibilitychange', () => { if (document.hidden) pause(); });
  exports.addEventListener('orbitrun:language', controls);
}(typeof window !== 'undefined' ? window : globalThis));
