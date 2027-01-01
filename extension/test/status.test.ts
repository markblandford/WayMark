import { test } from 'node:test';
import assert from 'node:assert/strict';
import { describe } from '../src/status.ts';

const fmt = (iso: string) => iso;

test('healthy status text and no badge', () => {
  const v = describe({ status: 'ok', version: 5, bookmarks: 120, folders: 8, lastSyncAt: '2026-12-29T12:00:00.000Z' }, fmt);
  assert.equal(v.headline, 'Up to date');
  assert.match(v.detail ?? '', /Last sync 2026-12-29T12:00:00.000Z: version 5, 120 bookmarks in 8 folders/);
  assert.equal(v.badge, undefined);
  assert.equal(v.canSyncNow, true);
});

test('healthy status shows mapping warnings', () => {
  const v = describe({ status: 'ok', version: 1, bookmarks: 1, folders: 0, lastSyncAt: 'x', warnings: ['Skipped "Managed bookmarks"'] }, fmt);
  assert.match(v.detail ?? '', /Skipped "Managed bookmarks"/);
});

test('waiting for a choice', () => {
  const conflict = describe({ status: 'choice', reason: 'conflict' }, fmt);
  assert.equal(conflict.headline, 'Choose which bookmarks to keep');
  assert.match(conflict.detail ?? '', /changed both here and elsewhere/);
  assert.match(conflict.detail ?? '', /saved as a snapshot in History first/);
  assert.deepEqual(conflict.badge, { text: '?', colour: '#b26a00' });
  assert.equal(conflict.canChoose, true);
  assert.equal(conflict.canSyncNow, false);
  assert.match(describe({ status: 'choice', reason: 'first-sync' }, fmt).detail ?? '', /already has bookmarks for this account/);
  assert.match(describe({ status: 'choice', reason: 'conflict', message: "Couldn't reach x." }, fmt).detail ?? '', /Couldn't reach x/);
});

test('error badge for key-rejected and errors', () => {
  const k = describe({ status: 'key-rejected' }, fmt);
  assert.match(k.detail ?? '', /Devices page/);
  assert.equal(k.badge?.text, '!');
  assert.equal(k.needsSetup, true);
  const e = describe({ status: 'error', message: 'The server did not respond within 15 seconds.' }, fmt);
  assert.equal(e.headline, 'Sync failed');
  assert.match(e.detail ?? '', /did not respond within 15 seconds.*next bookmark change, when you come back to the browser, or with Sync now/);
  assert.equal(e.canSyncNow, true);
});

test('unconfigured, ready and syncing', () => {
  assert.equal(describe({ status: 'unconfigured' }, fmt).headline, 'Not set up');
  assert.equal(describe({ status: 'ok' }, fmt).headline, 'Ready');
  assert.equal(describe({ status: 'ok', running: true }, fmt).headline, 'Syncing…');
});

test('a reset explains that WayMark was restored or reset', () => {
  const s = describe({ status: 'choice', reason: 'reset' }, fmt);
  assert.equal(s.headline, 'Choose which bookmarks to keep');
  assert.match(s.detail ?? '', /restored from a backup or reset since this browser last synced/);
  assert.equal(s.canChoose, true);
});
