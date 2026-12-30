// The popup's Save page / Update page, run in the background so the work
// continues after the popup closes.
import { makeClient, type Client } from './api.ts';
import type { Browser, TabInfo } from './browser.ts';
import { capturePage, type CaptureDeps } from './capture.ts';
import type { Settings } from './settings.ts';

/** What the popup's "This page" section shows for the current tab. The
 *  section is always there (so the popup's size never changes after it
 *  opens); only its button's label and state change. */
export type PopupCapture =
  | { state: 'ready'; label: 'Save page' | 'Update page'; save: boolean }
  | { state: 'waiting' } // still loading: checked again when it finishes
  | { state: 'unavailable'; note: string };

export const CHECKING = 'Checking this page…';
export const NOT_CAPTURABLE = 'Pages like this can’t be captured.';

export function isWebPage(url: string | undefined): url is string {
  return !!url && /^https?:\/\//i.test(url);
}

export function popupCapture(tab: TabInfo | undefined, bookmarked: boolean): PopupCapture {
  if (tab?.loading && !isWebPage(tab.url)) return { state: 'waiting' };
  if (!tab || !isWebPage(tab.url)) return { state: 'unavailable', note: NOT_CAPTURABLE };
  return bookmarked ? { state: 'ready', label: 'Update page', save: false } : { state: 'ready', label: 'Save page', save: true };
}

export type CaptureReply =
  | { kind: 'ok'; link: string; saved: boolean }
  | { kind: 'failed'; message: string; savedOnly?: boolean };

/** The browser and API parts of a capture. */
export function captureDeps(b: Browser, c: Client): CaptureDeps {
  return {
    screenshot: (w) => b.captureVisibleTab(w),
    encode: (url, width, type, quality) => b.encodeImage(url, width, type, quality),
    extract: (tabId) => b.extractPage(tabId),
    upload: (u) => c.capture(u),
  };
}

/**
 * Save page (save: the address goes to the WayMark Inbox first, then a sync
 * brings the bookmark to this browser) or Update page. Nothing is half-saved:
 * no capture is sent unless the page exists on the server.
 */
export async function runCapture(b: Browser, syncNow: () => Promise<void>, tabId: number, save: boolean): Promise<CaptureReply> {
  const s = await b.storage.get<Settings>('settings');
  if (!s) return { kind: 'failed', message: 'Set up WayMark in the options first.' };
  const tab = await b.getTab(tabId);
  if (!tab || !isWebPage(tab.url)) return { kind: 'failed', message: 'This isn’t a web page.' };
  const c = makeClient({ origin: s.origin, key: s.key, fetch: b.fetch });

  if (save) {
    const r = await c.inbox(tab.url, tab.title);
    if (r.kind !== 'ok') {
      const why = r.kind === 'unauthorized' ? 'the device key wasn’t accepted' : r.kind === 'rejected' || r.kind === 'unreachable' ? r.message : 'unexpected answer';
      return { kind: 'failed', message: `Not saved: ${why}` };
    }
    void syncNow(); // the new Inbox bookmark comes down to this browser
  }
  const deps = captureDeps(b, c);
  const target = { id: tab.id, windowId: tab.windowId, url: tab.url, title: tab.title };
  let out = await capturePage(deps, target, 'click');
  if (out.kind === 'failed' && out.noPage && !save) {
    // Bookmarked here, but not on the server yet (bookmark changes are sent
    // about 30 seconds after the last edit): send them now and try once more.
    await syncNow();
    out = await capturePage(deps, target, 'click');
  }
  if (out.kind === 'failed') {
    return save
      ? { kind: 'failed', message: `Saved to the WayMark Inbox, but the capture failed: try Update page. (${out.message})`, savedOnly: true }
      : { kind: 'failed', message: `Couldn’t capture: ${out.message}` };
  }
  return { kind: 'ok', link: `${s.origin}/pages/${out.pageId}`, saved: save };
}
