import { test } from 'node:test';
import assert from 'node:assert/strict';
import { treeHash } from '../src/canonical.ts';
import type { Roots } from '../src/tree.ts';

const a: Roots = {
  toolbar: [{ type: 'folder', title: 'Work', added: '2024-03-01T10:00:00.000Z', children: [
    { type: 'bookmark', title: 'Go', url: 'https://go.dev/', added: '2024-03-01T10:00:05.000Z' },
    { type: 'separator' },
  ] }],
  menu: [], other: [], mobile: [],
};

test('same tree hashes equal regardless of key order and added times', async () => {
  // The server's form: different key order, times without milliseconds or missing.
  const server = JSON.parse(`{"mobile":[],"other":[],"menu":[],"toolbar":[{"children":[
    {"url":"https://go.dev/","title":"Go","type":"bookmark","added":"2024-03-01T10:00:05Z"},
    {"type":"separator"}],"title":"Work","type":"folder"}]}`) as Roots;
  assert.equal(await treeHash(a), await treeHash(server));
});

test('different trees hash differently', async () => {
  const h = await treeHash(a);
  const renamed = structuredClone(a);
  (renamed.toolbar[0] as { title: string }).title = 'Work!';
  const moved: Roots = { ...a, toolbar: [], other: a.toolbar };
  const reordered = structuredClone(a);
  const f = reordered.toolbar[0];
  if (f?.type === 'folder') f.children.reverse();
  for (const other of [renamed, moved, reordered]) assert.notEqual(await treeHash(other), h);
});
