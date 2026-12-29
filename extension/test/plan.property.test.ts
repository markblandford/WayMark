// Property test: for many random (current, target) tree pairs, planning and
// applying on the fake browser reaches exactly the target, and bookmarks
// whose URL is unique in both trees keep their identity.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applyTree } from '../src/apply.ts';
import { canonical } from '../src/canonical.ts';
import { mapTree } from '../src/map.ts';
import type { NativeNode, Node, Roots } from '../src/tree.ts';
import { bm, empty, folder, seed, sep } from './seed.ts';

// mulberry32: a tiny seeded PRNG, so failures are reproducible.
function rng(seed: number) {
  return () => {
    seed |= 0; seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function randomNodes(r: () => number, depth: number, urls: () => string): Node[] {
  const n = Math.floor(r() * 6);
  return Array.from({ length: n }, (): Node => {
    const x = r();
    if (x < 0.1) return sep();
    if (x < 0.3 && depth < 3) return folder(`F${Math.floor(r() * 5)}`, randomNodes(r, depth + 1, urls));
    return bm(`T${Math.floor(r() * 4)}`, urls());
  });
}

function randomTree(r: () => number): Roots {
  // A small URL space, so trees share URLs and duplicates happen.
  const urls = () => `https://u${Math.floor(r() * 25)}.example/`;
  const t = empty();
  for (const name of ['toolbar', 'menu', 'other', 'mobile'] as const) t[name] = randomNodes(r, 0, urls);
  return t;
}

/** Target = current with random edits, so most items survive (tests identity). */
function mutate(r: () => number, t: Roots): Roots {
  const out = structuredClone(t);
  const lists: Node[][] = [];
  const collect = (ns: Node[]) => { lists.push(ns); ns.forEach((n) => n.type === 'folder' && collect(n.children)); };
  (['toolbar', 'menu', 'other', 'mobile'] as const).forEach((k) => collect(out[k]));
  const edits = 1 + Math.floor(r() * 5);
  for (let i = 0; i < edits; i++) {
    const from = lists[Math.floor(r() * lists.length)]!;
    const to = lists[Math.floor(r() * lists.length)]!;
    const op = r();
    if (op < 0.3 && from.length) { // move an item (possibly into its own descendant: skip that case)
      const [n] = from.splice(Math.floor(r() * from.length), 1);
      if (n && !(n.type === 'folder' && contains(n, to))) to.splice(Math.floor(r() * (to.length + 1)), 0, n);
    } else if (op < 0.5 && from.length) {
      from.splice(Math.floor(r() * from.length), 1);
    } else if (op < 0.7 && from.length) {
      const n = from[Math.floor(r() * from.length)]!;
      if (n.type !== 'separator') n.title += '!';
    } else if (op < 0.85) {
      to.splice(Math.floor(r() * (to.length + 1)), 0, bm(`New${i}`, `https://new${i}.example/`));
    } else {
      from.reverse();
    }
  }
  return out;
}

function contains(f: Node, list: Node[]): boolean {
  if (f.type !== 'folder') return false;
  return f.children === list || f.children.some((c) => contains(c, list));
}

function uniqueUrlIds(tree: NativeNode[]): Map<string, string> {
  const count = new Map<string, number>();
  const ids = new Map<string, string>();
  const walk = (ns: NativeNode[]) => ns.forEach((n) => {
    if (n.url) { count.set(n.url, (count.get(n.url) ?? 0) + 1); ids.set(n.url, n.id); }
    walk(n.children ?? []);
  });
  walk(tree);
  for (const [u, c] of count) if (c > 1) ids.delete(u);
  return ids;
}

function urlsOf(t: Roots): Map<string, number> {
  const m = new Map<string, number>();
  const walk = (ns: Node[]) => ns.forEach((n) => {
    if (n.type === 'bookmark') m.set(n.url, (m.get(n.url) ?? 0) + 1);
    if (n.type === 'folder') walk(n.children);
  });
  (['toolbar', 'menu', 'other', 'mobile'] as const).forEach((k) => walk(t[k]));
  return m;
}

for (const layout of ['chromium', 'firefox'] as const) {
  test(`random trees: plan and apply reach the target and keep unchanged IDs (${layout})`, async () => {
    for (let s = 1; s <= 200; s++) {
      const r = rng(s * 7919);
      const current = randomTree(r);
      const target = r() < 0.75 ? mutate(r, current) : randomTree(r);
      const { b, menuFolderId } = await seed(layout, current);
      const before = uniqueUrlIds(await b.getTree());

      const res = await applyTree(target, { read: () => b.getTree(), writer: b, yieldNow: async () => {} }, { menuFolderId });
      assert.ok(res.ok, `seed ${s}: result differs from target`);
      assert.equal(canonical(mapTree(await b.getTree(), { menuFolderId: res.menuFolderId }).roots), canonical(target), `seed ${s}`);

      // A bookmark whose URL is unique in both trees must keep its ID.
      const targetUrls = urlsOf(target);
      const after = uniqueUrlIds(await b.getTree());
      for (const [url, id] of before) {
        if (targetUrls.get(url) === 1) assert.equal(after.get(url), id, `seed ${s}: ${url} lost its identity`);
      }
    }
  });
}
