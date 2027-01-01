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
  assert.match(m.warnings[0] ?? '', /Managed bookmarks.*not synced/);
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

const chromium = (other: NativeNode[]): NativeNode[] => [{ id: '0', title: '', children: [
  { id: '1', title: 'Bookmarks bar', children: [] },
  { id: '2', title: 'Other bookmarks', children: other },
  { id: '3', title: 'Mobile bookmarks', children: [] },
] }];
const menuFolder = (id: string): NativeNode => ({ id, title: 'Bookmarks Menu', children: [
  { id: id + 'a', title: 'In menu', url: 'https://menu.example/' },
  { id: id + 'b', title: '────────', url: 'about:blank#waymark-separator' },
] });

test('Chromium menu folder maps to the menu root', () => {
  // By stored ID, even when it is not last.
  const byId = mapTree(chromium([menuFolder('50'), { id: '51', title: 'Later', url: 'https://later/' }]), { menuFolderId: '50' });
  assert.deepEqual(byId.roots.menu, [{ type: 'bookmark', title: 'In menu', url: 'https://menu.example/' }, { type: 'separator' }]);
  assert.deepEqual(byId.roots.other.map((n) => n.type !== 'separator' && n.title), ['Later']);
  assert.equal(byId.menuFolderId, '50');
  // Fallback: the last folder titled "Bookmarks Menu".
  const byTitle = mapTree(chromium([{ id: '60', title: 'News', url: 'https://news/' }, menuFolder('61')]));
  assert.equal(byTitle.roots.menu.length, 2);
  assert.equal(byTitle.roots.other.length, 1);
  assert.equal(byTitle.menuFolderId, '61');
});

test('a Bookmarks Menu folder that is not last stays an ordinary folder', () => {
  const m = mapTree(chromium([menuFolder('70'), { id: '71', title: 'News', url: 'https://news/' }]));
  assert.deepEqual(m.roots.menu, []);
  assert.equal(m.roots.other[0]?.type === 'folder' && m.roots.other[0].title, 'Bookmarks Menu');
  assert.equal(m.menuFolderId, undefined);
});

test('separator stand-ins map to separators in both browsers', () => {
  const c = mapTree(chromium([{ id: '80', title: '────────', url: 'about:blank#waymark-separator' }]));
  assert.deepEqual(c.roots.other, [{ type: 'separator' }]);
  const f = mapTree([{ id: 'root________', title: '', children: [
    { id: 'menu________', title: 'Bookmarks Menu', type: 'folder', children: [{ id: 'x', title: '─', url: 'about:blank#waymark-separator', type: 'bookmark' }] },
  ] }]);
  assert.deepEqual(f.roots.menu, [{ type: 'separator' }]);
  assert.equal(f.kind, 'firefox');
  assert.equal(c.kind, 'chromium');
});

// ---- Chromium stand-ins (specs/bookmark-sync) -------------------------------

const chromiumTree = (other: NativeNode[], mobileRoot?: NativeNode[]): NativeNode[] => [{
  id: '0', title: '', children: [
    { id: '1', title: 'Bookmarks bar', children: [] },
    { id: '2', title: 'Other bookmarks', children: other },
    ...(mobileRoot ? [{ id: '3', title: 'Mobile bookmarks', children: mobileRoot }] : []),
  ],
}];
const b = (id: string, title: string): NativeNode => ({ id, title, url: `https://${id}.example/` });
const f = (id: string, title: string, children: NativeNode[]): NativeNode => ({ id, title, children });

test('without a Mobile root, a last "Mobile bookmarks" folder is Mobile bookmarks', () => {
  const m = mapTree(chromiumTree([b('a', 'Kept'), f('9', 'Mobile bookmarks', [b('p', 'Phone')])]));
  assert.deepEqual(m.roots.mobile.map((n) => n.type === 'bookmark' && n.title), ['Phone']);
  assert.deepEqual(m.roots.other.map((n) => n.type === 'bookmark' && n.title), ['Kept']);
  assert.equal(m.mobileFolderId, '9');
});

test('both stand-ins, menu then mobile, are found and mapped back', () => {
  const m = mapTree(chromiumTree([b('a', 'Kept'), f('8', 'Bookmarks Menu', [b('m', 'Menu item')]), f('9', 'Mobile bookmarks', [b('p', 'Phone')])]));
  assert.equal(m.menuFolderId, '8');
  assert.equal(m.mobileFolderId, '9');
  assert.equal(m.roots.menu.length, 1);
  assert.equal(m.roots.mobile.length, 1);
  assert.equal(m.roots.other.length, 1);
});

test('a stand-in moved elsewhere in Other is still found by its remembered ID', () => {
  const m = mapTree(chromiumTree([f('9', 'Mobile bookmarks', [b('p', 'Phone')]), b('a', 'Kept')]), { mobileFolderId: '9' });
  assert.equal(m.roots.mobile.length, 1);
  assert.equal(m.roots.other.length, 1);
});

test('a "Mobile bookmarks" folder of your own that is not last stays an ordinary folder', () => {
  const m = mapTree(chromiumTree([f('9', 'Mobile bookmarks', [b('p', 'Phone')]), b('a', 'Kept')]));
  assert.equal(m.roots.mobile.length, 0);
  assert.equal(m.roots.other.length, 2);
  assert.equal(m.mobileFolderId, undefined);
});

test('with a real Mobile root, a last "Mobile bookmarks" folder is ordinary; a remembered stand-in is a leftover', () => {
  const real = mapTree(chromiumTree([f('9', 'Mobile bookmarks', [b('p', 'Phone')])], [b('r', 'Real')]));
  assert.deepEqual(real.roots.mobile.map((n) => n.type === 'bookmark' && n.title), ['Real']);
  assert.equal(real.roots.other.length, 1, 'not taken for a stand-in');
  const leftover = mapTree(chromiumTree([f('9', 'Mobile bookmarks', [b('p', 'Phone')])], [b('r', 'Real')]), { mobileFolderId: '9' });
  assert.deepEqual(leftover.roots.mobile.map((n) => n.type === 'bookmark' && n.title), ['Real', 'Phone']);
  assert.equal(leftover.roots.other.length, 0);
});
