import { posix } from 'node:path';
import { expect, it } from 'vitest';

const sources = import.meta.glob(['../**/*.js', '!../test/**', '!../node_modules/**'], {
  eager: true, query: '?raw', import: 'default',
});

it('loads every dashboard module from main.js without circular static imports', () => {
  const complete = new Set();
  function visit(file, stack) {
    if (complete.has(file)) return;
    if (stack.includes(file)) throw new Error([...stack, file].join(' -> '));
    const source = sources[file];
    expect(source, file).toBeDefined();
    for (const [, specifier] of source.matchAll(/^import\s+(?:\{[^}]*\}\s+from\s+)?['"](\.[^'"]+)['"]/gm)) {
      visit(posix.join(posix.dirname(file), specifier), [...stack, file]);
    }
    complete.add(file);
  }
  visit('../main.js', []);
  expect(Object.keys(sources).filter((name) => !complete.has(name))).toEqual([]);
});

it('keeps HTML parsing in dom.js and dashboard test exports off the global object', () => {
  for (const [name, source] of Object.entries(sources)) {
    if (name !== '../dom.js') expect(source, name).not.toMatch(/\.innerHTML\s*\+?=|\.insertAdjacentHTML\s*\(/);
    expect(source, name).not.toMatch(/Object\.assign\(globalThis|window\.State\s*=/);
  }
});
