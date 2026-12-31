// The options page's setup steps (docs/extension.md): which step is done,
// available or locked, and what the first-sync step shows. Browser-free;
// tested with node:test.
import type { VersionSummary } from './api.ts';
import { canonical } from './canonical.ts';
import { parseServerUrl, type Settings } from './settings.ts';
import type { State } from './sync.ts';
import type { Roots } from './tree.ts';

export type Step = 'server' | 'key' | 'save' | 'browser-sync' | 'first-sync';
export type StepState = 'done' | 'current' | 'locked';

export type SetupInput = {
  serverInput: string; // the server field as typed
  settings?: Settings; // saved
  connected?: { origin: string; email: string }; // the last successful connection test
  browserSyncDone: boolean; // the browser-sync step's checkbox
  state: State;
};

export function setupSteps(i: SetupInput): Record<Step, StepState> & { complete: boolean } {
  const url = parseServerUrl(i.serverInput);
  const origin = url.ok ? url.value : undefined;
  const saved = !!origin && i.settings?.origin === origin;
  const tested = saved && i.connected?.origin === origin;
  const synced = tested && !!i.state.synced;
  const after = (ok: boolean, done: boolean): StepState => (!ok ? 'locked' : done ? 'done' : 'current');
  return {
    server: origin ? 'done' : 'current',
    key: after(!!origin, saved),
    save: after(!!origin, tested),
    'browser-sync': after(tested, i.browserSyncDone),
    'first-sync': after(tested, synced), // the browser-sync step never blocks this
    complete: synced,
  };
}

export type ServerSide =
  | { kind: 'ok'; version: number; roots: Roots; current: VersionSummary | null }
  | { kind: 'unreachable'; message: string };

export type FirstSyncPreview =
  | { kind: 'empty'; browserCount: number } // starting uploads this browser's bookmarks
  | { kind: 'same'; count: number } // nothing to choose
  | { kind: 'choose'; server: { count: number; from: string; at: string }; browserCount: number; suggest: 'waymark' | null }
  | { kind: 'unreachable'; message: string };

/** Both sides of the first sync, before anything changes. "Same" uses the
 *  same comparison as sync itself, so it never says "same" and then asks. */
export function firstSyncPreview(server: ServerSide, browser: { roots: Roots; bookmarks: number }): FirstSyncPreview {
  if (server.kind === 'unreachable') return { kind: 'unreachable', message: server.message };
  if (server.version === 0 || !server.current) return { kind: 'empty', browserCount: browser.bookmarks };
  if (canonical(server.roots) === canonical(browser.roots)) return { kind: 'same', count: browser.bookmarks };
  const c = server.current;
  return {
    kind: 'choose',
    server: { count: c.bookmarks, from: c.from, at: c.createdAt },
    browserCount: browser.bookmarks,
    // A browser with far fewer bookmarks is most likely joining.
    suggest: browser.bookmarks * 2 < c.bookmarks ? 'waymark' : null,
  };
}

/** The server's Devices page, with a name suggested for the new key. */
export function devicesLink(origin: string, name: string): string {
  return `${origin}/devices?${new URLSearchParams({ name })}`;
}

/** A name for this browser's key, from its user agent. */
export function browserName(userAgent: string): string {
  const b = /Firefox\//.test(userAgent) ? 'Firefox' : /Edg\//.test(userAgent) ? 'Edge' : 'Chrome';
  return `${b} on this computer`;
}
