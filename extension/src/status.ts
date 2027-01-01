// Turns the sync state into what the popup, options page and toolbar badge show.
import type { State } from './sync.ts';

export type View = {
  headline: string;
  detail?: string;
  badge?: { text: string; colour: string };
  canSyncNow: boolean;
  canChoose: boolean;
  needsSetup: boolean;
};

const AMBER = '#b26a00';
const RED = '#c62828';

export function describe(s: State, formatTime: (iso: string) => string = (iso) => new Date(iso).toLocaleString()): View {
  const last = s.lastSyncAt
    ? `Last sync ${formatTime(s.lastSyncAt)}: version ${s.version}, ${s.bookmarks} bookmarks in ${s.folders} folders.`
    : undefined;
  const base = { canSyncNow: false, canChoose: false, needsSetup: false };
  if (s.running) return { ...base, headline: 'Syncing…', detail: last };
  switch (s.status) {
    case 'unconfigured':
      return { ...base, headline: 'Not set up', detail: 'Open the options to connect this browser to your WayMark server.', needsSetup: true };
    case 'ok':
      if (!s.lastSyncAt) return { ...base, headline: 'Ready', detail: 'Not synced yet. Choose Sync now to start.', canSyncNow: true };
      return { ...base, headline: 'Up to date', detail: join(last, ...(s.warnings ?? [])), canSyncNow: true };
    case 'choice':
      return {
        ...base,
        headline: 'Choose which bookmarks to keep',
        detail: join(
          s.reason === 'first-sync'
            ? "WayMark already has bookmarks for this account, and they differ from this browser's."
            : s.reason === 'reset'
              ? "WayMark's bookmarks were restored from a backup or reset since this browser last synced, and they differ from this browser's."
              : 'Bookmarks changed both here and elsewhere (another browser, or a restore in History).',
          "Use WayMark's bookmarks replaces this browser's bookmarks; they are saved as a snapshot in History first.",
          "Keep this browser's makes them the current version; WayMark keeps the earlier ones in History.",
          s.message,
        ),
        badge: { text: '?', colour: AMBER },
        canChoose: true,
      };
    case 'key-rejected':
      return {
        ...base,
        headline: 'Device key not accepted',
        detail: 'Create a new key on the Devices page in WayMark and save it in the options.',
        badge: { text: '!', colour: RED },
        needsSetup: true,
      };
    case 'error':
      return {
        ...base,
        headline: 'Sync failed',
        detail: join(s.message, 'It will be tried again at the next bookmark change, when you come back to the browser, or with Sync now.', last),
        badge: { text: '!', colour: RED },
        canSyncNow: true,
      };
  }
}

function join(...parts: (string | undefined)[]): string | undefined {
  const s = parts.filter(Boolean).join(' ');
  return s || undefined;
}
