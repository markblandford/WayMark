// Background script (a service worker in Chromium, an event page in Firefox).
import { chromeBrowser } from './browser.ts';
import { wireAutoCapture } from './autocapture.ts';
import { runCapture } from './capture-actions.ts';
import { clearOldDrafts } from './notes.ts';
import { wireOmnibox } from './omnibox.ts';
import { wire } from './triggers.ts';

const b = chromeBrowser();
const { sync } = wire(b);
void clearOldDrafts(b); // the popup no longer edits notes (docs/extension.md)
wireAutoCapture(b); // does nothing unless the option is on (docs/capture.md)
// The address-bar handler is also kept on globalThis, which only the
// extension's own pages and worker can reach, so the Playwright check can
// drive it (no test can type into a real address bar).
(globalThis as { waymarkOmnibox?: unknown }).waymarkOmnibox = wireOmnibox(b);
// Likewise the popup's capture action, which needs a toolbar click to test.
(globalThis as { waymarkCapture?: unknown }).waymarkCapture = (tabId: number, save: boolean) =>
  runCapture(b, () => sync('sync-now'), tabId, save);
