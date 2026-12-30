// Automatic capture (docs/capture.md): with the option on, a bookmarked page
// without a capture is captured once when the user visits it. Browser-free;
// tested with node:test. It never sends the server an address that isn't
// bookmarked in this browser, and never runs in private windows.
import { makeClient } from './api.ts';
import type { Browser, TabInfo } from './browser.ts';
import { captureDeps, isWebPage } from './capture-actions.ts';
import { capturePage, type CaptureOutcome } from './capture.ts';
import { originPattern, type Settings } from './settings.ts';

export const SETTLE_MS = 1_500; // let the page render before the screenshot
export const AUTO_SETTING = 'autoCapture';
/** The optional access automatic capture needs (requested by the switch). */
export const ALL_SITES = ['https://*/*', 'http://*/*'];

export type AutoDeps = {
  /** The option is on and all-sites access is held. */
  enabled(): Promise<boolean>;
  focusedWindowId(): Promise<number | undefined>;
  isBookmarked(url: string): Promise<boolean>;
  /** "no-page": the server doesn't know the page yet (not synced). */
  needed(url: string): Promise<'yes' | 'no' | 'no-page'>;
  getTab(id: number): Promise<TabInfo | undefined>;
  capture(tab: TabInfo & { url: string }): Promise<CaptureOutcome>;
  delay(ms: number): Promise<void>;
};

export function makeAutoCapture(d: AutoDeps) {
  const asked = new Set<string>(); // addresses already asked about this session
  let running = false;

  /** A tab finished loading. Resolves when done (tests await it). */
  async function loaded(tab: TabInfo): Promise<'captured' | 'skipped' | 'failed'> {
    if (running) return 'skipped'; // one at a time; others are dropped
    const url = tab.url;
    if (!isWebPage(url) || tab.incognito || !tab.active) return 'skipped';
    running = true;
    try {
      if (!(await d.enabled())) return 'skipped';
      if ((await d.focusedWindowId()) !== tab.windowId) return 'skipped';
      if (!(await d.isBookmarked(url))) return 'skipped';
      if (asked.has(url)) return 'skipped';
      asked.add(url);
      const need = await d.needed(url);
      if (need === 'no-page') asked.delete(url); // a new bookmark not synced yet: ask on the next visit
      if (need !== 'yes') return 'skipped';
      await d.delay(SETTLE_MS);
      // Still the same page in the visible tab of the focused window?
      const now = await d.getTab(tab.id);
      if (!now || now.url !== url || !now.active || (await d.focusedWindowId()) !== tab.windowId) {
        asked.delete(url); // try again on the next visit
        return 'skipped';
      }
      const out = await d.capture({ ...now, url });
      if (out.kind === 'ok') return 'captured';
      if (!out.notNeeded) asked.delete(url); // a failure is retried on the next visit
      return 'failed';
    } finally {
      running = false;
    }
  }
  return { loaded };
}

/** Connects automatic capture to the browser. */
export function wireAutoCapture(b: Browser) {
  const settings = () => b.storage.get<Settings>('settings');
  const client = async () => {
    const s = await settings();
    return s ? makeClient({ origin: s.origin, key: s.key, fetch: b.fetch }) : undefined;
  };
  const auto = makeAutoCapture({
    enabled: async () => (await b.storage.get<boolean>(AUTO_SETTING)) === true && (await settings()) !== undefined && (await b.hasOrigins(ALL_SITES)),
    focusedWindowId: () => b.focusedWindowId(),
    isBookmarked: (url) => b.isBookmarked(url),
    needed: async (url) => {
      const c = await client();
      const r = await c?.captureNeeded(url);
      if (r?.kind !== 'ok') return 'no';
      return r.value.needed ? 'yes' : r.value.reason === 'no-page' ? 'no-page' : 'no';
    },
    getTab: (id) => b.getTab(id),
    capture: async (tab) => {
      const c = await client();
      if (!c) return { kind: 'failed', message: 'not set up' };
      return capturePage(captureDeps(b, c), { id: tab.id, windowId: tab.windowId, url: tab.url, title: tab.title }, 'auto');
    },
    delay: (ms) => new Promise((r) => setTimeout(r, ms)),
  });
  // Registered always (listeners must exist when the worker wakes), but it
  // returns at once without a URL, i.e. without all-sites access.
  b.onTabLoaded((tab) => void auto.loaded(tab));
  return auto;
}

// The options switch. turnOn takes the permission request already started in
// the click handler: browsers only show the prompt during the click itself.

export type SwitchResult = { on: boolean; message?: string; serverAccessLost?: boolean };

export async function turnOn(b: Browser, request: Promise<boolean>): Promise<SwitchResult> {
  if (!(await request)) {
    return { on: false, message: 'WayMark needs access to all sites to capture pages automatically. Nothing changed.' };
  }
  await b.storage.set(AUTO_SETTING, true);
  return { on: true, message: 'Bookmarked pages are now captured automatically when you visit them.' };
}

export async function turnOff(b: Browser): Promise<SwitchResult> {
  await b.storage.set(AUTO_SETTING, false);
  await b.removeOrigins(ALL_SITES);
  // Some browsers also drop the separately granted access to the server,
  // which lies inside https://*/*. Check, so the page can offer to restore it.
  const s = await b.storage.get<Settings>('settings');
  const lost = s ? !(await b.hasOrigins([originPattern(s.origin)])) : false;
  return lost
    ? { on: false, serverAccessLost: true, message: 'Automatic capture is off. The browser also removed access to your WayMark server: allow it again below.' }
    : { on: false, message: 'Automatic capture is off, and WayMark no longer has access to all sites.' };
}
