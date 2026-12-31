// What the popup shows, decided without the browser (tested with node:test);
// popup.ts only renders it.
import { describe } from './status.ts';
import type { State } from './sync.ts';

export const PREVIEW_LINES = 4;
export const PREVIEW_CHARS = 280;

/** The Sync section's one line, and whether it opens by itself (when the
 *  user must act: a choice is waiting, or the key wasn't accepted). */
export function syncLine(state: State | undefined, formatTime: (iso: string) => string): { line: string; expanded: boolean } {
  const s = state ?? { status: 'unconfigured' as const };
  const v = describe(s);
  const showTime = !s.running && s.lastSyncAt && (s.status === 'ok' || s.status === 'error');
  return {
    line: showTime ? `${v.headline} · ${formatTime(s.lastSyncAt!)}` : v.headline,
    expanded: s.status === 'choice' || s.status === 'key-rejected',
  };
}

/** The first lines of a note (and at most PREVIEW_CHARS, cut at a word). */
export function notePreview(note: string, maxLines = PREVIEW_LINES, maxChars = PREVIEW_CHARS): { text: string; truncated: boolean } {
  const lines = note.split('\n');
  let text = lines.slice(0, maxLines).join('\n');
  let truncated = lines.length > maxLines;
  if (text.length > maxChars) {
    const cut = text.slice(0, maxChars);
    const space = cut.lastIndexOf(' ');
    text = (space > maxChars / 2 ? cut.slice(0, space) : cut).trimEnd();
    truncated = true;
  }
  return { text, truncated };
}

/** Links that open the page in WayMark with the note or tags field focused. */
export function editLinks(origin: string, pageId: number, hasNote: boolean) {
  const base = `${origin}/pages/${pageId}?edit=`;
  return {
    note: { label: hasNote ? ('Edit note' as const) : ('Add note' as const), href: base + 'note' },
    tags: { label: 'Edit tags' as const, href: base + 'tags' },
  };
}
