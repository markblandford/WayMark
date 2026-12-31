import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { PageNotes, Result, SaveNotes } from '../src/api.ts';
import {
  applySuggestion, discardDraft, keepDraft, loadNotes, saveNotes, suggestTags, DRAFT_MAX_AGE_MS, DRAFTS_KEY, type NotesDeps,
} from '../src/notes.ts';

const URL_ = 'https://go.dev/doc';
const page: PageNotes = { id: 4, url: URL_, title: 'Go docs', notes: 'read later', tags: ['Go'], edits: 2, bookmarked: true };

/** A fake server holding one page, checking edit counts like the real one. */
function setup(opts: { bookmarked?: boolean; known?: boolean } = {}) {
  const store = new Map<string, unknown>();
  let clock = 1_000_000_000;
  const server = { ...page, known: opts.known ?? true, syncs: 0, saves: 0, captures: 0 };
  const d: NotesDeps = {
    isBookmarked: async () => opts.bookmarked ?? true,
    client: {
      page: async (): Promise<Result<PageNotes>> =>
        server.known ? { kind: 'ok', value: { ...page, notes: server.notes, tags: server.tags, edits: server.edits } } : { kind: 'rejected', status: 404, message: 'no page' },
      savePage: async (_id, notes, tags, edits): Promise<Result<SaveNotes>> => {
        server.saves++;
        if (notes.length > 100_000) return { kind: 'rejected', status: 400, message: 'a note can be at most 100000 characters' };
        if (edits !== server.edits) return { kind: 'ok', value: { kind: 'changed', notes: server.notes, tags: server.tags, edits: server.edits } };
        server.notes = notes;
        server.tags = tags.split(',').map((t) => t.trim()).filter(Boolean);
        server.edits++;
        return { kind: 'ok', value: { kind: 'saved', edits: server.edits } };
      },
    },
    syncNow: async () => { server.syncs++; server.known = true; },
    storage: { get: async <T>(k: string) => store.get(k) as T | undefined, set: async (k, v) => { store.set(k, structuredClone(v)); } },
    now: () => clock,
  };
  return { d, store, server, tick: (ms: number) => { clock += ms; } };
}

test('loads a bookmarked page', async () => {
  const { d } = setup();
  assert.deepEqual(await loadNotes(d, URL_), { state: 'ready', page, fields: { notes: 'read later', tags: 'Go' }, base: 2, draft: false });
});

test('not bookmarked: no fields', async () => {
  const { d } = setup({ bookmarked: false });
  assert.deepEqual(await loadNotes(d, URL_), { state: 'not-bookmarked' });
});

test('syncs once when the page is unknown, saying so', async () => {
  const s = setup({ known: false });
  const said: string[] = [];
  s.d.progress = (m) => said.push(m);
  const v = await loadNotes(s.d, URL_);
  assert.equal(v.state, 'ready');
  assert.equal(s.server.syncs, 1);
  assert.deepEqual(said, ['Sending this bookmark to WayMark…']);
  const never = setup({ known: false });
  never.d.syncNow = async () => { never.server.syncs++; }; // still unknown after the sync
  assert.deepEqual(await loadNotes(never.d, URL_), { state: 'unavailable', message: 'WayMark doesn’t know this page yet. Try Sync now.' });
  assert.equal(never.server.syncs, 1, 'only once');
});

test('save sends the count, and does not capture', async () => {
  const { d, server } = setup();
  const out = await saveNotes(d, URL_, 4, 2, { notes: 'read chapter 3', tags: 'Go, books' });
  assert.deepEqual(out, { kind: 'saved', edits: 3 });
  assert.equal(server.notes, 'read chapter 3');
  assert.deepEqual(server.tags, ['Go', 'books']);
  assert.equal(server.captures, 0);
});

test('too long keeps the text', async () => {
  const { d, store } = setup();
  const long = 'x'.repeat(100_001);
  const out = await saveNotes(d, URL_, 4, 2, { notes: long, tags: 'Go' });
  assert.deepEqual(out, { kind: 'error', message: 'a note can be at most 100000 characters' });
  assert.equal((store.get(DRAFTS_KEY) as Record<string, { notes: string }>)[URL_]!.notes, long, 'kept as a draft');
});

test('keeps and restores a draft', async () => {
  const { d, store } = setup();
  assert.equal(await keepDraft(d, URL_, 4, 2, { notes: 'half a thought', tags: 'Go' }, { notes: 'read later', tags: 'Go' }), true);
  const v = await loadNotes(d, URL_);
  assert.deepEqual(v.state === 'ready' && { fields: v.fields, draft: v.draft, base: v.base }, { fields: { notes: 'half a thought', tags: 'Go' }, draft: true, base: 2 });
  // Typing back to WayMark's values is not a draft.
  assert.equal(await keepDraft(d, URL_, 4, 2, { notes: 'read later', tags: 'Go' }, { notes: 'read later', tags: 'Go' }), false);
  assert.deepEqual(store.get(DRAFTS_KEY), {});
});

test("discard restores WayMark's values", async () => {
  const { d } = setup();
  await keepDraft(d, URL_, 4, 2, { notes: 'draft', tags: '' }, { notes: 'read later', tags: 'Go' });
  await discardDraft(d, URL_);
  const v = await loadNotes(d, URL_);
  assert.deepEqual(v.state === 'ready' && { fields: v.fields, draft: v.draft }, { fields: { notes: 'read later', tags: 'Go' }, draft: false });
});

test('drops drafts after 30 days', async () => {
  const { d, store, tick } = setup();
  await keepDraft(d, URL_, 4, 2, { notes: 'old', tags: '' }, { notes: 'read later', tags: 'Go' });
  await keepDraft(d, 'https://other.example/', 9, 0, { notes: 'newer', tags: '' }, { notes: '', tags: '' });
  tick(DRAFT_MAX_AGE_MS - 1000);
  await keepDraft(d, 'https://other.example/', 9, 0, { notes: 'newer still', tags: '' }, { notes: '', tags: '' });
  tick(2000);
  const v = await loadNotes(d, URL_);
  assert.equal(v.state === 'ready' && v.draft, false, 'the 30-day-old draft is gone');
  assert.deepEqual(Object.keys(store.get(DRAFTS_KEY) as object), ['https://other.example/'], 'the recent one stays');
});

test('old draft saved over a newer edit is refused', async () => {
  const { d, server } = setup();
  await keepDraft(d, URL_, 4, 2, { notes: 'A', tags: '' }, { notes: 'read later', tags: 'Go' });
  // Meanwhile, the web view saves "B".
  server.notes = 'B';
  server.edits = 3;
  const v = await loadNotes(d, URL_);
  assert.ok(v.state === 'ready' && v.draft && v.base === 2);
  const out = await saveNotes(d, URL_, 4, 2, { notes: 'A', tags: '' });
  assert.deepEqual(out, { kind: 'changed', current: { notes: 'B', tags: 'Go' }, edits: 3 });
  assert.equal(server.notes, 'B', 'nothing overwritten');
  // The draft keeps the text, now from the count the user has seen.
  const again = await loadNotes(d, URL_);
  assert.ok(again.state === 'ready' && again.draft && again.fields.notes === 'A' && again.base === 3);
  assert.deepEqual(await saveNotes(d, URL_, 4, 3, { notes: 'A and B', tags: '' }), { kind: 'saved', edits: 4 });
  const after = await loadNotes(d, URL_);
  assert.ok(after.state === 'ready' && !after.draft, 'saved drafts are gone');
});

test('suggests tags after the last comma', () => {
  const all = ['Go', 'Reading', 'recipes', 'Rust'];
  assert.deepEqual(suggestTags('re', all), ['Reading', 'recipes']);
  assert.deepEqual(suggestTags('Go, RE', all), ['Reading', 'recipes']);
  assert.deepEqual(suggestTags('reading, re', all), ['recipes'], 'already entered');
  assert.deepEqual(suggestTags('Go, ', all), []);
  assert.deepEqual(suggestTags('go', all), [], 'exact match needs no suggestion');
  assert.equal(applySuggestion('Go, re', 'Reading'), 'Go, Reading, ');
  assert.equal(applySuggestion('re', 'Reading'), 'Reading, ');
});
