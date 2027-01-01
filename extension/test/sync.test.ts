import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applyTree } from '../src/apply.ts';
import { canonical } from '../src/canonical.ts';
import { mapTree } from '../src/map.ts';
import { runSync, type State, type SyncDeps, type Trigger } from '../src/sync.ts';
import type { Roots } from '../src/tree.ts';
import type { FakeBookmarks, Layout } from './fake-bookmarks.ts';
import { FakeServer } from './fake-server.ts';
import { bm, empty, folder, seed } from './seed.ts';

const NOW = new Date('2026-12-29T12:00:00Z');

function deps(b: FakeBookmarks, server: FakeServer | undefined): SyncDeps {
  return {
    client: server?.client(),
    readTree: () => b.getTree(),
    applyTree: (target, standIns) =>
      applyTree(target, { read: () => b.getTree(), writer: b, yieldNow: async () => {} }, standIns ?? {}),
    now: () => NOW,
  };
}

function tree(...titles: string[]): Roots {
  const r = empty();
  r.toolbar = [folder('Work', titles.map((t) => bm(t)))];
  return r;
}

/** A browser and server that have synced `t` as version 1 (or v versions). */
async function synced(layout: Layout, t: Roots) {
  const server = new FakeServer();
  const { b } = await seed(layout, t);
  let state: State = { status: 'ok' };
  state = await runSync(deps(b, server), state, 'sync-now');
  assert.equal(state.status, 'ok');
  return { server, b, state };
}

const localTree = async (b: FakeBookmarks) => canonical(mapTree(await b.getTree()).roots);

// ---- checks -------------------------------------------------------------

test('nothing new', async () => {
  const { server, b, state } = await synced('chromium', tree('Go'));
  server.calls = [];
  const next = await runSync(deps(b, server), state, 'focus');
  assert.deepEqual(server.calls, ['pull 1'], 'a single conditional pull');
  assert.deepEqual(next, state);
  assert.deepEqual(b.calls, []);
});

test('edit while not running counts as local changes', async () => {
  const { server, b, state } = await synced('firefox', tree('Go'));
  // Renamed while the extension was disabled: no event, only the tree differs.
  const work = (await b.getTree())[0]!.children!.find((c) => c.id === 'toolbar_____')!.children![0]!;
  await b.update(work.children![0]!.id, { title: 'Go!' });
  server.pushFromElsewhere(tree('Rust'));
  const next = await runSync(deps(b, server), state, 'focus');
  assert.equal(next.status, 'choice', 'local changes plus a newer version is a conflict');
  assert.equal(next.reason, 'conflict');
});

test('applies a newer version when clean', async () => {
  const { server, b, state } = await synced('chromium', tree('Go'));
  server.pushFromElsewhere(tree('Go', 'Rust'));
  const next = await runSync(deps(b, server), state, 'focus');
  assert.equal(next.status, 'ok');
  assert.equal(next.synced?.version, 2);
  assert.equal(await localTree(b), canonical(tree('Go', 'Rust')));
  assert.deepEqual(b.calls, ['create Rust'], 'only the new bookmark was created');
});

test('a restore applied when clean', async () => {
  const { server, b, state } = await synced('firefox', tree('Good'));
  let s = state;
  // The browser later pushed a bad tree...
  const t = (await b.getTree())[0]!.children!.find((c) => c.id === 'toolbar_____')!.children![0]!;
  await b.update(t.children![0]!.id, { title: 'Bad' });
  s = await runSync(deps(b, server), s, 'change');
  assert.equal(s.synced?.version, 2);
  // ...and the user restored version 1 as version 3 in History.
  server.pushFromElsewhere(server.versions[0]!);
  s = await runSync(deps(b, server), s, 'sync-now');
  assert.equal(s.synced?.version, 3);
  assert.equal(await localTree(b), canonical(tree('Good')));
});

test('identical trees record the version', async () => {
  const { server, b, state } = await synced('chromium', tree('Go'));
  // The browser's own sync already copied another device's change.
  const work = (await b.getTree())[0]!.children!.find((c) => c.id === '1')!.children![0]!;
  await b.create({ parentId: work.id, title: 'Rust', url: 'https://rust.example/' });
  server.pushFromElsewhere(tree('Go', 'Rust'));
  b.calls = [];
  const next = await runSync(deps(b, server), state, 'focus');
  assert.equal(next.status, 'ok');
  assert.equal(next.synced?.version, 2);
  assert.deepEqual(b.calls, [], 'no bookmark changed');
  assert.ok(!server.calls.some((c) => c.startsWith('push 1')), 'nothing pushed');
});

test('both sides changed waits for a choice', async () => {
  const { server, b, state } = await synced('chromium', tree('Go'));
  const work = (await b.getTree())[0]!.children!.find((c) => c.id === '1')!.children![0]!;
  await b.create({ parentId: work.id, title: 'Local', url: 'https://local.example/' });
  server.pushFromElsewhere(tree('Go', 'Remote'));
  b.calls = [];
  const next = await runSync(deps(b, server), state, 'change');
  assert.equal(next.status, 'choice');
  assert.equal(next.reason, 'conflict');
  assert.deepEqual(b.calls, [], 'nothing changed in the browser');
  // While waiting, ordinary triggers do nothing.
  server.calls = [];
  for (const t of ['change', 'focus', 'sync-now'] as Trigger[]) assert.deepEqual(await runSync(deps(b, server), next, t), next);
  assert.deepEqual(server.calls, []);
});

test('focus never pushes', async () => {
  const { server, b, state } = await synced('chromium', tree('Go'));
  const work = (await b.getTree())[0]!.children!.find((c) => c.id === '1')!.children![0]!;
  await b.create({ parentId: work.id, title: 'Local', url: 'https://local.example/' });
  server.calls = [];
  await runSync(deps(b, server), state, 'focus');
  assert.deepEqual(server.calls, ['pull 1']);
  await runSync(deps(b, server), state, 'change');
  assert.ok(server.calls.includes('push 1'), 'an edit trigger pushes');
});

// ---- first sync ---------------------------------------------------------

test('first browser uploads', async () => {
  const server = new FakeServer();
  const { b } = await seed('firefox', tree('Mine'));
  const s = await runSync(deps(b, server), { status: 'ok' }, 'sync-now');
  assert.equal(s.synced?.version, 1);
  assert.equal(canonical(server.versions[0]!), canonical(tree('Mine')));
});

test('first sync on focus does not upload', async () => {
  const server = new FakeServer();
  const { b } = await seed('chromium', tree('Mine'));
  const s = await runSync(deps(b, server), { status: 'ok' }, 'focus');
  assert.equal(server.current, 0, 'nothing pushed');
  assert.equal(s.synced, undefined);
});

test('second browser waits for a first-sync choice', async () => {
  const server = new FakeServer();
  server.pushFromElsewhere(tree('Theirs'));
  const { b } = await seed('chromium', tree('Mine'));
  const s = await runSync(deps(b, server), { status: 'ok' }, 'sync-now');
  assert.equal(s.status, 'choice');
  assert.equal(s.reason, 'first-sync');
  assert.deepEqual(b.calls, []);
});

test('second browser already identical records', async () => {
  const server = new FakeServer();
  server.pushFromElsewhere(tree('Same'));
  const { b } = await seed('chromium', tree('Same'));
  const s = await runSync(deps(b, server), { status: 'ok' }, 'focus');
  assert.equal(s.status, 'ok');
  assert.equal(s.synced?.version, 1);
});

test('an install paused by the backup-only release goes through first sync', async () => {
  const server = new FakeServer();
  server.pushFromElsewhere(tree('Theirs'));
  const { b } = await seed('chromium', tree('Mine'));
  const old = { status: 'paused', reason: 'changed-elsewhere', base: 4 } as unknown as State;
  const s = await runSync(deps(b, server), old, 'sync-now');
  assert.equal(s.status, 'choice');
  assert.equal(s.reason, 'first-sync');
});

// ---- choices -----------------------------------------------------------

async function conflicted(layout: Layout = 'chromium') {
  const { server, b, state } = await synced(layout, tree('Go'));
  const root = layout === 'chromium' ? '1' : 'toolbar_____';
  const work = (await b.getTree())[0]!.children!.find((c) => c.id === root)!.children![0]!;
  await b.create({ parentId: work.id, title: 'Local only', url: 'https://localonly.example/' });
  server.pushFromElsewhere(tree('Go', 'Remote'));
  const waiting = await runSync(deps(b, server), state, 'change');
  assert.equal(waiting.status, 'choice');
  b.calls = [];
  return { server, b, waiting };
}

test("use WayMark's saves a snapshot then applies", async () => {
  const { server, b, waiting } = await conflicted();
  const s = await runSync(deps(b, server), waiting, 'choose-waymark');
  assert.equal(s.status, 'ok');
  assert.equal(s.synced?.version, 2);
  assert.equal(server.snapshots.length, 1);
  assert.equal(server.snapshots[0]!.reason, 'conflict');
  assert.equal(canonical(server.snapshots[0]!.roots), canonical(tree('Go', 'Local only')), 'the browser tree was saved');
  const tail = server.calls.slice(-2);
  assert.deepEqual(tail, ['pull -', 'snapshot conflict'], 'pull the current tree, then save the snapshot, then apply locally');
  assert.equal(await localTree(b), canonical(tree('Go', 'Remote')));
});

test('snapshot not needed still applies', async () => {
  const server = new FakeServer();
  server.pushFromElsewhere(tree('A'));
  const { b } = await seed('chromium', tree('B'));
  let s = await runSync(deps(b, server), { status: 'ok' }, 'sync-now'); // first-sync choice
  // Meanwhile another device pushed exactly this browser's tree, then a newer one... keep it simple:
  server.pushFromElsewhere(tree('B'));
  s = await runSync(deps(b, server), s, 'choose-waymark');
  assert.equal(server.snapshots.length, 0, 'identical to current: not stored');
  assert.equal(s.status, 'ok');
  assert.equal(await localTree(b), canonical(tree('B')));
});

test('snapshot failure changes nothing and keeps waiting', async () => {
  const { server, b, waiting } = await conflicted('firefox');
  server.snapshotDown = true;
  const s = await runSync(deps(b, server), waiting, 'choose-waymark');
  assert.equal(s.status, 'choice', 'the choice is offered again');
  assert.match(s.message ?? '', /Couldn't reach/);
  assert.deepEqual(b.calls, [], 'no bookmark changed');
});

test("keep this browser's pushes on top", async () => {
  const { server, b, waiting } = await conflicted();
  const s = await runSync(deps(b, server), waiting, 'choose-mine');
  assert.equal(s.status, 'ok');
  assert.equal(s.synced?.version, 3);
  assert.equal(canonical(server.versions[2]!), canonical(tree('Go', 'Local only')));
  assert.deepEqual(b.calls, [], 'the browser kept its bookmarks');
});

test("keep this browser's meeting another change waits again", async () => {
  const { server, b, waiting } = await conflicted();
  // Another device pushes between reading the current version and pushing.
  const c = server.client();
  const racing: SyncDeps = {
    ...deps(b, server),
    client: { ...c, currentVersion: async () => { const r = await c.currentVersion(); server.pushFromElsewhere(tree('Even newer')); return r; } },
  };
  const s = await runSync(racing, waiting, 'choose-mine');
  assert.equal(s.status, 'choice');
});

test('a choice is ignored when none is waiting', async () => {
  const { server, b, state } = await synced('chromium', tree('Go'));
  assert.deepEqual(await runSync(deps(b, server), state, 'choose-waymark'), state);
});

// ---- failures -----------------------------------------------------------

test('does nothing when unconfigured', async () => {
  const { b } = await seed('chromium', tree('Go'));
  assert.deepEqual(await runSync(deps(b, undefined), { status: 'unconfigured' }, 'sync-now'), { status: 'unconfigured' });
});

test('network error is shown and retried at the next check', async () => {
  const { server, b, state } = await synced('chromium', tree('Go'));
  server.down = true;
  const failed = await runSync(deps(b, server), state, 'focus');
  assert.equal(failed.status, 'error');
  assert.equal(failed.synced?.version, 1, 'what was synced is kept');
  server.down = false;
  const ok = await runSync(deps(b, server), failed, 'focus');
  assert.equal(ok.status, 'ok');
});

test('an Inbox-only key stops syncing like a rejected key, changing nothing', async () => {
  const { server, b, state } = await synced('chromium', tree('Go'));
  const before = await localTree(b);
  const d = deps(b, server);
  const inboxOnly = { kind: 'unauthorized', inboxOnly: true } as const;
  d.client = { ...d.client!, pull: async () => inboxOnly, push: async () => inboxOnly };
  const after = await runSync(d, state, 'sync-now');
  assert.equal(after.status, 'key-rejected');
  assert.deepEqual(await localTree(b), before);
});

// ---- restored or reset (specs/bookmark-sync) --------------------------------

/** A browser synced at version 3 (Go; Go, Rust; Go, Rust, Zig), with tags. */
async function syncedAt3() {
  const s = await synced('chromium', tree('Go'));
  s.server.pushFromElsewhere(tree('Go', 'Rust'));
  s.server.pushFromElsewhere(tree('Go', 'Rust', 'Zig'));
  const state = await runSync(deps(s.b, s.server), s.state, 'focus');
  assert.equal(state.synced?.version, 3);
  assert.ok(state.synced?.tag, 'the tag is recorded');
  return { ...s, state };
}

test('a restored backup asks instead of applying, and changes nothing', async () => {
  const { server, b, state } = await syncedAt3();
  server.restore(1);
  const before = await localTree(b);
  const next = await runSync(deps(b, server), state, 'focus');
  assert.equal(next.status, 'choice');
  assert.equal(next.reason, 'reset');
  assert.equal(await localTree(b), before);
});

test('a server rebuilt empty asks, and removes nothing', async () => {
  const { server, b, state } = await syncedAt3();
  server.restore(0);
  const next = await runSync(deps(b, server), state, 'sync-now');
  assert.equal(next.reason, 'reset');
  assert.equal(await localTree(b), canonical(tree('Go', 'Rust', 'Zig')));
});

test('saves since the restore that pass our number still ask', async () => {
  const { server, b, state } = await syncedAt3();
  server.restore(1);
  for (const extra of ['A', 'B', 'C', 'D']) server.pushFromElsewhere(tree('Go', extra)); // now version 5
  const next = await runSync(deps(b, server), state, 'focus');
  assert.equal(next.reason, 'reset');
  assert.equal(await localTree(b), canonical(tree('Go', 'Rust', 'Zig')));
});

test('a reused number with a new tag is not mistaken for ours', async () => {
  const { server, b, state } = await syncedAt3();
  server.restore(2);
  server.pushFromElsewhere(tree('Go', 'Other')); // a new version 3
  const next = await runSync(deps(b, server), state, 'focus');
  assert.equal(next.reason, 'reset', 'not "nothing new"');
  // And a local edit can't be pushed on top by number: the base tag is checked.
  const r = await server.client().push(3, tree('Go', 'Mine'), state.synced?.tag);
  assert.equal(r.kind, 'stale');
});

test('a restore in History is not a reset', async () => {
  const { server, b, state } = await syncedAt3();
  server.pushFromElsewhere(tree('Go')); // History: restore version 1 as version 4
  const next = await runSync(deps(b, server), state, 'focus');
  assert.equal(next.status, 'ok');
  assert.equal(next.synced?.version, 4);
  assert.equal(await localTree(b), canonical(tree('Go')));
});

test("after a reset, use WayMark's saves a snapshot then applies", async () => {
  const { server, b, state } = await syncedAt3();
  server.restore(1);
  const asked = await runSync(deps(b, server), state, 'focus');
  const done = await runSync(deps(b, server), asked, 'choose-waymark');
  assert.equal(done.status, 'ok');
  assert.equal(server.snapshots.length, 1);
  assert.equal(server.snapshots[0]?.reason, 'conflict');
  assert.equal(canonical(server.snapshots[0]!.roots), canonical(tree('Go', 'Rust', 'Zig')));
  assert.equal(await localTree(b), canonical(tree('Go')));
  assert.equal(done.synced?.version, 1);
});

test("after a reset, keep this browser's pushes on top", async () => {
  const { server, b, state } = await syncedAt3();
  server.restore(1);
  const asked = await runSync(deps(b, server), state, 'focus');
  const done = await runSync(deps(b, server), asked, 'choose-mine');
  assert.equal(done.status, 'ok');
  assert.equal(done.synced?.version, 2);
  assert.equal(canonical(server.versions[1]!), canonical(tree('Go', 'Rust', 'Zig')));
  assert.equal(canonical(server.versions[0]!), canonical(tree('Go')), 'the restored version stays in History');
});

test('restored bookmarks identical to ours are recorded without asking', async () => {
  const { server, b, state } = await syncedAt3();
  server.restore(0);
  server.pushFromElsewhere(tree('Go', 'Rust', 'Zig'));
  const next = await runSync(deps(b, server), state, 'focus');
  assert.equal(next.status, 'ok');
  assert.equal(next.synced?.version, 1);
});

test('an install that stored only a number applies a newer version and records its tag', async () => {
  const { server, b, state } = await syncedAt3();
  const old: State = { ...state, synced: { version: 3, hash: state.synced!.hash } };
  server.pushFromElsewhere(tree('Go', 'Rust', 'Zig', 'Odin'));
  const next = await runSync(deps(b, server), old, 'focus');
  assert.equal(next.status, 'ok');
  assert.equal(next.synced?.version, 4);
  assert.equal(next.synced?.tag, server.currentTag);
});

test('an install that stored only a number still asks when the number goes backwards', async () => {
  const { server, b, state } = await syncedAt3();
  const old: State = { ...state, synced: { version: 3, hash: state.synced!.hash } };
  server.restore(1);
  const next = await runSync(deps(b, server), old, 'focus');
  assert.equal(next.reason, 'reset');
  assert.equal(await localTree(b), canonical(tree('Go', 'Rust', 'Zig')));
});

// ---- addresses a browser rewrites (specs/bookmark-sync) ---------------------

/** A tree as Firefox might have saved it: spellings Chromium rewrites. */
function firefoxSpellings(extra: string[] = []): Roots {
  const r = empty();
  r.toolbar = [folder('Work', [
    { type: 'bookmark', title: 'Example', url: 'https://Example.com' },
    { type: 'bookmark', title: 'Spaced', url: 'https://example.com/a b' },
    { type: 'bookmark', title: 'Config', url: 'about:config' },
    ...extra.map((t) => bm(t)),
  ])];
  return r;
}

test('the first sync in Chromium of bookmarks saved in Firefox completes', async () => {
  const server = new FakeServer();
  server.pushFromElsewhere(firefoxSpellings());
  const { b } = await seed('chromium', empty());
  const asked = await runSync(deps(b, server), { status: 'ok' }, 'sync-now');
  // An empty browser: the first sync asks, then the user chooses WayMark's.
  const done = asked.status === 'choice' ? await runSync(deps(b, server), asked, 'choose-waymark') : asked;
  assert.equal(done.status, 'ok', done.message);
  assert.equal(done.synced?.version, 1);
});

/** A Chromium browser that has synced Firefox's spellings (first sync done). */
async function chromiumSyncedFromFirefox() {
  const server = new FakeServer();
  server.pushFromElsewhere(firefoxSpellings());
  const { b } = await seed('chromium', empty());
  let state = await runSync(deps(b, server), { status: 'ok' }, 'sync-now');
  state = await runSync(deps(b, server), state, 'choose-waymark');
  assert.equal(state.status, 'ok', state.message);
  return { server, b, state };
}

test('after syncing Firefox spellings in Chromium, the next check changes and sends nothing', async () => {
  const { server, b, state } = await chromiumSyncedFromFirefox();
  b.calls = [];
  server.calls = [];
  const next = await runSync(deps(b, server), state, 'sync-now');
  assert.equal(next.status, 'ok');
  assert.deepEqual(b.calls, [], 'no bookmark writes');
  assert.ok(!server.calls.some((c) => c.startsWith('push')), `no push: ${server.calls}`);
  assert.equal(server.current, 1);
});

test("a change in Chromium is sent with WayMark's spellings of the other addresses", async () => {
  const { server, b, state } = await chromiumSyncedFromFirefox();
  const work = (await b.getTree())[0]!.children![0]!.children![0]!; // Bookmarks bar › Work
  await b.create({ parentId: work.id, title: 'New', url: 'https://new.example/' });
  const next = await runSync(deps(b, server), state, 'change');
  assert.equal(next.status, 'ok', next.message);
  assert.equal(server.current, 2);
  assert.equal(canonical(server.versions[1]!), canonical(firefoxSpellings(['New'])).replace('https://New.example/', 'https://new.example/'));
  const urls = JSON.stringify(server.versions[1]);
  for (const u of ['https://Example.com', 'https://example.com/a b', 'about:config']) assert.ok(urls.includes(JSON.stringify(u)), `${u} kept`);
  assert.ok(!urls.includes('chrome://config'), 'no chrome:// address reached WayMark');
});

test('an address the user changed in Chromium is sent as changed', async () => {
  const { server, b, state } = await chromiumSyncedFromFirefox();
  const work = (await b.getTree())[0]!.children![0]!.children![0]!;
  const example = work.children!.find((n) => n.title === 'Example')!;
  await b.update(example.id, { url: 'https://example.org/' });
  await runSync(deps(b, server), state, 'change');
  const urls = JSON.stringify(server.versions[1]);
  assert.ok(urls.includes('"https://example.org/"'), 'the new address');
  assert.ok(!urls.includes('"https://Example.com"'), 'not the old one');
  assert.ok(urls.includes('"about:config"'), 'the others keep their spelling');
});

test('a failed apply says which bookmark differs', async () => {
  const server = new FakeServer();
  server.pushFromElsewhere(firefoxSpellings());
  const { b } = await seed('chromium', empty());
  const d = deps(b, server);
  d.applyTree = async () => ({ ok: false, mapped: mapTree(await b.getTree()), operations: 0, differs: { path: 'Toolbar › Work', title: 'Go blog' } });
  const asked = await runSync(d, { status: 'ok' }, 'sync-now');
  const failed = await runSync(d, asked, 'choose-waymark');
  assert.equal(failed.status, 'error');
  assert.equal(failed.message, "Sync didn't complete: 'Go blog' in Toolbar › Work isn't as WayMark has it. It will try again at the next check.");
});

// ---- Mobile bookmarks in Chromium without a Mobile root (specs/bookmark-sync) ----

test('syncing Mobile bookmarks into Chromium without a Mobile folder completes', async () => {
  const server = new FakeServer();
  const r = empty();
  r.mobile = [bm('Phone one'), bm('Phone two')];
  server.pushFromElsewhere(r);
  const { b } = await seed('chromium', empty());
  const asked = await runSync(deps(b, server), { status: 'ok' }, 'sync-now');
  const done = asked.status === 'choice' ? await runSync(deps(b, server), asked, 'choose-waymark') : asked;
  assert.equal(done.status, 'ok', done.message);
  const other = (await b.getTree())[0]!.children!.find((c) => c.id === '2')!;
  const last = other.children![other.children!.length - 1]!;
  assert.equal(last.title, 'Mobile bookmarks');
  assert.deepEqual(last.children!.map((c) => c.title), ['Phone one', 'Phone two']);
});

test('a bookmark added to the stand-in in Chromium is sent in Mobile bookmarks', async () => {
  const server = new FakeServer();
  const r = empty();
  r.mobile = [bm('Phone one')];
  server.pushFromElsewhere(r);
  const { b } = await seed('chromium', empty());
  let state = await runSync(deps(b, server), { status: 'ok' }, 'sync-now');
  state = await runSync(deps(b, server), state, 'choose-waymark');
  assert.equal(state.status, 'ok', state.message);
  assert.ok(state.mobileFolderId, 'the stand-in is remembered');
  await b.create({ parentId: state.mobileFolderId!, title: 'Added in Chrome', url: 'https://added.example/' });
  const next = await runSync(deps(b, server), state, 'change');
  assert.equal(next.status, 'ok', next.message);
  const v = server.versions[server.current - 1]!;
  assert.deepEqual(v.mobile.map((n) => n.type === 'bookmark' && n.title), ['Phone one', 'Added in Chrome']);
  assert.ok(!JSON.stringify(v.other).includes('Mobile bookmarks'), 'no stand-in folder reached WayMark');
});
