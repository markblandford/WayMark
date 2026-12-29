// One backup attempt: decides what to do from the saved state and the
// server's answer, and returns the next state. No browser APIs here; the
// caller passes in what it needs, so every branch is testable with fakes.
import type { Client } from './api.ts';
import { mapTree } from './map.ts';
import type { NativeNode } from './tree.ts';

export type Status = 'unconfigured' | 'ok' | 'paused' | 'key-rejected' | 'error';

export type State = {
  status: Status;
  base?: number; // the version this install last pushed or confirmed
  reason?: 'changed-elsewhere' | 'existing-bookmarks'; // why it is paused
  message?: string; // error text
  lastBackupAt?: string;
  version?: number;
  bookmarks?: number;
  folders?: number;
  warnings?: string[];
  running?: boolean; // a backup is in progress (shown as "Backing up…")
};

export type BackupDeps = {
  client: Client | undefined; // undefined when no settings are saved
  readTree: () => Promise<NativeNode[]>;
  now: () => Date;
};

export const INITIAL: State = { status: 'unconfigured' };

export async function runBackup(deps: BackupDeps, state: State, opts: { force?: boolean } = {}): Promise<State> {
  if (!deps.client) return { status: 'unconfigured' };
  if (!opts.force && (state.status === 'paused' || state.status === 'key-rejected')) return state;

  const mapped = mapTree(await deps.readTree());

  let base = state.base;
  if (opts.force) {
    const cur = await deps.client.currentVersion();
    if (cur.kind !== 'ok') return failure(state, cur);
    base = cur.value || undefined; // version 0 means "nothing yet": push without a base
  }

  const res = await deps.client.push(base, mapped.roots);
  if (res.kind === 'ok') {
    return {
      status: 'ok',
      base: res.value.version,
      version: res.value.version,
      lastBackupAt: deps.now().toISOString(),
      bookmarks: mapped.bookmarks,
      folders: mapped.folders,
      warnings: mapped.warnings,
    };
  }
  if (res.kind === 'stale') {
    return { ...state, status: 'paused', reason: base === undefined ? 'existing-bookmarks' : 'changed-elsewhere', message: undefined };
  }
  return failure(state, res);
}

function failure(state: State, r: { kind: 'unauthorized' } | { kind: 'rejected' | 'unreachable'; message: string } | { kind: 'stale' }): State {
  if (r.kind === 'unauthorized') return { ...state, status: 'key-rejected', message: undefined };
  if (r.kind === 'stale') return { ...state, status: 'paused', reason: 'changed-elsewhere' };
  return { ...state, status: 'error', message: r.message };
}
