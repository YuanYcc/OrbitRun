// SPDX-License-Identifier: AGPL-3.0-only
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {openPack, limit} = require('../../internal/web/static/pet-studio.js');
const fixture = fs.readFileSync(path.join(__dirname, '../fixtures/pets/Orbit-Bot.opet'));

test('reads original neutral robot and its atlas rectangle', () => {
  const pack = openPack(fixture);
  assert.equal(pack.name, 'OrbitRun Orbit Bot');
  assert.equal(pack.period, 1100);
  assert.equal(pack.frames, 16);
});

test('rejects an invalid header, oversized file, mismatched atlas, and appended data', () => {
  const sizeEdit = Buffer.from(fixture);
  const infoLen = sizeEdit.readUInt32LE(6);
  sizeEdit.writeUInt32BE(99999, 10 + infoLen + 16);
  for (const invalid of [Buffer.from('<svg onload="javascript:">'), Buffer.alloc(limit + 1),
    sizeEdit, Buffer.concat([fixture, Buffer.from('extra')]), fixture.subarray(0, fixture.length-5)]) {
    assert.throws(() => openPack(invalid), /invalid/);
  }
});
