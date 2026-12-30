// Background script (a service worker in Chromium, an event page in Firefox).
import { chromeBrowser } from './browser.ts';
import { wireOmnibox } from './omnibox.ts';
import { wire } from './triggers.ts';

const b = chromeBrowser();
wire(b);
// The address-bar handler is also kept on globalThis, which only the
// extension's own pages and worker can reach, so the Playwright check can
// drive it (no test can type into a real address bar).
(globalThis as { waymarkOmnibox?: unknown }).waymarkOmnibox = wireOmnibox(b);
