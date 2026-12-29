import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applyTree } from '../src/apply.ts';
import { bm, empty, seed } from './seed.ts';

test('large apply runs in batches and yields', async () => {
  const { b } = await seed('chromium', empty());
  const t = empty();
  t.other = Array.from({ length: 2000 }, (_, i) => bm(`Item ${i}`, `https://item${i}.example/`));
  let yields = 0;
  const r = await applyTree(t, { read: () => b.getTree(), writer: b, yieldNow: async () => { yields++; } });
  assert.ok(r.ok);
  assert.equal(r.operations, 2000);
  assert.equal(yields, 2000 / 25 - 1, 'a yield between every batch of 25');
});

test('an edit during apply fails verification and records nothing', async () => {
  const { b } = await seed('firefox', empty());
  const t = empty();
  t.toolbar = Array.from({ length: 60 }, (_, i) => bm(`B${i}`, `https://b${i}.example/`));
  let edited = false;
  const r = await applyTree(t, {
    read: () => b.getTree(),
    writer: b,
    yieldNow: async () => {
      // The user adds a bookmark between batches.
      if (!edited) { edited = true; await b.create({ parentId: 'unfiled_____', title: 'User edit', url: 'https://user.example/' }); }
    },
  });
  assert.equal(r.ok, false);
  assert.ok(r.mapped.roots.other.some((n) => n.type === 'bookmark' && n.title === 'User edit'), 'the user edit survives');
});
