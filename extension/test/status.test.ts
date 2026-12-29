import { test } from 'node:test';
import assert from 'node:assert/strict';
import { describe } from '../src/status.ts';

const fmt = (iso: string) => iso;

test('healthy status text and no badge', () => {
  const v = describe({ status: 'ok', version: 5, base: 5, bookmarks: 120, folders: 8, lastBackupAt: '2026-12-29T12:00:00.000Z' }, fmt);
  assert.equal(v.headline, 'Up to date');
  assert.match(v.detail ?? '', /2026-12-29T12:00:00.000Z: version 5, 120 bookmarks in 8 folders/);
  assert.equal(v.badge, undefined);
  assert.equal(v.canBackUpNow, true);
});

test('healthy status shows mapping warnings', () => {
  const v = describe({ status: 'ok', version: 1, bookmarks: 1, folders: 0, lastBackupAt: 'x', warnings: ['Skipped "Managed bookmarks"'] }, fmt);
  assert.match(v.detail ?? '', /Skipped "Managed bookmarks"/);
});

test('paused badge and messages', () => {
  const elsewhere = describe({ status: 'paused', reason: 'changed-elsewhere' }, fmt);
  assert.equal(elsewhere.headline, 'Backup paused');
  assert.match(elsewhere.detail ?? '', /changed elsewhere/);
  assert.deepEqual(elsewhere.badge, { text: 'II', colour: '#b26a00' });
  assert.equal(elsewhere.canBackUpAnyway, true);
  assert.equal(elsewhere.canBackUpNow, false);
  assert.match(describe({ status: 'paused', reason: 'existing-bookmarks' }, fmt).detail ?? '', /already has bookmarks for this account/);
});

test('error badge for key-rejected and errors', () => {
  const k = describe({ status: 'key-rejected' }, fmt);
  assert.match(k.detail ?? '', /Devices page/);
  assert.equal(k.badge?.text, '!');
  assert.equal(k.needsSetup, true);
  const e = describe({ status: 'error', message: 'The server did not respond within 15 seconds.' }, fmt);
  assert.equal(e.headline, 'Backup failed');
  assert.match(e.detail ?? '', /did not respond within 15 seconds/);
  assert.equal(e.badge?.text, '!');
  assert.equal(e.canBackUpNow, true);
});

test('unconfigured prompt', () => {
  const v = describe({ status: 'unconfigured' }, fmt);
  assert.equal(v.headline, 'Not set up');
  assert.equal(v.needsSetup, true);
  assert.equal(v.badge, undefined);
});
