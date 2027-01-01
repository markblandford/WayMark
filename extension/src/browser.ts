// The only file that touches the browser's extension APIs. Everything else
// gets a Browser and can be tested with a fake one.
//
// Bookmark writes are only exposed as a BookmarkWriter, and only apply.ts
// calls it (checked by test/readonly.test.ts).
import type { BookmarkWriter } from './apply.ts';
import type { NativeNode } from './tree.ts';
import { extractInPage, type Extracted, type ImageType } from './capture.ts';
import { originPattern } from './settings.ts';

/** What the extension needs to know about a tab. url is only present for
 *  tabs it has access to (activeTab after a click, or all-sites access). */
export type TabInfo = { id: number; windowId: number; url?: string; title: string; incognito: boolean; active: boolean; loading?: boolean };

export type Message =
  | { type: 'sync-now' }
  | { type: 'choose-waymark' }
  | { type: 'choose-mine' }
  | { type: 'save-settings'; origin: string; key: string }
  | { type: 'test-connection' }
  | { type: 'capture'; tabId: number; save: boolean }
  // From the content script on WayMark's own pages (src/page.ts): is this
  // page the configured server? Only it and sync-now are accepted from pages.
  | { type: 'page-hello' };

/** Where a message came from: an extension page, or a web page (through the
 *  content script), with that page's origin. */
export type Sender = { page: false } | { page: true; origin: string };

/** Where the browser wants an address-bar choice opened. */
export type Disposition = 'currentTab' | 'newForegroundTab' | 'newBackgroundTab';

/** One address-bar suggestion: content is what onInputEntered receives if it is chosen. */
export type Suggestion = { content: string; description: string };

export interface Omnibox {
  /** Chromium parses descriptions as XML (<match>, <url>, <dim>); Firefox shows plain text. */
  markup: boolean;
  onInputChanged(cb: (text: string, suggest: (s: Suggestion[]) => void) => void): void;
  onInputEntered(cb: (text: string, disposition: Disposition) => void): void;
  setDefault(description: string): void;
}

export interface Browser {
  bookmarkTree(): Promise<NativeNode[]>;
  onBookmarksChanged(cb: () => void): void;
  onImport(began: () => void, ended: () => void): void;
  onStartup(cb: () => void): void;
  /** The extension was installed, or updated ("install" / "update" / …). */
  onInstalled(cb: (reason: string) => void): void;
  /** A browser window gained focus (not fired when all windows lose focus). */
  onWindowFocused(cb: () => void): void;
  writer: BookmarkWriter;
  storage: {
    get<T>(key: string): Promise<T | undefined>;
    set(key: string, value: unknown): Promise<void>;
    remove(key: string): Promise<void>;
    onChanged(cb: (key: string) => void): void;
  };
  alarms: {
    create(name: string, delayInMinutes: number): void;
    clear(name: string): void;
    onAlarm(cb: (name: string) => void): void;
  };
  setBadge(badge: { text: string; colour: string } | undefined): Promise<void>;
  requestOrigin(pattern: string): Promise<boolean>;
  onMessage(handler: (msg: Message, from: Sender) => Promise<unknown>): void;
  /** Runs page.js on origin's pages (replacing any earlier registration),
   *  so WayMark's pages can ask for a sync. */
  registerPageScript(origin: string): Promise<void>;
  sendMessage<T>(msg: Message): Promise<T>;
  fetch: typeof fetch;
  omnibox: Omnibox;
  openTab(url: string, disposition: Disposition): void;
  openOptions(): void;

  // Capture (docs/capture.md).
  captureVisibleTab(windowId: number): Promise<string>;
  encodeImage(dataUrl: string, width: number, type: ImageType, quality: number): Promise<Blob>;
  extractPage(tabId: number): Promise<Extracted>;
  activeTab(): Promise<TabInfo | undefined>;
  getTab(tabId: number): Promise<TabInfo | undefined>;
  focusedWindowId(): Promise<number | undefined>;
  isBookmarked(url: string): Promise<boolean>;
  /** A tab finished loading (fired for every tab; url only when accessible). */
  onTabLoaded(cb: (tab: TabInfo) => void): void;
  requestOrigins(patterns: string[]): Promise<boolean>;
  removeOrigins(patterns: string[]): Promise<boolean>;
  hasOrigins(patterns: string[]): Promise<boolean>;
}

function tabInfo(t: chrome.tabs.Tab | undefined): TabInfo | undefined {
  if (!t || t.id === undefined) return undefined;
  return { id: t.id, windowId: t.windowId, url: t.url, title: t.title ?? '', incognito: t.incognito, active: t.active, loading: t.status === 'loading' };
}

/** The real adapter. chrome.* is only read when a method is called, so
 *  importing this file outside a browser (in tests) is harmless. */
export function chromeBrowser(): Browser {
  return {
    bookmarkTree: () => chrome.bookmarks.getTree() as Promise<NativeNode[]>,
    onBookmarksChanged(cb) {
      chrome.bookmarks.onCreated.addListener(cb);
      chrome.bookmarks.onChanged.addListener(cb);
      chrome.bookmarks.onMoved.addListener(cb);
      chrome.bookmarks.onRemoved.addListener(cb);
      chrome.bookmarks.onChildrenReordered?.addListener(cb); // not in Firefox
    },
    onImport(began, ended) {
      chrome.bookmarks.onImportBegan?.addListener(began); // Chromium only
      chrome.bookmarks.onImportEnded?.addListener(ended);
    },
    onStartup: (cb) => chrome.runtime.onStartup.addListener(cb),
    onInstalled: (cb) => chrome.runtime.onInstalled.addListener((d) => cb(d.reason)),
    onWindowFocused(cb) {
      chrome.windows.onFocusChanged.addListener((windowId) => {
        if (windowId !== chrome.windows.WINDOW_ID_NONE) cb();
      });
    },
    writer: {
      create: (d) => chrome.bookmarks.create(d as chrome.bookmarks.CreateDetails),
      update: (id, changes) => chrome.bookmarks.update(id, changes),
      move: (id, dest) => chrome.bookmarks.move(id, dest),
      remove: (id) => chrome.bookmarks.remove(id),
      removeTree: (id) => chrome.bookmarks.removeTree(id),
    },
    storage: {
      async get<T>(key: string) {
        const r = await chrome.storage.local.get(key);
        return r[key] as T | undefined;
      },
      set: (key, value) => chrome.storage.local.set({ [key]: value }),
      remove: (key) => chrome.storage.local.remove(key),
      onChanged(cb) {
        chrome.storage.onChanged.addListener((changes, area) => {
          if (area === 'local') for (const k of Object.keys(changes)) cb(k);
        });
      },
    },
    alarms: {
      // Creating an alarm with an existing name replaces it: that is the debounce.
      create: (name, delayInMinutes) => void chrome.alarms.create(name, { delayInMinutes }),
      clear: (name) => void chrome.alarms.clear(name),
      onAlarm: (cb) => chrome.alarms.onAlarm.addListener((a) => cb(a.name)),
    },
    async setBadge(badge) {
      await chrome.action.setBadgeText({ text: badge?.text ?? '' });
      if (badge) await chrome.action.setBadgeBackgroundColor({ color: badge.colour });
    },
    // Must be called straight from a click handler (before any await), or
    // the browser refuses to show the prompt.
    requestOrigin: (pattern) => chrome.permissions.request({ origins: [pattern] }),
    onMessage(handler) {
      chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
        handler(msg as Message, senderOf(sender)).then(sendResponse, (err) => sendResponse({ error: String(err) }));
        return true; // keep the channel open for the async answer (works in both browsers)
      });
    },
    sendMessage: (msg) => chrome.runtime.sendMessage(msg),
    async registerPageScript(origin) {
      const id = 'waymark-page';
      // Registered scripts persist across sessions; replace any earlier one.
      await chrome.scripting.unregisterContentScripts({ ids: [id] }).catch(() => {});
      await chrome.scripting.registerContentScripts([{
        id, js: ['page.js'], runAt: 'document_start', persistAcrossSessions: true,
        // Match patterns ignore ports; the background checks the exact origin.
        matches: [originPattern(origin)],
      }]);
    },
    fetch: (input, init) => fetch(input, init),
    omnibox: {
      // runtime.getBrowserInfo exists only in Firefox, which shows plain text.
      markup: typeof (globalThis as { browser?: { runtime?: { getBrowserInfo?: unknown } } }).browser?.runtime?.getBrowserInfo !== 'function',
      onInputChanged: (cb) => chrome.omnibox.onInputChanged.addListener((text, suggest) => cb(text, suggest)),
      onInputEntered: (cb) => chrome.omnibox.onInputEntered.addListener((text, d) => cb(text, d as Disposition)),
      setDefault: (description) => void chrome.omnibox.setDefaultSuggestion({ description }),
    },
    openTab(url, disposition) {
      // Setting a tab's URL needs no "tabs" permission (only reading it does).
      if (disposition === 'currentTab') void chrome.tabs.update({ url });
      else void chrome.tabs.create({ url, active: disposition === 'newForegroundTab' });
    },
    openOptions: () => void chrome.runtime.openOptionsPage(),

    captureVisibleTab: (windowId) => chrome.tabs.captureVisibleTab(windowId, { format: 'png' }),
    async encodeImage(dataUrl, width, type, quality) {
      // Decode, scale to width with the same proportions, and encode. Works in
      // Chromium's service worker and Firefox's event page alike.
      const bitmap = await createImageBitmap(await (await fetch(dataUrl)).blob());
      const height = Math.max(1, Math.round((bitmap.height * width) / bitmap.width));
      const canvas = new OffscreenCanvas(width, height);
      const ctx = canvas.getContext('2d')!;
      ctx.imageSmoothingQuality = 'high';
      ctx.drawImage(bitmap, 0, 0, width, height);
      bitmap.close();
      return canvas.convertToBlob({ type, quality });
    },
    async extractPage(tabId) {
      // Readability runs in the extension's isolated world, on a copy of the
      // document; the page's own scripts never see it.
      await chrome.scripting.executeScript({ target: { tabId }, files: ['vendor/Readability.js'] });
      const [r] = await chrome.scripting.executeScript({ target: { tabId }, func: extractInPage });
      return (r?.result as Extracted | undefined) ?? { title: '', excerpt: '', text: '' };
    },
    activeTab: async () => tabInfo((await chrome.tabs.query({ active: true, currentWindow: true }))[0]),
    getTab: async (tabId) => {
      try {
        return tabInfo(await chrome.tabs.get(tabId));
      } catch {
        return undefined; // closed
      }
    },
    focusedWindowId: async () => {
      const w = await chrome.windows.getLastFocused();
      return w.focused ? w.id : undefined;
    },
    async isBookmarked(url) {
      try {
        return (await chrome.bookmarks.search({ url })).length > 0;
      } catch {
        return false; // not a URL the bookmarks API accepts
      }
    },
    onTabLoaded(cb) {
      chrome.tabs.onUpdated.addListener((_id, change, tab) => {
        if (change.status === 'complete') {
          const t = tabInfo(tab);
          if (t) cb(t);
        }
      });
    },
    requestOrigins: (origins) => chrome.permissions.request({ origins }),
    removeOrigins: (origins) => chrome.permissions.remove({ origins }),
    hasOrigins: (origins) => chrome.permissions.contains({ origins }),
  };
}

/** A message from a tab's web page came through the content script; one from
 *  the popup or options page is the extension's own. */
function senderOf(sender: chrome.runtime.MessageSender): Sender {
  const own = chrome.runtime.getURL('');
  const url = sender.url ?? '';
  if (sender.tab && !url.startsWith(own)) {
    try {
      return { page: true, origin: new URL(url).origin };
    } catch {
      return { page: true, origin: '' };
    }
  }
  return { page: false };
}
