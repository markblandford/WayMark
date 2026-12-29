import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { mapTree } from '../src/map.ts';
import type { NativeNode } from '../src/tree.ts';

const fixture = (name: string): NativeNode[] =>
  JSON.parse(readFileSync(new URL(`./fixtures/${name}`, import.meta.url), 'utf8'));

test('maps a Chromium tree', () => {
  const m = mapTree(fixture('chromium-tree.json'));
  assert.deepEqual(m.roots.toolbar.map((n) => n.type === 'separator' ? n.type : n.title), ['Work', 'Bookmarklet']);
  const work = m.roots.toolbar[0];
  assert.equal(work?.type, 'folder');
  assert.deepEqual(m.roots.other, [{ type: 'bookmark', title: 'News', url: 'https://news.example/', added: '2024-03-01T10:00:20.000Z' }]);
  assert.deepEqual(m.roots.menu, []);
  assert.deepEqual(m.roots.mobile, []);
  assert.equal(m.bookmarks, 4); // Go, untitled, Bookmarklet, News
  assert.equal(m.folders, 2); // Work, Empty
});

test('maps Firefox roots and keeps separators', () => {
  const m = mapTree(fixture('firefox-tree.json'));
  assert.deepEqual(m.roots.menu.map((n) => n.type), ['bookmark', 'separator', 'folder']);
  assert.deepEqual(m.roots.menu[1], { type: 'separator' }); // no title, no "data:" url
  assert.equal(m.roots.toolbar[0]?.type === 'bookmark' && m.roots.toolbar[0].url, 'https://go.dev/');
  assert.deepEqual(m.roots.other, []);
  // Firefox "place:" smart bookmarks are kept as ordinary bookmarks.
  const reading = m.roots.menu[2];
  assert.ok(reading?.type === 'folder' && reading.children[0]?.type === 'bookmark');
  assert.deepEqual(m.warnings, []);
});

test('skips and warns about unknown roots', () => {
  const m = mapTree(fixture('chromium-tree.json'));
  assert.equal(m.warnings.length, 1);
  assert.match(m.warnings[0] ?? '', /Managed bookmarks/);
  assert.ok(!JSON.stringify(m.roots).includes('Intranet'));
});

test('falls back to folderType when IDs differ', () => {
  const m = mapTree([{ id: 'r', title: '', children: [
    { id: 'x9', title: 'Bar', folderType: 'bookmarks-bar', children: [{ id: 'b', title: 'A', url: 'https://a/' }] },
  ] }]);
  assert.equal(m.roots.toolbar.length, 1);
});

test('converts dateAdded to added', () => {
  const m = mapTree(fixture('chromium-tree.json'));
  const work = m.roots.toolbar[0];
  assert.ok(work?.type === 'folder');
  assert.equal(work.added, '2024-03-01T10:00:00.000Z');
  assert.equal(work.children[0]?.type === 'bookmark' && work.children[0].added, '2024-03-01T10:00:05.000Z');
  // No dateAdded: no added field at all (not "undefined").
  assert.ok(!('added' in (work.children[1] ?? {})));
});

test('keeps order, empty titles and empty folders', () => {
  const m = mapTree(fixture('chromium-tree.json'));
  const work = m.roots.toolbar[0];
  assert.ok(work?.type === 'folder');
  assert.deepEqual(work.children.map((n) => n.type === 'separator' ? '-' : n.title), ['Go', '', 'Empty']);
  assert.deepEqual(work.children[2], { type: 'folder', title: 'Empty', added: '2024-03-01T10:00:10.000Z', children: [] });
  const json = JSON.stringify(m.roots);
  assert.ok(json.includes('javascript:alert(1)'));
});
