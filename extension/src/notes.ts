// The popup's note and tags (docs/extension.md): loading a page's values,
// saving them with the edit count they started from, drafts of unsaved text,
// and tag suggestions. Browser-free; tested with node:test.
import type { Client, PageNotes } from './api.ts';

export const DRAFTS_KEY = 'drafts';
export const DRAFT_MAX_AGE_MS = 30 * 24 * 60 * 60 * 1000;
export const MAX_SUGGESTIONS = 5;

/** Unsaved text for one page, kept in this browser only. base is the edit
 *  count the text started from, so saving an old draft is still checked. */
export type Draft = { pageId: number; notes: string; tags: string; base: number; changedAt: number };
type Drafts = Record<string, Draft>;

export type NotesDeps = {
  isBookmarked(url: string): Promise<boolean>;
  client: Pick<Client, 'page' | 'savePage'>;
  /** Sends this browser's bookmark changes now (a just-made bookmark). */
  syncNow(): Promise<void>;
  storage: { get<T>(key: string): Promise<T | undefined>; set(key: string, value: unknown): Promise<void> };
  now(): number;
  /** Shows what's happening (sending a new bookmark can take a moment). */
  progress?(message: string): void;
};

export type Fields = { notes: string; tags: string };

export type NotesView =
  | { state: 'not-bookmarked' }
  | { state: 'unavailable'; message: string }
  | { state: 'ready'; page: PageNotes; fields: Fields; base: number; draft: boolean };

export function pageFields(p: { notes: string; tags: string[] }): Fields {
  return { notes: p.notes, tags: p.tags.join(', ') };
}

async function drafts(d: NotesDeps): Promise<Drafts> {
  return (await d.storage.get<Drafts>(DRAFTS_KEY)) ?? {};
}

/** Removes drafts older than 30 days. */
export async function pruneDrafts(d: NotesDeps): Promise<void> {
  const all = await drafts(d);
  const cutoff = d.now() - DRAFT_MAX_AGE_MS;
  const kept = Object.fromEntries(Object.entries(all).filter(([, v]) => v.changedAt >= cutoff));
  if (Object.keys(kept).length !== Object.keys(all).length) await d.storage.set(DRAFTS_KEY, kept);
}

/** The page's note and tags for the popup, with any draft in their place. */
export async function loadNotes(d: NotesDeps, url: string): Promise<NotesView> {
  await pruneDrafts(d);
  if (!(await d.isBookmarked(url))) return { state: 'not-bookmarked' };
  let r = await d.client.page(url);
  if (r.kind === 'rejected' && r.status === 404) {
    // Bookmarked here moments ago, not sent to WayMark yet: send it, then look again.
    d.progress?.('Sending this bookmark to WayMark…');
    await d.syncNow();
    r = await d.client.page(url);
  }
  switch (r.kind) {
    case 'ok':
      break;
    case 'rejected':
      return { state: 'unavailable', message: r.status === 404 ? 'WayMark doesn’t know this page yet. Try Sync now.' : r.message };
    case 'unauthorized':
      return { state: 'unavailable', message: 'The device key wasn’t accepted. Create a new key on the Devices page.' };
    case 'unreachable':
      return { state: 'unavailable', message: r.message };
    default:
      return { state: 'unavailable', message: 'Unexpected answer from the server.' };
  }
  const page = r.value;
  const draft = (await drafts(d))[url];
  if (draft && draft.pageId === page.id) {
    return { state: 'ready', page, fields: { notes: draft.notes, tags: draft.tags }, base: draft.base, draft: true };
  }
  return { state: 'ready', page, fields: pageFields(page), base: page.edits, draft: false };
}

/** Keeps the fields as a draft, or removes it when they equal WayMark's values. */
export async function keepDraft(d: NotesDeps, url: string, pageId: number, base: number, fields: Fields, current: Fields): Promise<boolean> {
  if (fields.notes === current.notes && fields.tags === current.tags) {
    await discardDraft(d, url);
    return false;
  }
  await storeDraft(d, url, pageId, base, fields);
  return true;
}

async function storeDraft(d: NotesDeps, url: string, pageId: number, base: number, fields: Fields): Promise<void> {
  const all = await drafts(d);
  all[url] = { pageId, notes: fields.notes, tags: fields.tags, base, changedAt: d.now() };
  await d.storage.set(DRAFTS_KEY, all);
}

export async function discardDraft(d: NotesDeps, url: string): Promise<void> {
  const all = await drafts(d);
  if (url in all) {
    delete all[url];
    await d.storage.set(DRAFTS_KEY, all);
  }
}

export type SaveOutcome =
  | { kind: 'saved'; edits: number }
  | { kind: 'changed'; current: Fields; edits: number }
  | { kind: 'error'; message: string };

/** Saves the fields from base. On success the draft goes; otherwise it stays
 *  (after a conflict, with the current count, since the user has now seen it). */
export async function saveNotes(d: NotesDeps, url: string, pageId: number, base: number, fields: Fields): Promise<SaveOutcome> {
  const r = await d.client.savePage(pageId, fields.notes, fields.tags, base);
  if (r.kind === 'ok' && r.value.kind === 'saved') {
    await discardDraft(d, url);
    return { kind: 'saved', edits: r.value.edits };
  }
  if (r.kind === 'ok' && r.value.kind === 'changed') {
    const current = pageFields(r.value);
    await keepDraft(d, url, pageId, r.value.edits, fields, current);
    return { kind: 'changed', current, edits: r.value.edits };
  }
  await storeDraft(d, url, pageId, base, fields); // a failed save never loses the text
  switch (r.kind) {
    case 'rejected':
    case 'unreachable':
      return { kind: 'error', message: r.message };
    case 'unauthorized':
      return { kind: 'error', message: 'The device key wasn’t accepted. Create a new key on the Devices page.' };
    default:
      return { kind: 'error', message: 'Unexpected answer from the server.' };
  }
}

/** The text after the last comma, trimmed. */
function lastPart(input: string): string {
  return input.slice(input.lastIndexOf(',') + 1).trim();
}

/** Existing tags starting with what's being typed after the last comma (case
 *  ignored), leaving out ones already entered. */
export function suggestTags(input: string, all: string[]): string[] {
  const part = lastPart(input).toLowerCase();
  if (!part) return [];
  const entered = new Set(input.split(',').slice(0, -1).map((t) => t.trim().toLowerCase()));
  return all.filter((t) => t.toLowerCase().startsWith(part) && !entered.has(t.toLowerCase()) && t.toLowerCase() !== part).slice(0, MAX_SUGGESTIONS);
}

/** Replaces what's being typed after the last comma with the chosen tag. */
export function applySuggestion(input: string, tag: string): string {
  const head = input.slice(0, input.lastIndexOf(',') + 1);
  return (head ? head.trimEnd() + ' ' : '') + tag + ', ';
}
