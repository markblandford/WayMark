import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applyTree } from '../src/apply.ts';
import { canonical } from '../src/canonical.ts';
import { mapTree } from '../src/map.ts';
import { plan } from '../src/plan.ts';
import type { Roots } from '../src/tree.ts';
import type { FakeBookmarks } from './fake-bookmarks.ts';
import { bm, empty, folder, seed, sep } from './seed.ts';

const deps = (b: FakeBookmarks) => ({ read: () => b.getTree(), writer: b, yieldNow: async () => {} });

function base(): Roots {
  const r = empty();
  r.toolbar = [folder('Work', [bm('Go'), bm('Rust'), bm('Zig')]), bm('News')];
  r.other = [folder('Reading', [bm('Paper'), bm('Blog')]), bm('Misc')];
  return r;
}

/** All bookmark ids by title, for identity checks. */
async function idsByTitle(b: FakeBookmarks): Promise<Map<string, string>> {
  const out = new Map<string, string>();
  const walk = (ns: { id: string; title: string; url?: string; children?: unknown[] }[]) =>
    ns.forEach((n) => { if (n.url) out.set(n.title, n.id); walk((n.children ?? []) as never); });
  walk((await b.getTree())[0]!.children as never);
  return out;
}

test('unchanged tree plans nothing', async () => {
  for (const layout of ['chromium', 'firefox'] as const) {
    const t = base();
    t.menu = [bm('Menu item'), sep()];
    const { b, menuFolderId } = await seed(layout, t);
    assert.deepEqual(plan(await b.getTree(), t, { menuFolderId }).ops, [], layout);
  }
});

test('one bookmark moved plans exactly one move', async () => {
  const { b } = await seed('chromium', base());
  const before = await idsByTitle(b);
  const t = base();
  const work = t.toolbar[0]!;
  if (work.type === 'folder') work.children.splice(1, 1); // take Rust out of Work
  const reading = t.other[0]!;
  if (reading.type === 'folder') reading.children.push(bm('Rust'));
  const r = await applyTree(t, deps(b));
  assert.ok(r.ok);
  assert.deepEqual(b.calls, [`move ${before.get('Rust')}`]);
  assert.deepEqual(await idsByTitle(b), before, 'every bookmark kept its identity');
});

test('renamed bookmark is updated in place', async () => {
  const { b } = await seed('firefox', base());
  const before = await idsByTitle(b);
  const t = base();
  t.toolbar[1] = bm('Daily news', 'https://news.example/');
  const r = await applyTree(t, deps(b));
  assert.ok(r.ok);
  assert.deepEqual(b.calls, [`update ${before.get('News')}`]);
});

test('moved across folders keeps identity', async () => {
  // A Chromium that syncs with a phone, so it has a real Mobile root.
  const { b } = await seed('chromium', base(), { mobileRoot: true });
  const before = await idsByTitle(b);
  const t = base();
  const work = t.toolbar[0]!;
  if (work.type === 'folder') work.children = [];
  t.mobile = [bm('Go'), bm('Rust'), bm('Zig')];
  const r = await applyTree(t, deps(b));
  assert.ok(r.ok);
  assert.equal(b.calls.filter((c) => c.startsWith('create') || c.startsWith('remove')).length, 0);
  const after = await idsByTitle(b);
  for (const name of ['Go', 'Rust', 'Zig']) assert.equal(after.get(name), before.get(name));
});

test('new and removed items', async () => {
  const { b } = await seed('firefox', base());
  const t = base();
  t.other = [bm('Misc'), folder('New folder', [bm('Fresh')])]; // Reading removed
  const r = await applyTree(t, deps(b));
  assert.ok(r.ok);
  assert.deepEqual(b.calls.filter((c) => !c.startsWith('move')).sort(),
    ['create Fresh', 'create New folder', `removeTree ${b.calls.find((c) => c.startsWith('removeTree'))!.split(' ')[1]}`].sort());
});

test('reordering within a folder', async () => {
  const { b } = await seed('chromium', base());
  const t = base();
  const work = t.toolbar[0]!;
  if (work.type === 'folder') work.children.reverse();
  const r = await applyTree(t, deps(b));
  assert.ok(r.ok);
  assert.ok(b.calls.every((c) => c.startsWith('move')));
  assert.ok(b.calls.length <= 2, `reversing 3 items needs at most 2 moves, got ${b.calls.length}`);
});

test('never touches root folders', async () => {
  const { b } = await seed('firefox', base());
  const r = await applyTree(empty(), deps(b));
  assert.ok(r.ok);
  const tree = await b.getTree();
  assert.equal(tree[0]!.children!.length, 4, 'all four roots still there');
  for (const c of b.calls) assert.ok(!/(toolbar_____|menu________|unfiled_____|mobile______)$/.test(c), c);
});

test('menu and separators become stand-ins in Chromium and the menu folder is removed when menu is empty', async () => {
  const { b } = await seed('chromium', empty());
  const t = empty();
  t.menu = [bm('From Firefox menu'), sep()];
  t.toolbar = [bm('A'), sep(), bm('B')];
  const r = await applyTree(t, deps(b));
  assert.ok(r.ok);
  assert.ok(r.menuFolderId);
  const other = (await b.getTree())[0]!.children!.find((c) => c.id === '2')!;
  assert.equal(other.children!.at(-1)!.title, 'Bookmarks Menu');
  const menuBack = mapTree(await b.getTree(), { menuFolderId: r.menuFolderId }).roots.menu;
  assert.deepEqual(menuBack.map((n) => n.type), ['bookmark', 'separator']);
  assert.equal(menuBack[0]?.type === 'bookmark' && menuBack[0].title, 'From Firefox menu');

  // Menu emptied: the stand-in folder goes.
  const t2 = structuredClone(t);
  t2.menu = [];
  const r2 = await applyTree(t2, deps(b), { menuFolderId: r.menuFolderId });
  assert.ok(r2.ok);
  assert.equal(r2.menuFolderId, undefined);
  const other2 = (await b.getTree())[0]!.children!.find((c) => c.id === '2')!;
  assert.equal(other2.children!.length, 0);
  assert.equal(canonical(mapTree(await b.getTree()).roots), canonical(t2));
});

test("Chromium's own spelling of an address is no change, now or later", async () => {
  const t = empty();
  t.toolbar = [folder('Work', [bm('Example', 'https://Example.com'), bm('Spaced', 'https://example.com/a b'), bm('Config', 'about:config')])];
  const { b } = await seed('chromium', empty());
  const first = await applyTree(t, deps(b));
  assert.equal(first.ok, true, 'applied, allowing for the rewrites');
  // The browser now holds its own spellings; planning again changes nothing.
  assert.deepEqual(plan(await b.getTree(), t).ops, []);
  b.calls = [];
  const again = await applyTree(t, deps(b));
  assert.equal(again.ok, true);
  assert.deepEqual(b.calls, [], 'no updates to "correct" the spelling');
});


// ---- the Mobile bookmarks stand-in (specs/bookmark-sync) --------------------

const otherChildren = async (b: FakeBookmarks) => (await b.getTree())[0]!.children!.find((c) => c.id === '2')!.children!;

test('without a Mobile root, Mobile bookmarks go into a stand-in after the menu stand-in', async () => {
  const { b } = await seed('chromium', empty());
  const t = empty();
  t.other = [bm('Kept')];
  t.menu = [bm('Menu item')];
  t.mobile = [bm('Phone one'), bm('Phone two')];
  const r = await applyTree(t, deps(b));
  assert.ok(r.ok);
  assert.deepEqual((await otherChildren(b)).map((c) => c.title), ['Kept', 'Bookmarks Menu', 'Mobile bookmarks']);
  assert.ok(r.mobileFolderId && r.menuFolderId);
  assert.equal(canonical(mapTree(await b.getTree(), r).roots), canonical(t), 'both map back');
  // Applying again changes nothing.
  b.calls = [];
  assert.deepEqual(plan(await b.getTree(), t, r).ops, []);
});

test('the stand-in is removed when Mobile bookmarks become empty', async () => {
  const start = empty();
  start.mobile = [bm('Phone')];
  const { b, mobileFolderId } = await seed('chromium', start);
  const r = await applyTree(empty(), deps(b), { ...(mobileFolderId && { mobileFolderId }) });
  assert.ok(r.ok);
  assert.deepEqual(await otherChildren(b), []);
  assert.equal(r.mobileFolderId, undefined);
});

test('with a real Mobile root, no stand-in is made, and a leftover one is emptied into it and removed', async () => {
  const t = empty();
  t.mobile = [bm('Phone')];
  const real = await seed('chromium', empty(), { mobileRoot: true });
  const r = await applyTree(t, deps(real.b));
  assert.ok(r.ok);
  assert.deepEqual(await otherChildren(real.b), [], 'no stand-in');
  // A stand-in left from before Chrome had the real folder.
  const withBoth = await seed('chromium', empty(), { mobileRoot: true });
  const standIn = await withBoth.b.create({ parentId: '2', title: 'Mobile bookmarks' });
  const phone = await withBoth.b.create({ parentId: standIn.id, title: 'Phone', url: 'https://phone.example/' });
  const r2 = await applyTree(t, deps(withBoth.b), { mobileFolderId: standIn.id });
  assert.ok(r2.ok, JSON.stringify(r2.differs));
  assert.deepEqual(await otherChildren(withBoth.b), [], 'the leftover stand-in is gone');
  const mobileRoot = (await withBoth.b.getTree())[0]!.children!.find((c) => c.id === '3')!;
  assert.deepEqual(mobileRoot.children!.map((c) => c.id), [phone.id], 'the same bookmark, moved');
});
