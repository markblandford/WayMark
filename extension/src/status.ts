// Turns the backup state into what the popup, options page and toolbar badge show.
import type { State } from './backup.ts';

export type View = {
  headline: string;
  detail?: string;
  badge?: { text: string; colour: string };
  canBackUpNow: boolean;
  canBackUpAnyway: boolean;
  needsSetup: boolean;
};

const AMBER = '#b26a00';
const RED = '#c62828';

export function describe(s: State, formatTime: (iso: string) => string = (iso) => new Date(iso).toLocaleString()): View {
  const last = s.lastBackupAt
    ? `Last backup ${formatTime(s.lastBackupAt)}: version ${s.version}, ${s.bookmarks} bookmarks in ${s.folders} folders.`
    : undefined;
  if (s.running) {
    return { headline: 'Backing up…', detail: last, canBackUpNow: false, canBackUpAnyway: false, needsSetup: false };
  }
  switch (s.status) {
    case 'unconfigured':
      return { headline: 'Not set up', detail: 'Open the options to connect this browser to your WayMark server.', canBackUpNow: false, canBackUpAnyway: false, needsSetup: true };
    case 'ok':
      if (!s.lastBackupAt) {
        return { headline: 'Ready', detail: 'Not backed up yet. Change a bookmark or choose Back up now.', canBackUpNow: true, canBackUpAnyway: false, needsSetup: false };
      }
      return { headline: 'Up to date', detail: join(last, ...(s.warnings ?? [])), canBackUpNow: true, canBackUpAnyway: false, needsSetup: false };
    case 'paused':
      return {
        headline: 'Backup paused',
        detail: join(
          s.reason === 'existing-bookmarks'
            ? 'WayMark already has bookmarks for this account.'
            : 'Bookmarks were changed elsewhere (for example a restore in History, or another browser).',
          'Backing up this browser will make its bookmarks the current version; the server keeps the earlier ones in History.',
          last,
        ),
        badge: { text: 'II', colour: AMBER },
        canBackUpNow: false,
        canBackUpAnyway: true,
        needsSetup: false,
      };
    case 'key-rejected':
      return {
        headline: 'Device key not accepted',
        detail: 'Create a new key on the Devices page in WayMark and save it in the options.',
        badge: { text: '!', colour: RED },
        canBackUpNow: false,
        canBackUpAnyway: false,
        needsSetup: true,
      };
    case 'error':
      return {
        headline: 'Backup failed',
        detail: join(s.message, 'It will be tried again on the next bookmark change, or choose Back up now.', last),
        badge: { text: '!', colour: RED },
        canBackUpNow: true,
        canBackUpAnyway: false,
        needsSetup: false,
      };
  }
}

function join(...parts: (string | undefined)[]): string | undefined {
  const s = parts.filter(Boolean).join(' ');
  return s || undefined;
}
