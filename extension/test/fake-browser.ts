// An in-memory Browser for tests: records alarms, badges and requests, and
// lets the test fire bookmark, import, alarm and startup events.
import type { Browser, Message } from '../src/browser.ts';
import type { NativeNode } from '../src/tree.ts';

export function fakeBrowser(opts: { tree?: NativeNode[]; fetch?: typeof fetch } = {}) {
  const store = new Map<string, unknown>();
  const listeners = {
    changed: [] as (() => void)[],
    importBegan: [] as (() => void)[],
    importEnded: [] as (() => void)[],
    startup: [] as (() => void)[],
    alarm: [] as ((n: string) => void)[],
  };
  let handler: ((m: Message) => Promise<unknown>) | undefined;
  const rec = {
    alarms: [] as { name: string; delay: number }[],
    badges: [] as ({ text: string; colour: string } | undefined)[],
    fetches: 0,
    treeReads: 0,
  };
  const b: Browser = {
    bookmarkTree: async () => { rec.treeReads++; return opts.tree ?? [{ id: '0', title: '', children: [] }]; },
    onBookmarksChanged: (cb) => { listeners.changed.push(cb); },
    onImport: (began, ended) => { listeners.importBegan.push(began); listeners.importEnded.push(ended); },
    onStartup: (cb) => { listeners.startup.push(cb); },
    storage: {
      get: async <T>(k: string) => structuredClone(store.get(k)) as T | undefined,
      set: async (k, v) => { store.set(k, structuredClone(v)); },
      onChanged: () => {},
    },
    alarms: {
      create: (name, delay) => { rec.alarms.push({ name, delay }); },
      onAlarm: (cb) => { listeners.alarm.push(cb); },
    },
    setBadge: async (badge) => { rec.badges.push(badge); },
    requestOrigin: async () => true,
    onMessage: (h) => { handler = h; },
    sendMessage: async () => { throw new Error('not used in the background'); },
    fetch: (async (...args: Parameters<typeof fetch>) => {
      rec.fetches++;
      if (!opts.fetch) throw new TypeError('no network in tests');
      return opts.fetch(...args);
    }) as typeof fetch,
  };
  return {
    b,
    store,
    rec,
    fire: {
      change: () => listeners.changed.forEach((f) => f()),
      importBegan: () => listeners.importBegan.forEach((f) => f()),
      importEnded: () => listeners.importEnded.forEach((f) => f()),
      startup: () => listeners.startup.forEach((f) => f()),
      alarm: (n: string) => listeners.alarm.forEach((f) => f(n)),
    },
    send: (m: Message) => handler!(m),
  };
}
