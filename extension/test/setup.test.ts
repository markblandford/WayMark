import { test } from 'node:test';
import assert from 'node:assert/strict';
import { browserName, devicesLink, firstSyncPreview, setupSteps, type SetupInput } from '../src/setup.ts';
import type { Roots } from '../src/tree.ts';

const S = { origin: 'https://wm.example', key: 'wm_k' };
const base: SetupInput = { serverInput: '', browserSyncDone: false, state: { status: 'unconfigured' } };

test('a fresh install: only the server step is available', () => {
  assert.deepEqual(setupSteps(base), {
    server: 'current', key: 'locked', save: 'locked', 'browser-sync': 'locked', 'first-sync': 'locked', complete: false,
  });
});

test('steps unlock in order', () => {
  const typed = setupSteps({ ...base, serverInput: 'https://wm.example' });
  assert.equal(typed.server, 'done');
  assert.equal(typed.key, 'current');
  assert.equal(typed.save, 'current');
  assert.equal(typed['first-sync'], 'locked');
  const saved = setupSteps({ ...base, serverInput: 'https://wm.example', settings: S, state: { status: 'ok' } });
  assert.equal(saved.key, 'done');
  assert.equal(saved.save, 'current', 'not tested yet');
  const connected = setupSteps({ ...base, serverInput: 'https://wm.example', settings: S, connected: { origin: S.origin, email: 'you@example.com' }, state: { status: 'ok' } });
  assert.equal(connected.save, 'done');
  assert.equal(connected['browser-sync'], 'current');
  assert.equal(connected['first-sync'], 'current', 'browser sync does not block');
  assert.equal(connected.complete, false);
});

test('complete after the first sync', () => {
  const done = setupSteps({
    ...base, serverInput: 'https://wm.example', settings: S, connected: { origin: S.origin, email: 'you@example.com' },
    browserSyncDone: true, state: { status: 'ok', synced: { version: 3, hash: 'h' } },
  });
  assert.equal(done['first-sync'], 'done');
  assert.equal(done['browser-sync'], 'done');
  assert.equal(done.complete, true);
});

test('a different server address starts again from the key', () => {
  const s = setupSteps({
    ...base, serverInput: 'https://other.example', settings: S, connected: { origin: S.origin, email: 'you@example.com' },
    state: { status: 'ok', synced: { version: 3, hash: 'h' } },
  });
  assert.deepEqual([s.server, s.key, s.save, s['first-sync'], s.complete], ['done', 'current', 'current', 'locked', false]);
  // A connection test for another origin doesn't count for this one.
  const stale = setupSteps({ ...base, serverInput: 'https://wm.example', settings: S, connected: { origin: 'https://old.example', email: 'x' }, state: { status: 'ok' } });
  assert.equal(stale.save, 'current');
  assert.equal(setupSteps({ ...base, serverInput: 'http://remote.example' }).server, 'current', 'invalid address');
});

const roots = (...titles: string[]): Roots => ({
  toolbar: titles.map((t) => ({ type: 'bookmark' as const, title: t, url: `https://${t}.example/` })), menu: [], other: [], mobile: [],
});
const current = { bookmarks: 1204, folders: 30, createdAt: '2026-12-31T09:00:00Z', from: 'Laptop Chrome' };

test('first sync: WayMark empty, same, or a choice with a suggestion', () => {
  assert.deepEqual(firstSyncPreview({ kind: 'ok', version: 0, roots: roots(), current: null }, { roots: roots('a', 'b'), bookmarks: 2 }),
    { kind: 'empty', browserCount: 2 });
  assert.deepEqual(firstSyncPreview({ kind: 'ok', version: 4, roots: roots('a', 'b'), current: { ...current, bookmarks: 2 } }, { roots: roots('a', 'b'), bookmarks: 2 }),
    { kind: 'same', count: 2 });
  assert.deepEqual(firstSyncPreview({ kind: 'ok', version: 4, roots: roots('x'), current }, { roots: roots('a'), bookmarks: 37 }), {
    kind: 'choose', server: { count: 1204, from: 'Laptop Chrome', at: '2026-12-31T09:00:00Z' }, browserCount: 37, suggest: 'waymark',
  });
  const similar = firstSyncPreview({ kind: 'ok', version: 4, roots: roots('x'), current: { ...current, bookmarks: 300 } }, { roots: roots('a'), bookmarks: 280 });
  assert.equal(similar.kind === 'choose' && similar.suggest, null);
  const half = firstSyncPreview({ kind: 'ok', version: 4, roots: roots('x'), current: { ...current, bookmarks: 100 } }, { roots: roots('a'), bookmarks: 50 });
  assert.equal(half.kind === 'choose' && half.suggest, null, 'exactly half is not "far fewer"');
  assert.deepEqual(firstSyncPreview({ kind: 'unreachable', message: 'Couldn’t reach https://wm.example.' }, { roots: roots(), bookmarks: 0 }),
    { kind: 'unreachable', message: 'Couldn’t reach https://wm.example.' });
});

test('the Devices link suggests a name for the key', () => {
  assert.equal(devicesLink('https://wm.example', 'Firefox on this computer'), 'https://wm.example/devices?name=Firefox+on+this+computer');
  assert.equal(browserName('Mozilla/5.0 (X11; Linux x86_64; rv:146.0) Gecko/20100101 Firefox/146.0'), 'Firefox on this computer');
  assert.equal(browserName('Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 Chrome/143.0 Safari/537.36 Edg/143.0'), 'Edge on this computer');
  assert.equal(browserName('Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0 Safari/537.36'), 'Chrome on this computer');
});
