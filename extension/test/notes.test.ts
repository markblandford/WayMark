import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { PageNotes, Result } from '../src/api.ts';
import { clearOldDrafts, loadNotes, OLD_DRAFTS_KEY, type NotesDeps } from '../src/notes.ts';
import { fakeBrowser } from './fake-browser.ts';

const URL_ = 'https://go.dev/doc';
const page: PageNotes = { id: 4, url: URL_, title: 'Go docs', notes: 'read later', tags: ['Go'], edits: 2, bookmarked: true, capture: null };

function setup(opts: { bookmarked?: boolean; known?: boolean } = {}) {
  const server = { known: opts.known ?? true, syncs: 0 };
  const d: NotesDeps = {
    isBookmarked: async () => opts.bookmarked ?? true,
    client: { page: async (): Promise<Result<PageNotes>> => (server.known ? { kind: 'ok', value: page } : { kind: 'rejected', status: 404, message: 'no page' }) },
    syncNow: async () => { server.syncs++; server.known = true; },
  };
  return { d, server };
}

test('loads a bookmarked page', async () => {
  assert.deepEqual(await loadNotes(setup().d, URL_), { state: 'ready', page });
});

test('not bookmarked: nothing to show', async () => {
  assert.deepEqual(await loadNotes(setup({ bookmarked: false }).d, URL_), { state: 'not-bookmarked' });
});

test('syncs once when the page is unknown, saying so', async () => {
  const s = setup({ known: false });
  const said: string[] = [];
  s.d.progress = (m) => said.push(m);
  assert.deepEqual(await loadNotes(s.d, URL_), { state: 'ready', page });
  assert.equal(s.server.syncs, 1);
  assert.deepEqual(said, ['Sending this bookmark to WayMark…']);
  const never = setup({ known: false });
  never.d.syncNow = async () => { never.server.syncs++; };
  assert.deepEqual(await loadNotes(never.d, URL_), { state: 'unavailable', message: 'WayMark doesn’t know this page yet. Try Sync now.' });
  assert.equal(never.server.syncs, 1, 'only once');
});

test("the previous version's drafts are removed", async () => {
  const fb = fakeBrowser();
  fb.store.set(OLD_DRAFTS_KEY, { 'https://a.example/': { notes: 'x' } });
  fb.store.set('settings', { origin: 'https://wm.example', key: 'wm_k' });
  await clearOldDrafts(fb.b);
  assert.equal(fb.store.has(OLD_DRAFTS_KEY), false);
  assert.ok(fb.store.has('settings'), 'nothing else touched');
  await clearOldDrafts(fb.b); // harmless when already gone
});
