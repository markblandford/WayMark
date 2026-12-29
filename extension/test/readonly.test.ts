// Bookmark writes are confined: only browser.ts touches the browser's
// bookmark write API, and only apply.ts calls the resulting writer.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const root = new URL('..', import.meta.url).pathname;

function files(dir: string, ext: string): string[] {
  if (!existsSync(dir)) return [];
  return readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((d) => d.isFile() && d.name.endsWith(ext))
    .map((d) => join(d.parentPath, d.name));
}

test('bookmark writes only in browser.ts', () => {
  const WRITES = /\bbookmarks\s*\.\s*(create|update|move|remove|removeTree)\b/;
  const all = [...files(join(root, 'src'), '.ts'), ...files(join(root, 'dist'), '.js')];
  assert.ok(all.length > 0);
  const offenders = all.filter((f) => !/browser\.(ts|js)$/.test(f) && WRITES.test(readFileSync(f, 'utf8')));
  assert.deepEqual(offenders, []);
});

test('only apply.ts calls the write methods', () => {
  const CALLS = /\bwriter\s*\.\s*(create|update|move|remove|removeTree)\s*\(/;
  const offenders = files(join(root, 'src'), '.ts')
    .filter((f) => !f.endsWith('/apply.ts'))
    .filter((f) => CALLS.test(readFileSync(f, 'utf8')));
  assert.deepEqual(offenders, []);
});
