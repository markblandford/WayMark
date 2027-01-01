// One sync attempt: decides, from the saved state, the browser's tree and the
// server's answers, whether to do nothing, push, apply, record an identical
// tree, or ask the user. Returns the next state. No browser APIs: everything
// arrives through SyncDeps, so each branch is tested with fakes.
import type { Client, Result } from './api.ts';
import type { ApplyResult } from './apply.ts';
import { treeHash } from './canonical.ts';
import { mapTree, type Mapped } from './map.ts';
import type { NativeNode, Roots } from './tree.ts';
import { restoreUrlForms, urlForms } from './urlkey.ts';

export type Status = 'unconfigured' | 'ok' | 'choice' | 'key-rejected' | 'error';
/** Why a choice is waiting. 'reset': WayMark's history no longer has the
 *  version this install last synced (a restore from a backup, or a rebuild). */
/** Chromium's stand-in folders WayMark created (see map.ts). */
export type StandIns = { menuFolderId?: string; mobileFolderId?: string };

export type Reason = 'first-sync' | 'conflict' | 'reset';
export type Trigger = 'change' | 'focus' | 'sync-now' | 'choose-waymark' | 'choose-mine';

export type State = {
  status: Status;
  /** The version this install last pushed or applied: its number, its tag
   *  (absent if synced before versions had tags, or with an older server),
   *  and its tree hash. */
  synced?: { version: number; tag?: string; hash: string };
  reason?: Reason; // why a choice is waiting
  message?: string; // error text
  lastSyncAt?: string;
  version?: number;
  bookmarks?: number;
  folders?: number;
  warnings?: string[];
  running?: boolean;
  /** WayMark's spellings of addresses this browser stores differently (key ->
   *  spelling; see urlkey.ts), so they're sent back as WayMark has them. */
  urlForms?: Record<string, string>;
  /** Chromium: the "Bookmarks Menu" stand-in folder WayMark created. */
  menuFolderId?: string;
  /** Chromium without a Mobile root: the "Mobile bookmarks" stand-in WayMark created. */
  mobileFolderId?: string;
};

export const INITIAL: State = { status: 'unconfigured' };

export type SyncDeps = {
  client: Client | undefined; // undefined when no settings are saved
  readTree: () => Promise<NativeNode[]>;
  /** Plans, applies and verifies a target tree (apply.ts, with the browser's writer). */
  applyTree: (target: Roots, standIns?: StandIns) => Promise<ApplyResult>;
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

  // The browser's tree, with its own spellings of WayMark's addresses turned
  // back into WayMark's (specs/bookmark-sync): hashes and pushes use these.
  const standIns: StandIns = { ...(state.menuFolderId && { menuFolderId: state.menuFolderId }), ...(state.mobileFolderId && { mobileFolderId: state.mobileFolderId }) };
  const read = mapTree(await d.readTree(), standIns);
  const local: Mapped = { ...read, roots: restoreUrlForms(read.roots, state.urlForms) };
  const lh = await treeHash(local.roots);

  const record = async (version: number, m: Mapped, tag: string | undefined,
    ids: StandIns = { ...(state.menuFolderId && { menuFolderId: state.menuFolderId }), ...(state.mobileFolderId && { mobileFolderId: state.mobileFolderId }) }): Promise<State> => ({
    status: 'ok',
    synced: { version, ...(tag && { tag }), hash: await treeHash(m.roots) },
    version,
    lastSyncAt: d.now().toISOString(),
    bookmarks: m.bookmarks,
    folders: m.folders,
    warnings: m.warnings,
    ...(ids.menuFolderId && { menuFolderId: ids.menuFolderId }),
    ...(ids.mobileFolderId && { mobileFolderId: ids.mobileFolderId }),
    // Remember WayMark's spellings of addresses the browser rewrites; only
    // those in this tree, so the map stays small.
    ...(Object.keys(urlForms(m.roots)).length > 0 && { urlForms: urlForms(m.roots) }),
  });
  const ask = (reason: Reason): State => ({ ...state, status: 'choice', reason, message: undefined });
  const fail = (r: Result<never>, keep: State = state): State =>
    r.kind === 'unauthorized' ? { ...keep, status: 'key-rejected', message: undefined }
      : { ...keep, status: keep.status === 'choice' ? 'choice' : 'error', message: 'message' in r ? r.message : 'The server refused the request.' };

  async function apply(version: number, roots: Roots, tag: string | undefined): Promise<State> {
    const res = await d.applyTree(roots, standIns);
    if (!res.ok) {
      const what = res.differs ? `'${res.differs.title}' in ${res.differs.path} isn't as WayMark has it` : 'bookmarks changed while WayMark was updating them';
      return { ...state, status: 'error', message: `Sync didn't complete: ${what}. It will try again at the next check.` };
    }
    // Recorded in WayMark's spellings: the browser's copy differs only in how
    // it stores some addresses.
    return record(version, { ...res.mapped, roots: restoreUrlForms(res.mapped.roots, urlForms(roots)) }, tag,
      { ...(res.menuFolderId && { menuFolderId: res.menuFolderId }), ...(res.mobileFolderId && { mobileFolderId: res.mobileFolderId }) });
  }

  async function push(base: number | undefined, retried: boolean, baseTag?: string): Promise<State> {
    const r = await client.push(base, local.roots, baseTag);
    if (r.kind === 'ok') return record(r.value.version, local, r.value.tag);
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
    if (r.kind === 'ok') return record(r.value.version, local, r.value.tag);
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
    // The server's snapshot reasons are first-sync and conflict; a reset is
    // saved as a conflict (this browser's bookmarks against WayMark's).
    const snap = await client.snapshot(state.reason === 'first-sync' ? 'first-sync' : 'conflict', local.roots);
    if (snap.kind !== 'ok') return fail(snap);
    return apply(pulled.value.version, pulled.value.roots, pulled.value.tag);
  }

  // --- A check ---------------------------------------------------------------
  async function check(retried: boolean): Promise<State> {
    const synced = state.synced;
    // Name the version we have (number and tag), and ask whether WayMark's
    // history still has it: after a restore from a backup it doesn't.
    const pulled = await client.pull(retried ? undefined : synced?.version, {
      ...(!retried && synced?.tag && { tag: synced.tag }),
      ...(synced?.tag && { synced: { version: synced.version, tag: synced.tag } }),
    });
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
      if ((await treeHash(server.roots)) === lh) return record(server.version, local, server.tag);
      return ask('first-sync');
    }

    const dirty = lh !== synced.hash;
    if (pulled.value.notModified) {
      // Nothing newer. Push local changes only for an edit or "Sync now".
      if (dirty && (trigger === 'change' || trigger === 'sync-now')) return push(synced.version, retried, synced.tag);
      return state.status === 'error' ? { ...state, status: 'ok', message: undefined } : state;
    }

    const server = pulled.value;
    if ((await treeHash(server.roots)) === lh) return record(server.version, local, server.tag); // identical: not a conflict
    // WayMark's history was restored or rebuilt: its number went backwards,
    // or it no longer has the version we synced. Never apply that unasked,
    // even with nothing local to lose (specs/bookmark-sync).
    if (server.version < synced.version || (synced.tag !== undefined && server.syncedKnown === false)) return ask('reset');
    if (server.version === synced.version) {
      // The version we already have (an older server, or an install that
      // synced before tags): push our changes on top.
      return dirty && (trigger === 'change' || trigger === 'sync-now') ? push(synced.version, true, synced.tag) : state;
    }
    if (!dirty) return apply(server.version, server.roots, server.tag); // nothing local would be lost
    return ask('conflict');
  }
  return check(false);
}
