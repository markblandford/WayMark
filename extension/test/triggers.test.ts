import { test } from 'node:test';
import assert from 'node:assert/strict';
import { afterSettingsSaved, DEBOUNCE_ALARM, singleFlight, wire } from '../src/triggers.ts';
import { fakeBrowser } from './fake-browser.ts';

const settled = () => new Promise((r) => setTimeout(r, 10));

test('bookmark change schedules backup-soon in 0.5 minutes', () => {
  const f = fakeBrowser();
  wire(f.b);
  f.fire.change();
  assert.deepEqual(f.rec.alarms, [{ name: DEBOUNCE_ALARM, delay: 0.5 }]);
  assert.equal(f.rec.treeReads, 0, 'the change handler itself does no work');
});

test('repeated changes reuse the same alarm', () => {
  const f = fakeBrowser();
  wire(f.b);
  for (let i = 0; i < 5; i++) f.fire.change();
  assert.equal(f.rec.alarms.length, 5);
  assert.ok(f.rec.alarms.every((a) => a.name === DEBOUNCE_ALARM && a.delay === 0.5), 'same name, so each replaces the last');
});

test('no backup on startup or install and no periodic alarm', async () => {
  const f = fakeBrowser();
  f.store.set('settings', { origin: 'https://wm.example', key: 'wm_k' });
  f.store.set('state', { status: 'paused', reason: 'changed-elsewhere' });
  wire(f.b);
  assert.deepEqual(f.rec.alarms, [], 'wiring creates no alarms');
  f.fire.startup();
  await settled();
  assert.equal(f.rec.treeReads, 0);
  assert.equal(f.rec.fetches, 0);
  assert.deepEqual(f.rec.alarms, []);
  assert.deepEqual(f.rec.badges, [{ text: 'II', colour: '#b26a00' }], 'startup only restores the badge');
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

test('the debounce alarm runs a backup', async () => {
  const f = fakeBrowser({
    fetch: async () => new Response(JSON.stringify({ version: 1, changed: true }), { status: 200 }),
  });
  f.store.set('settings', { origin: 'https://wm.example', key: 'wm_k' });
  wire(f.b);
  f.fire.alarm(DEBOUNCE_ALARM);
  await settled();
  assert.equal(f.rec.fetches, 1);
  assert.equal((f.store.get('state') as { status: string }).status, 'ok');
});

test('a trigger during a run queues one more run', async () => {
  let runs = 0;
  let release!: () => void;
  const trigger = singleFlight(async () => {
    runs++;
    if (runs === 1) await new Promise<void>((r) => { release = r; });
  });
  const first = trigger();
  trigger(); trigger(); trigger(); // arrive while the first run is in progress
  assert.equal(runs, 1);
  release();
  await first;
  assert.equal(runs, 2, 'three triggers during a run cause exactly one more run');
});

test('a forced trigger during a run makes the queued run forced', async () => {
  const seen: boolean[] = [];
  let release!: () => void;
  const trigger = singleFlight(async (force) => {
    seen.push(force);
    if (seen.length === 1) await new Promise<void>((r) => { release = r; });
  });
  const first = trigger(false);
  trigger(false); trigger(true);
  release();
  await first;
  assert.deepEqual(seen, [false, true]);
});

test('changing the server URL clears the base', () => {
  const prev = { origin: 'https://a.example', key: 'wm_1' };
  const state = { status: 'paused' as const, reason: 'changed-elsewhere' as const, base: 5, version: 5 };
  assert.deepEqual(afterSettingsSaved(prev, { origin: 'https://b.example', key: 'wm_1' }, state), { status: 'ok' });
  const sameServer = afterSettingsSaved(prev, { origin: 'https://a.example', key: 'wm_2' }, state);
  assert.equal(sameServer.base, 5, 'a new key for the same server keeps the base');
  assert.equal(sameServer.status, 'ok');
  assert.equal(sameServer.reason, undefined);
});
