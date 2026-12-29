import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FakeBookmarks } from './fake-bookmarks.ts';

test('create and remove keep sibling order', async () => {
  const b = new FakeBookmarks('chromium');
  const a = await b.create({ parentId: '1', title: 'a', url: 'https://a/' });
  const c = await b.create({ parentId: '1', title: 'c', url: 'https://c/' });
  const m = await b.create({ parentId: '1', index: 1, title: 'b', url: 'https://b/' });
  assert.deepEqual(b.childIds('1'), [a.id, m.id, c.id]);
  await b.remove(m.id);
  assert.deepEqual(b.childIds('1'), [a.id, c.id]);
});

test('move within the same parent uses the index before removal', async () => {
  const b = new FakeBookmarks('chromium');
  const ids = [];
  for (const t of ['a', 'b', 'c', 'd']) ids.push((await b.create({ parentId: '1', title: t, url: `https://${t}/` })).id);
  // Move "a" to index 2: before removal [a,b,c,d] -> lands before "c".
  await b.move(ids[0]!, { parentId: '1', index: 2 });
  assert.deepEqual(b.childIds('1'), [ids[1], ids[0], ids[2], ids[3]]);
  // Move "d" to index 0.
  await b.move(ids[3]!, { parentId: '1', index: 0 });
  assert.deepEqual(b.childIds('1'), [ids[3], ids[1], ids[0], ids[2]]);
});

test('removeTree removes descendants', async () => {
  const b = new FakeBookmarks('firefox');
  const f = await b.create({ parentId: 'toolbar_____', title: 'F' });
  await b.create({ parentId: f.id, title: 'x', url: 'https://x/' });
  await assert.rejects(b.remove(f.id));
  await b.removeTree(f.id);
  assert.deepEqual(b.childIds('toolbar_____'), []);
  await assert.rejects(b.removeTree('toolbar_____'), /root/);
});

test('Firefox separators, and none in Chromium', async () => {
  const ff = new FakeBookmarks('firefox');
  await ff.create({ parentId: 'menu________', type: 'separator' });
  const tree = await ff.getTree();
  assert.equal(tree[0]?.children?.[0]?.children?.[0]?.type, 'separator');
  await assert.rejects(new FakeBookmarks('chromium').create({ parentId: '1', type: 'separator' }));
});
