import { test } from 'node:test';
import assert from 'node:assert/strict';
import { afterSettingsSaved, DEBOUNCE_ALARM, FOCUS_INTERVAL_MS, QUICK_PUSH_MS, shouldCheckOnFocus, singleFlight, wire, type Schedule } from '../src/triggers.ts';
import type { Trigger } from '../src/sync.ts';
import { fakeBrowser, fakeTreeApi } from './fake-browser.ts';

const settled = () => new Promise((r) => setTimeout(r, 20));

/** Waits until no sync is running (hashing makes syncs take a few ms). */
async function idle(f: { store: Map<string, unknown> }) {
  for (let i = 0; i < 200; i++) {
    await new Promise((r) => setTimeout(r, 5));
    const st = f.store.get('state') as { running?: boolean } | undefined;
    if (!st?.running) return;
  }
  throw new Error('sync did not finish');
}
const SETTINGS = { origin: 'https://wm.example', key: 'wm_k' };

test('bookmark change schedules backup-soon in 0.5 minutes', () => {
  const f = fakeBrowser();
  wire(f.b);
  f.fire.change();
  assert.deepEqual(f.rec.alarms, [{ name: DEBOUNCE_ALARM, delay: 0.5 }]);
  assert.equal(f.rec.treeReads, 0, 'the change handler itself does no work');
});

/** A clock the test advances by hand. */
function manualSchedule() {
  const jobs: { fn: () => void; ms: number; live: boolean }[] = [];
  const schedule: Schedule = (fn, ms) => {
    const j = { fn, ms, live: true };
    jobs.push(j);
    return () => { j.live = false; };
  };
  return { schedule, live: () => jobs.filter((j) => j.live), run: () => jobs.filter((j) => j.live).forEach((j) => { j.live = false; j.fn(); }) };
}

test('a change is sent about 3 seconds later; the alarm is only a backup', async () => {
  const f = fakeBrowser({ fetch: fakeTreeApi().fetch });
  f.store.set('settings', SETTINGS);
  const clock = manualSchedule();
  wire(f.b, Date.now, clock.schedule);
  for (let i = 0; i < 5; i++) f.fire.change(); // a burst of edits
  assert.equal(clock.live().length, 1, 'one timer for the burst');
  assert.equal(clock.live()[0]!.ms, QUICK_PUSH_MS);
  assert.equal(f.rec.treeReads, 0, 'nothing sent yet');
  clock.run();
  await settled();
  await idle(f);
  assert.ok(f.rec.treeReads > 0, 'sent after the pause');
  assert.deepEqual(f.rec.alarmClears, [DEBOUNCE_ALARM], 'backup alarm cleared');
});

test('repeated changes reuse the same alarm', () => {
  const f = fakeBrowser();
  wire(f.b);
  for (let i = 0; i < 5; i++) f.fire.change();
  assert.ok(f.rec.alarms.every((a) => a.name === DEBOUNCE_ALARM && a.delay === 0.5));
});

test('import pauses change handling until it ends', () => {
  const f = fakeBrowser();
  wire(f.b);
  f.fire.importBegan();
  for (let i = 0; i < 100; i++) f.fire.change();
  assert.equal(f.rec.alarms.length, 0);
  f.fire.importEnded();
  assert.deepEqual(f.rec.alarms, [{ name: DEBOUNCE_ALARM, delay: 0.5 }]);
});

test('startup still only restores the badge', async () => {
  const f = fakeBrowser();
  f.store.set('settings', SETTINGS);
  f.store.set('state', { status: 'choice', reason: 'conflict' });
  wire(f.b);
  assert.deepEqual(f.rec.alarms, [], 'wiring creates no alarms');
  f.fire.startup();
  await settled();
  assert.equal(f.rec.fetches, 0);
  assert.equal(f.rec.treeReads, 0);
  assert.deepEqual(f.rec.badges, [{ text: '?', colour: '#b26a00' }]);
});

test('focus checks at most once every 5 minutes', async () => {
  assert.equal(shouldCheckOnFocus(1_000_000, undefined), true);
  assert.equal(shouldCheckOnFocus(1_000_000, 1_000_000 - 2 * 60_000), false);
  assert.equal(shouldCheckOnFocus(1_000_000, 1_000_000 - FOCUS_INTERVAL_MS), true);

  const api = fakeTreeApi();
  const f = fakeBrowser({ fetch: api.fetch });
  f.store.set('settings', SETTINGS);
  let clock = 10_000_000;
  wire(f.b, () => clock);
  f.fire.focus();
  await settled();
  await idle(f);
  assert.deepEqual(api.log, ['GET /api/ext/tree'], 'first focus checks (and never pushes, even on an empty server)');
  clock += 2 * 60_000;
  f.fire.focus();
  await settled();
  await idle(f);
  assert.equal(api.log.length, 1, 'two minutes later: no check');
  clock += 4 * 60_000;
  f.fire.focus();
  await settled();
  await idle(f);
  assert.equal(api.log.length, 2, 'six minutes after the first: checks again');
});

test('focus never pushes', async () => {
  const api = fakeTreeApi();
  const f = fakeBrowser({ fetch: api.fetch });
  f.store.set('settings', SETTINGS);
  f.store.set('state', { status: 'ok', synced: { version: 0, hash: 'x' } }); // "dirty" on purpose
  wire(f.b);
  f.fire.focus();
  await settled();
  await idle(f);
  assert.deepEqual(api.log, ['GET /api/ext/tree']);
});

test('own changes during apply do not schedule a push', async () => {
  const api = fakeTreeApi();
  const f = fakeBrowser({ fetch: api.fetch });
  f.store.set('settings', SETTINGS);
  wire(f.b);
  // Sync once (empty browser, empty server), then another device adds bookmarks.
  await f.send({ type: 'sync-now' });
  api.push({ toolbar: [{ type: 'bookmark', title: 'A', url: 'https://a/' }, { type: 'bookmark', title: 'B', url: 'https://b/' }], menu: [], other: [], mobile: [] });
  f.rec.alarms = [];
  await f.send({ type: 'sync-now' });
  assert.equal((f.store.get('state') as { synced: { version: number } }).synced.version, 2);
  assert.deepEqual(f.rec.alarms, [], 'the apply fired change events, but none scheduled a push');
  f.fire.change(); // a real user edit afterwards still does
  assert.equal(f.rec.alarms.length, 1);
});

test('choices run syncs', async () => {
  const api = fakeTreeApi();
  api.push({ toolbar: [{ type: 'bookmark', title: 'Theirs', url: 'https://theirs/' }], menu: [], other: [], mobile: [] });
  const f = fakeBrowser({ fetch: api.fetch });
  await f.bookmarks.create({ parentId: '1', title: 'Mine', url: 'https://mine/' });
  f.store.set('settings', SETTINGS);
  wire(f.b);
  await f.send({ type: 'sync-now' });
  assert.equal((f.store.get('state') as { status: string }).status, 'choice');
  await f.send({ type: 'choose-mine' });
  const st = f.store.get('state') as { status: string; synced: { version: number } };
  assert.equal(st.status, 'ok');
  assert.equal(st.synced.version, 2);
  assert.ok(api.log.includes('PUT /api/ext/tree'));
});

test('a trigger during a run queues one more run with the most important trigger', async () => {
  const seen: Trigger[] = [];
  let release!: () => void;
  const run = singleFlight(async (t) => {
    seen.push(t);
    if (seen.length === 1) await new Promise<void>((r) => { release = r; });
  });
  const first = run('change');
  run('focus'); run('choose-mine'); run('change');
  release();
  await first;
  assert.deepEqual(seen, ['change', 'choose-mine']);
});

test('changing the server URL clears what was synced', () => {
  const prev = SETTINGS;
  const state = { status: 'error' as const, message: 'x', synced: { version: 5, hash: 'h' } };
  assert.deepEqual(afterSettingsSaved(prev, { origin: 'https://other.example', key: 'wm_k' }, state), { status: 'ok' });
  const same = afterSettingsSaved(prev, { origin: prev.origin, key: 'wm_2' }, state);
  assert.equal(same.synced?.version, 5);
  assert.equal(same.status, 'ok');
  const waiting = { status: 'choice' as const, reason: 'conflict' as const };
  assert.deepEqual(afterSettingsSaved(prev, { ...prev, key: 'wm_2' }, waiting), waiting, 'a waiting choice stays');
});

test('a new install opens the options page; an update does not', () => {
  const f = fakeBrowser();
  wire(f.b);
  f.fire.installed('update');
  assert.equal(f.rec.optionsOpened, 0);
  f.fire.installed('install');
  assert.equal(f.rec.optionsOpened, 1);
});

// ---- WayMark's pages asking for a sync (specs/bookmark-sync) ----------------

test('the configured server page can say hello and ask for a sync, and gets the status', async () => {
  const api = fakeTreeApi();
  const f = fakeBrowser({ fetch: api.fetch });
  f.store.set('settings', SETTINGS);
  wire(f.b);
  await f.send({ type: 'sync-now' }); // this browser has synced before
  // A restore in History: a new version on the server.
  api.push({ toolbar: [{ type: 'bookmark', title: 'Restored', url: 'https://restored/' }], menu: [], other: [], mobile: [] });
  assert.deepEqual(await f.sendFromPage({ type: 'page-hello' }, SETTINGS.origin), { ok: true });
  const r = await f.sendFromPage({ type: 'sync-now' }, SETTINGS.origin);
  assert.deepEqual(r, { status: 'ok' });
  assert.ok((await f.bookmarks.getTree()).some(function has(n): boolean {
    return n.title === 'Restored' || (n.children ?? []).some(has);
  }), 'the sync ran and applied WayMark\'s bookmarks');
});

test('a browser with changes of its own reports the choice, changing nothing', async () => {
  const api = fakeTreeApi();
  api.push({ toolbar: [{ type: 'bookmark', title: 'Theirs', url: 'https://theirs/' }], menu: [], other: [], mobile: [] });
  const f = fakeBrowser({ fetch: api.fetch });
  await f.bookmarks.create({ parentId: '1', title: 'Mine', url: 'https://mine/' });
  f.store.set('settings', SETTINGS);
  wire(f.b);
  assert.deepEqual(await f.sendFromPage({ type: 'sync-now' }, SETTINGS.origin), { status: 'choice', reason: 'first-sync' });
});

test('other sites, and anything but hello or a sync, are refused', async () => {
  const api = fakeTreeApi();
  const f = fakeBrowser({ fetch: api.fetch });
  f.store.set('settings', SETTINGS);
  wire(f.b);
  const other = new URL(SETTINGS.origin);
  other.port = '9999'; // same host, another port: the content script may run there
  for (const origin of ['https://evil.example', other.origin]) {
    assert.deepEqual(await f.sendFromPage({ type: 'page-hello' }, origin), { error: 'not allowed' }, origin);
    assert.deepEqual(await f.sendFromPage({ type: 'sync-now' }, origin), { error: 'not allowed' }, origin);
  }
  for (const m of [
    { type: 'save-settings', origin: 'https://evil.example', key: 'wm_x' },
    { type: 'choose-waymark' },
    { type: 'choose-mine' },
    { type: 'test-connection' },
    { type: 'capture', tabId: 1, save: true },
  ] as const) {
    assert.deepEqual(await f.sendFromPage(m, SETTINGS.origin), { error: 'not allowed' }, m.type);
  }
  assert.deepEqual(f.store.get('settings'), SETTINGS, 'settings unchanged');
  assert.deepEqual(api.log, [], 'nothing reached the server');
  // Without settings, no page is trusted.
  const g = fakeBrowser();
  wire(g.b);
  assert.deepEqual(await g.sendFromPage({ type: 'page-hello' }, SETTINGS.origin), { error: 'not allowed' });
});

test('the page script follows the configured server', async () => {
  const f = fakeBrowser();
  f.store.set('settings', SETTINGS);
  wire(f.b);
  await idle(f);
  assert.deepEqual(f.rec.pageScripts, [SETTINGS.origin], 'registered at start');
  await f.send({ type: 'save-settings', origin: 'https://new.example', key: SETTINGS.key });
  assert.deepEqual(f.rec.pageScripts, [SETTINGS.origin, 'https://new.example'], 're-registered for the new server');
  const g = fakeBrowser();
  wire(g.b);
  await idle(g);
  assert.deepEqual(g.rec.pageScripts, [], 'nothing without settings');
});
