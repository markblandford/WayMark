// One sync attempt: decides, from the saved state, the browser's tree and the
// server's answers, whether to do nothing, push, apply, record an identical
// tree, or ask the user. Returns the next state. No browser APIs: everything
// arrives through SyncDeps, so each branch is tested with fakes.
import type { Client, Result } from './api.ts';
import type { ApplyResult } from './apply.ts';
import { treeHash } from './canonical.ts';
import { mapTree, type Mapped } from './map.ts';
import type { NativeNode, Roots } from './tree.ts';

export type Status = 'unconfigured' | 'ok' | 'choice' | 'key-rejected' | 'error';
export type Reason = 'first-sync' | 'conflict';
export type Trigger = 'change' | 'focus' | 'sync-now' | 'choose-waymark' | 'choose-mine';

export type State = {
  status: Status;
  /** The version this install last pushed or applied, and its tree hash. */
  synced?: { version: number; hash: string };
  reason?: Reason; // why a choice is waiting
  message?: string; // error text
  lastSyncAt?: string;
  version?: number;
  bookmarks?: number;
  folders?: number;
  warnings?: string[];
  running?: boolean;
  /** Chromium: the "Bookmarks Menu" stand-in folder WayMark created. */
  menuFolderId?: string;
};

export const INITIAL: State = { status: 'unconfigured' };

export type SyncDeps = {
  client: Client | undefined; // undefined when no settings are saved
  readTree: () => Promise<NativeNode[]>;
  /** Plans, applies and verifies a target tree (apply.ts, with the browser's writer). */
  applyTree: (target: Roots, menuFolderId?: string) => Promise<ApplyResult>;
  now: () => Date;
};

/**
 * Brings an older stored state up to date. The backup-only release stored
 * `base` and could be 'paused'; neither tells us which tree was synced, so
 * such an install starts again from first sync.
 */
export type StoredState = Omit<State, 'status'> & { status: string; base?: number; reason?: string };

export function migrate(s: StoredState): State {
  if (s.status === 'paused' || (s.base !== undefined && !s.synced)) {
    const { base: _base, reason: _reason, ...rest } = s;
    return { ...rest, status: 'ok', synced: undefined };
  }
  return s as State;
}

export async function runSync(d: SyncDeps, prev: StoredState, trigger: Trigger): Promise<State> {
  if (!d.client) return { status: 'unconfigured' };
  const client = d.client;
  const state = migrate(prev);
  const choosing = trigger === 'choose-waymark' || trigger === 'choose-mine';

  if (choosing && state.status !== 'choice') return state;
  if (!choosing && (state.status === 'choice' || state.status === 'key-rejected')) return state;

  const local = mapTree(await d.readTree(), { ...(state.menuFolderId && { menuFolderId: state.menuFolderId }) });
  const lh = await treeHash(local.roots);

  const record = async (version: number, m: Mapped, menuFolderId = state.menuFolderId): Promise<State> => ({
    status: 'ok',
    synced: { version, hash: await treeHash(m.roots) },
    version,
    lastSyncAt: d.now().toISOString(),
    bookmarks: m.bookmarks,
    folders: m.folders,
    warnings: m.warnings,
    ...(menuFolderId && { menuFolderId }),
  });
  const ask = (reason: Reason): State => ({ ...state, status: 'choice', reason, message: undefined });
  const fail = (r: Result<never>, keep: State = state): State =>
    r.kind === 'unauthorized' ? { ...keep, status: 'key-rejected', message: undefined }
      : { ...keep, status: keep.status === 'choice' ? 'choice' : 'error', message: 'message' in r ? r.message : 'The server refused the request.' };

  async function apply(version: number, roots: Roots): Promise<State> {
    const res = await d.applyTree(roots, state.menuFolderId);
    if (!res.ok) {
      return { ...state, status: 'error', message: "Sync didn't complete: bookmarks changed while WayMark was updating them. It will try again at the next check." };
    }
    return record(version, res.mapped, res.menuFolderId);
  }

  async function push(base: number | undefined, retried: boolean): Promise<State> {
    const r = await client.push(base, local.roots);
    if (r.kind === 'ok') return record(r.value.version, local);
    if (r.kind === 'stale') {
      // Someone pushed between our check and our push: check again, once.
      return retried ? ask(state.synced ? 'conflict' : 'first-sync') : check(true);
    }
    return fail(r);
  }

  // --- The user's choice ---------------------------------------------------
  if (trigger === 'choose-mine') {
    const cur = await client.currentVersion();
    if (cur.kind !== 'ok') return fail(cur);
    const r = await client.push(cur.value || undefined, local.roots);
    if (r.kind === 'ok') return record(r.value.version, local);
    if (r.kind === 'stale') return ask(state.reason ?? 'conflict'); // yet another change: ask again
    return fail(r);
  }
  if (trigger === 'choose-waymark') {
    const pulled = await client.pull();
    if (pulled.kind !== 'ok') return fail(pulled);
    if (pulled.value.notModified) return state; // cannot happen without If-None-Match
    if (pulled.value.version === 0) return push(undefined, true); // nothing on the server: keep this browser's
    // Save this browser's tree before replacing it. Only a stored snapshot,
    // or the server saying it is not needed, lets the replacement go ahead.
    const snap = await client.snapshot(state.reason ?? 'conflict', local.roots);
    if (snap.kind !== 'ok') return fail(snap);
    return apply(pulled.value.version, pulled.value.roots);
  }

  // --- A check ---------------------------------------------------------------
  async function check(retried: boolean): Promise<State> {
    const synced = state.synced;
    const pulled = await client.pull(retried ? undefined : synced?.version);
    if (pulled.kind !== 'ok') return fail(pulled);

    if (!synced) {
      // First sync of this install.
      if (pulled.value.notModified) return state;
      const server = pulled.value;
      if (server.version === 0) {
        // Nothing on the server yet: upload, but only for an edit or "Sync
        // now" (a focus check never pushes).
        return trigger === 'change' || trigger === 'sync-now' ? push(undefined, retried) : state;
      }
      if ((await treeHash(server.roots)) === lh) return record(server.version, local);
      return ask('first-sync');
    }

    const dirty = lh !== synced.hash;
    if (pulled.value.notModified) {
      // Nothing newer. Push local changes only for an edit or "Sync now".
      if (dirty && (trigger === 'change' || trigger === 'sync-now')) return push(synced.version, retried);
      return state.status === 'error' ? { ...state, status: 'ok', message: undefined } : state;
    }

    const server = pulled.value;
    if ((await treeHash(server.roots)) === lh) return record(server.version, local); // identical: not a conflict
    if (server.version === synced.version) {
      // Retried pull of the version we already have: push our changes on top.
      return dirty && (trigger === 'change' || trigger === 'sync-now') ? push(synced.version, true) : state;
    }
    if (!dirty) return apply(server.version, server.roots); // nothing local would be lost
    return ask('conflict');
  }
  return check(false);
}
