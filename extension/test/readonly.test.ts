// Proves "never change the browser's bookmarks" structurally: only the
// adapter may touch chrome.bookmarks, and no bookmark write method appears
// anywhere in the sources or the built extension.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const root = new URL('..', import.meta.url).pathname;
const WRITES = /\bbookmarks\s*\.\s*(create|update|move|remove|removeTree)\b/;

function files(dir: string, ext: string): string[] {
  if (!existsSync(dir)) return [];
  return readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((d) => d.isFile() && d.name.endsWith(ext))
    .map((d) => join(d.parentPath, d.name));
}

test('only browser.ts references chrome.bookmarks', () => {
  const offenders = files(join(root, 'src'), '.ts')
    .filter((f) => !f.endsWith('/browser.ts'))
    .filter((f) => readFileSync(f, 'utf8').includes('chrome.bookmarks'));
  assert.deepEqual(offenders, []);
});

test('no bookmark write API in src or dist', () => {
  const all = [...files(join(root, 'src'), '.ts'), ...files(join(root, 'dist'), '.js')];
  assert.ok(all.length > 0);
  const offenders = all.filter((f) => WRITES.test(readFileSync(f, 'utf8')));
  assert.deepEqual(offenders, []);
});
