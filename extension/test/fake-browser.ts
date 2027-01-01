// An in-memory Browser for tests: bookmarks live in a FakeBookmarks store
// whose writes fire change events like a real browser; it records alarms and
// badges, and lets the test fire import, alarm, focus and startup events.
import type { BookmarkWriter } from '../src/apply.ts';
import type { Browser, Disposition, Message, Sender, Suggestion, TabInfo } from '../src/browser.ts';
import { FakeBookmarks } from './fake-bookmarks.ts';

export function fakeBrowser(opts: { bookmarks?: FakeBookmarks; fetch?: typeof fetch; markup?: boolean } = {}) {
  const bookmarks = opts.bookmarks ?? new FakeBookmarks('chromium');
  const store = new Map<string, unknown>();
  const listeners = {
    changed: [] as (() => void)[],
    importBegan: [] as (() => void)[],
    importEnded: [] as (() => void)[],
    startup: [] as (() => void)[],
    focus: [] as (() => void)[],
    alarm: [] as ((n: string) => void)[],
    omniboxChanged: [] as ((text: string, suggest: (s: Suggestion[]) => void) => void)[],
    omniboxEntered: [] as ((text: string, d: Disposition) => void)[],
    tabLoaded: [] as ((t: TabInfo) => void)[],
    installed: [] as ((reason: string) => void)[],
  };
  // Capture-related state the test controls.
  const env = {
    tabs: new Map<number, TabInfo>(),
    activeTabId: undefined as number | undefined,
    focusedWindow: 1 as number | undefined,
    bookmarked: new Set<string>(),
    origins: new Set<string>(),
    grant: true, // whether requestOrigins is allowed
    screenshot: async (_w: number) => 'data:image/png;base64,AAAA',
    extract: async (_t: number) => ({ title: 'Page title', excerpt: 'Excerpt', text: 'Main text' }),
  };
  let handler: ((m: Message, from: Sender) => Promise<unknown>) | undefined;
  const rec = {
    alarms: [] as { name: string; delay: number }[],
    alarmClears: [] as string[],
    badges: [] as ({ text: string; colour: string } | undefined)[],
    fetches: 0,
    treeReads: 0,
    defaults: [] as string[], // omnibox default lines, in order
    suggestions: [] as Suggestion[][], // what was passed to suggest(), in order
    opened: [] as { url: string; disposition: Disposition }[],
    optionsOpened: 0,
    screenshots: 0,
    encodes: [] as { width: number; type: string; quality: number }[],
    pageScripts: [] as string[], // origins registerPageScript was called with, in order
  };
  const fireChanged = () => listeners.changed.forEach((f) => f());
  // Every write fires the change event synchronously, as early as possible:
  // the harshest case for "own changes must not look like user edits".
  const writer: BookmarkWriter = {
    create: async (d) => { const r = await bookmarks.create(d); fireChanged(); return r; },
    update: async (id, c) => { await bookmarks.update(id, c); fireChanged(); },
    move: async (id, d) => { await bookmarks.move(id, d); fireChanged(); },
    remove: async (id) => { await bookmarks.remove(id); fireChanged(); },
    removeTree: async (id) => { await bookmarks.removeTree(id); fireChanged(); },
  };
  const b: Browser = {
    bookmarkTree: async () => { rec.treeReads++; return bookmarks.getTree(); },
    onBookmarksChanged: (cb) => { listeners.changed.push(cb); },
    onImport: (began, ended) => { listeners.importBegan.push(began); listeners.importEnded.push(ended); },
    onStartup: (cb) => { listeners.startup.push(cb); },
    onInstalled: (cb) => { listeners.installed.push(cb); },
    onWindowFocused: (cb) => { listeners.focus.push(cb); },
    writer,
    storage: {
      get: async <T>(k: string) => structuredClone(store.get(k)) as T | undefined,
      set: async (k, v) => { store.set(k, structuredClone(v)); },
      remove: async (k) => { store.delete(k); },
      onChanged: () => {},
    },
    alarms: {
      create: (name, delay) => { rec.alarms.push({ name, delay }); },
      clear: (name) => { rec.alarmClears.push(name); },
      onAlarm: (cb) => { listeners.alarm.push(cb); },
    },
    setBadge: async (badge) => { rec.badges.push(badge); },
    requestOrigin: async () => true,
    onMessage: (h) => { handler = h; },
    sendMessage: async () => { throw new Error('not used in the background'); },
    registerPageScript: async (origin) => { rec.pageScripts.push(origin); },
    fetch: (async (...args: Parameters<typeof fetch>) => {
      rec.fetches++;
      if (!opts.fetch) throw new TypeError('no network in tests');
      return opts.fetch(...args);
    }) as typeof fetch,
    omnibox: {
      markup: opts.markup ?? true,
      onInputChanged: (cb) => { listeners.omniboxChanged.push(cb); },
      onInputEntered: (cb) => { listeners.omniboxEntered.push(cb); },
      setDefault: (d) => { rec.defaults.push(d); },
    },
    openTab: (url, disposition) => { rec.opened.push({ url, disposition }); },
    openOptions: () => { rec.optionsOpened++; },
    captureVisibleTab: async (w) => { rec.screenshots++; return env.screenshot(w); },
    encodeImage: async (_d, width, type, quality) => {
      rec.encodes.push({ width, type, quality });
      return new Blob([new Uint8Array(width)], { type });
    },
    extractPage: (t) => env.extract(t),
    activeTab: async () => (env.activeTabId === undefined ? undefined : env.tabs.get(env.activeTabId)),
    getTab: async (id) => env.tabs.get(id),
    focusedWindowId: async () => env.focusedWindow,
    isBookmarked: async (url) => env.bookmarked.has(url),
    onTabLoaded: (cb) => { listeners.tabLoaded.push(cb); },
    requestOrigins: async (o) => { if (!env.grant) return false; o.forEach((x) => env.origins.add(x)); return true; },
    removeOrigins: async (o) => { o.forEach((x) => env.origins.delete(x)); return true; },
    hasOrigins: async (o) => o.every((x) => env.origins.has(x)),
  };
  return {
    b,
    bookmarks,
    store,
    rec,
    fire: {
      change: fireChanged,
      importBegan: () => listeners.importBegan.forEach((f) => f()),
      importEnded: () => listeners.importEnded.forEach((f) => f()),
      startup: () => listeners.startup.forEach((f) => f()),
      focus: () => listeners.focus.forEach((f) => f()),
      alarm: (n: string) => listeners.alarm.forEach((f) => f(n)),
      omniboxChanged: (text: string) =>
        listeners.omniboxChanged.forEach((f) => f(text, (s) => { rec.suggestions.push(s); })),
      omniboxEntered: (text: string, d: Disposition = 'currentTab') => listeners.omniboxEntered.forEach((f) => f(text, d)),
      tabLoaded: (t: TabInfo) => listeners.tabLoaded.forEach((f) => f(t)),
      installed: (reason: string) => listeners.installed.forEach((f) => f(reason)),
    },
    env,
    send: (m: Message) => handler!(m, { page: false }),
    /** A message from a web page at origin, through the content script. */
    sendFromPage: (m: Message, origin: string) => handler!(m, { page: true, origin }),
  };
}

/** A fetch that serves a tiny WayMark tree API from memory (for wiring tests). */
export function fakeTreeApi() {
  let version = 0;
  let roots: unknown = { toolbar: [], menu: [], other: [], mobile: [] };
  const log: string[] = [];
  const f = (async (url: string, init: RequestInit) => {
    const path = new URL(url).pathname;
    const method = init.method ?? 'GET';
    log.push(`${method} ${path}`);
    if (method === 'GET' && path === '/api/ext/tree') {
      const inm = (init.headers as Record<string, string>)['If-None-Match'];
      if (inm === `"${version}"`) return new Response(null, { status: 304 });
      return Response.json({ version, roots });
    }
    if (method === 'PUT' && path === '/api/ext/tree') {
      const body = JSON.parse(String(init.body));
      if ((body.base ?? 0) !== version) return Response.json({ error: 'stale', current: version }, { status: 409 });
      version++;
      roots = body.roots;
      return Response.json({ version, changed: true });
    }
    return new Response('{}', { status: 404 });
  }) as unknown as typeof fetch;
  return { fetch: f, log, push: (r: unknown) => { version++; roots = r; } };
}
