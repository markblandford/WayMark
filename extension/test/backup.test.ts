import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Client, Result } from '../src/api.ts';
import { runBackup, type BackupDeps, type State } from '../src/backup.ts';
import type { NativeNode, Roots } from '../src/tree.ts';

const tree: NativeNode[] = [{ id: '0', title: '', children: [
  { id: '1', title: 'Bookmarks bar', children: [
    { id: '10', title: 'Work', children: [{ id: '11', title: 'Go', url: 'https://go.dev/' }] },
  ] },
  { id: '2', title: 'Other bookmarks', children: [] },
  { id: '3', title: 'Mobile bookmarks', children: [] },
] }];

type Push = { base: number | undefined; roots: Roots };

/** A fake client whose answers are scripted per call. */
function fakeClient(answers: { push?: Result<{ version: number; changed: boolean }>[]; current?: Result<number> }) {
  const pushes: Push[] = [];
  let currentCalls = 0;
  const client: Client = {
    me: async () => ({ kind: 'ok', value: { id: 1, email: 'you@example.com' } }),
    currentVersion: async () => { currentCalls++; return answers.current ?? { kind: 'ok', value: 0 }; },
    push: async (base, roots) => {
      pushes.push({ base, roots });
      return answers.push?.shift() ?? { kind: 'unreachable', message: 'no scripted answer' };
    },
  };
  return { client, pushes, currentCalls: () => currentCalls };
}

const NOW = new Date('2026-12-29T12:00:00Z');
const deps = (client: Client | undefined, reads: { n: number } = { n: 0 }): BackupDeps => ({
  client,
  readTree: async () => { reads.n++; return tree; },
  now: () => NOW,
});

test('does nothing when unconfigured', async () => {
  const reads = { n: 0 };
  const s = await runBackup(deps(undefined, reads), { status: 'unconfigured' });
  assert.deepEqual(s, { status: 'unconfigured' });
  assert.equal(reads.n, 0, 'did not even read bookmarks');
});

test('first backup pushes without base', async () => {
  const f = fakeClient({ push: [{ kind: 'ok', value: { version: 1, changed: true } }] });
  const s = await runBackup(deps(f.client), { status: 'unconfigured' });
  assert.equal(f.pushes[0]?.base, undefined);
  assert.equal(f.pushes[0]?.roots.toolbar[0]?.type, 'folder');
  assert.deepEqual(s, { status: 'ok', base: 1, version: 1, lastBackupAt: NOW.toISOString(), bookmarks: 1, folders: 1, warnings: [] });
});

test('later backup pushes with base and remembers the new version', async () => {
  const f = fakeClient({ push: [{ kind: 'ok', value: { version: 5, changed: true } }] });
  const s = await runBackup(deps(f.client), { status: 'ok', base: 4, version: 4 });
  assert.equal(f.pushes[0]?.base, 4);
  assert.equal(s.base, 5);
  assert.equal(s.status, 'ok');
});

test('unchanged tree keeps the version', async () => {
  const f = fakeClient({ push: [{ kind: 'ok', value: { version: 5, changed: false } }] });
  const s = await runBackup(deps(f.client), { status: 'ok', base: 5, version: 5 });
  assert.equal(s.base, 5);
  assert.equal(s.version, 5);
  assert.equal(s.status, 'ok');
});

test('409 with a base pauses as changed-elsewhere', async () => {
  const f = fakeClient({ push: [{ kind: 'stale', current: 6 }] });
  const s = await runBackup(deps(f.client), { status: 'ok', base: 5, version: 5 });
  assert.equal(s.status, 'paused');
  assert.equal(s.reason, 'changed-elsewhere');
  assert.equal(s.base, 5, 'base unchanged until the user decides');
});

test('409 without a base pauses as existing-bookmarks', async () => {
  const f = fakeClient({ push: [{ kind: 'stale', current: 3 }] });
  const s = await runBackup(deps(f.client), { status: 'unconfigured' });
  assert.equal(s.status, 'paused');
  assert.equal(s.reason, 'existing-bookmarks');
});

test('paused state skips unforced attempts', async () => {
  const f = fakeClient({});
  const reads = { n: 0 };
  const paused: State = { status: 'paused', reason: 'changed-elsewhere', base: 5 };
  assert.deepEqual(await runBackup(deps(f.client, reads), paused), paused);
  assert.equal(f.pushes.length, 0);
  assert.equal(reads.n, 0);
});

test('back up anyway uses the server\'s current version and resumes', async () => {
  const f = fakeClient({ current: { kind: 'ok', value: 6 }, push: [{ kind: 'ok', value: { version: 7, changed: true } }] });
  const s = await runBackup(deps(f.client), { status: 'paused', reason: 'changed-elsewhere', base: 5 }, { force: true });
  assert.equal(f.currentCalls(), 1);
  assert.equal(f.pushes[0]?.base, 6);
  assert.equal(s.status, 'ok');
  assert.equal(s.base, 7);
  assert.equal(s.reason, undefined);
});

test('back up anyway on an empty server pushes without a base', async () => {
  const f = fakeClient({ current: { kind: 'ok', value: 0 }, push: [{ kind: 'ok', value: { version: 1, changed: true } }] });
  await runBackup(deps(f.client), { status: 'paused', reason: 'existing-bookmarks' }, { force: true });
  assert.equal(f.pushes[0]?.base, undefined);
});

test('401 stops backups until settings are saved', async () => {
  const f = fakeClient({ push: [{ kind: 'unauthorized' }] });
  const s = await runBackup(deps(f.client), { status: 'ok', base: 5 });
  assert.equal(s.status, 'key-rejected');
  // A later, unforced attempt does nothing.
  assert.deepEqual(await runBackup(deps(f.client), s), s);
  assert.equal(f.pushes.length, 1);
});

test('400 shows the server message', async () => {
  const f = fakeClient({ push: [{ kind: 'rejected', status: 400, message: 'toolbar[0]: bookmark has no url' }] });
  const s = await runBackup(deps(f.client), { status: 'ok', base: 5 });
  assert.equal(s.status, 'error');
  assert.equal(s.message, 'toolbar[0]: bookmark has no url');
});

test('network error is retried next time', async () => {
  const f = fakeClient({ push: [{ kind: 'unreachable', message: "Couldn't reach https://wm.example." }, { kind: 'ok', value: { version: 6, changed: true } }] });
  const failed = await runBackup(deps(f.client), { status: 'ok', base: 5 });
  assert.equal(failed.status, 'error');
  assert.equal(failed.base, 5, 'base kept for the retry');
  // The next trigger (a bookmark change or Back up now) tries again without being forced.
  const ok = await runBackup(deps(f.client), failed);
  assert.equal(f.pushes[1]?.base, 5);
  assert.equal(ok.status, 'ok');
});
