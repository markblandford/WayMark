// The popup's read-only note and tags (docs/extension.md): loading a page's
// values from WayMark, sending a just-made bookmark first if needed.
// Browser-free; tested with node:test. Notes are edited in WayMark.
import type { Client, PageNotes } from './api.ts';
import type { Browser } from './browser.ts';

/** Where the previous version's popup editor kept unsaved text. */
export const OLD_DRAFTS_KEY = 'drafts';

export type NotesDeps = {
  isBookmarked(url: string): Promise<boolean>;
  client: Pick<Client, 'page'>;
  /** Sends this browser's bookmark changes now (a just-made bookmark). */
  syncNow(): Promise<void>;
  /** Shows what's happening (sending a new bookmark can take a moment). */
  progress?(message: string): void;
};

export type NotesView =
  | { state: 'not-bookmarked' }
  | { state: 'unavailable'; message: string }
  | { state: 'ready'; page: PageNotes };

/** The page's note and tags as WayMark has them. */
export async function loadNotes(d: NotesDeps, url: string): Promise<NotesView> {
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
      return { state: 'ready', page: r.value };
    case 'rejected':
      return { state: 'unavailable', message: r.status === 404 ? 'WayMark doesn’t know this page yet. Try Sync now.' : r.message };
    case 'unauthorized':
      return { state: 'unavailable', message: 'The device key wasn’t accepted. Create a new key on the Devices page.' };
    case 'unreachable':
      return { state: 'unavailable', message: r.message };
    default:
      return { state: 'unavailable', message: 'Unexpected answer from the server.' };
  }
}

/** Removes drafts kept by the previous version's popup editor. */
export function clearOldDrafts(b: Pick<Browser, 'storage'>): Promise<void> {
  return b.storage.remove(OLD_DRAFTS_KEY);
}
