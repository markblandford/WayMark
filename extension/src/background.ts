// Background script (a service worker in Chromium, an event page in Firefox).
import { chromeBrowser } from './browser.ts';
import { wire } from './triggers.ts';

wire(chromeBrowser());
