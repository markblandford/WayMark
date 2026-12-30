// The only file that touches the browser's extension APIs. Everything else
// gets a Browser and can be tested with a fake one.
//
// Bookmark writes are only exposed as a BookmarkWriter, and only apply.ts
// calls it (checked by test/readonly.test.ts).
import type { BookmarkWriter } from './apply.ts';
import type { NativeNode } from './tree.ts';

export type Message =
  | { type: 'sync-now' }
  | { type: 'choose-waymark' }
  | { type: 'choose-mine' }
  | { type: 'save-settings'; origin: string; key: string }
  | { type: 'test-connection' };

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
  /** A browser window gained focus (not fired when all windows lose focus). */
  onWindowFocused(cb: () => void): void;
  writer: BookmarkWriter;
  storage: {
    get<T>(key: string): Promise<T | undefined>;
    set(key: string, value: unknown): Promise<void>;
    onChanged(cb: (key: string) => void): void;
  };
  alarms: {
    create(name: string, delayInMinutes: number): void;
    onAlarm(cb: (name: string) => void): void;
  };
  setBadge(badge: { text: string; colour: string } | undefined): Promise<void>;
  requestOrigin(pattern: string): Promise<boolean>;
  onMessage(handler: (msg: Message) => Promise<unknown>): void;
  sendMessage<T>(msg: Message): Promise<T>;
  fetch: typeof fetch;
  omnibox: Omnibox;
  openTab(url: string, disposition: Disposition): void;
  openOptions(): void;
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
      onChanged(cb) {
        chrome.storage.onChanged.addListener((changes, area) => {
          if (area === 'local') for (const k of Object.keys(changes)) cb(k);
        });
      },
    },
    alarms: {
      // Creating an alarm with an existing name replaces it: that is the debounce.
      create: (name, delayInMinutes) => void chrome.alarms.create(name, { delayInMinutes }),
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
      chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
        handler(msg as Message).then(sendResponse, (err) => sendResponse({ error: String(err) }));
        return true; // keep the channel open for the async answer (works in both browsers)
      });
    },
    sendMessage: (msg) => chrome.runtime.sendMessage(msg),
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
  };
}
