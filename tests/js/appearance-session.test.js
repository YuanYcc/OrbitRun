// SPDX-License-Identifier: AGPL-3.0-only
const test = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');
const fs = require('node:fs');
const path = require('node:path');

test('appearance follows the OS even when local storage is blocked', () => {
  const prefs = { matches: true, addEventListener(_, fn) { this.change = fn; } };
  const attr = {};
  const root = { setAttribute(k,v) { attr[k] = v; }, removeAttribute(k) { delete attr[k]; },
    style: { setProperty() {}, removeProperty() {} } };
  const button = { addEventListener() {} };
  const dialog = { addEventListener() {}, querySelector: () => button, querySelectorAll: () => [] };
  const ctx = { document: { documentElement: root, querySelectorAll: () => [],
    getElementById(id) { return id === 'appearance-dialog' ? dialog :
      id === 'appearance-reset' ? button : null; } },
    window: { matchMedia: () => prefs, addEventListener() {}, location: { search: '' } },
    localStorage: { getItem() { throw new Error('storage blocked'); },
      setItem() { throw new Error('storage blocked'); } }, URLSearchParams };
  const run = file => vm.runInNewContext(
    fs.readFileSync(path.join(__dirname, '../../internal/web/static', file), 'utf8'), ctx);
  run('theme-init.js');
  assert.equal(attr['data-theme'], 'dark');
  run('appearance.js');
  prefs.matches = false;
  prefs.change();
  assert.equal(attr['data-theme'], 'light');
});
