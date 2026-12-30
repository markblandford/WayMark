// The "wm" address-bar keyword: suggestions from WayMark's search as the user
// types, and what Enter opens. Browser-free (timers, search and effects are
// injected), so every path is tested with node:test.
//
// It never blocks typing (the default line is set at once; the request waits
// for a pause and has a short timeout), never shows answers for old text,
// and never touches sync state or the badge.
import { makeClient, type Hit, type Result } from './api.ts';
import type { Browser, Disposition, Suggestion } from './browser.ts';
import type { Settings } from './settings.ts';

export const DEBOUNCE_MS = 150;
export const TIMEOUT_MS = 2_000;
export const LIMIT = 6;

/** Runs fn after ms; returns a function that cancels it. */
export type Schedule = (fn: () => void, ms: number) => () => void;

export type OmniboxDeps = {
  settings(): Promise<Settings | undefined>;
  /** The stored sync status (read only), to skip a request bound to fail. */
  syncStatus(): Promise<string | undefined>;
  search(s: Settings, q: string, signal: AbortSignal): Promise<Result<Hit[]>>;
  markup: boolean;
  setDefault(description: string): void;
  open(url: string, disposition: Disposition): void;
  openOptions(): void;
  schedule: Schedule;
};

/** What Enter on the typed text does right now. */
type EnterAction = 'search' | 'options';

const LINES = {
  empty: 'Search your WayMark pages',
  searching: (q: string) => `Searching WayMark for “${q}”…`,
  results: (q: string) => `Search WayMark for “${q}”`,
  none: (q: string) => `No WayMark pages match “${q}” – press Enter to search in WayMark`,
  notSetUp: 'WayMark isn’t set up – press Enter to open its options',
  keyRejected: 'WayMark didn’t accept this browser’s device key – press Enter to open options',
  unreachable: 'WayMark couldn’t be reached – press Enter to search in WayMark',
};

export function escapeXml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&apos;' })[c]!);
}

/** Lower case without accents, as the server's search folds words. */
export function fold(s: string): string {
  return s.toLowerCase().normalize('NFD').replace(/\p{M}/gu, '');
}

/** The folded words a query searches for (not excluded terms or OR). */
export function queryWords(q: string): string[] {
  const out: string[] = [];
  for (const t of q.match(/-?"[^"]*"?|\S+/g) ?? []) {
    if (t.startsWith('-') || t === 'OR') continue;
    for (const w of t.match(/[\p{L}\p{N}]+/gu) ?? []) out.push(fold(w));
  }
  return out;
}

/** The address as shown: without http(s)://. */
export function displayUrl(url: string): string {
  return url.replace(/^https?:\/\//, '');
}

/** Escaped XML with each word that starts with a query word in <match>. */
export function highlightXml(text: string, words: string[]): string {
  return (text.match(/[\p{L}\p{N}]+|[^\p{L}\p{N}]+/gu) ?? [])
    .map((chunk) => {
      const isWord = /^[\p{L}\p{N}]/u.test(chunk);
      const f = fold(chunk);
      return isWord && words.some((w) => f.startsWith(w)) ? `<match>${escapeXml(chunk)}</match>` : escapeXml(chunk);
    })
    .join('');
}

export function describeHit(h: Hit, q: string, markup: boolean): string {
  const title = h.title || displayUrl(h.url);
  if (!markup) return `${title} – ${displayUrl(h.url)}`;
  return `${highlightXml(title, queryWords(q))} <dim>–</dim> <url>${escapeXml(displayUrl(h.url))}</url>`;
}

export function pagesUrl(origin: string, q: string): string {
  return q ? `${origin}/pages?q=${encodeURIComponent(q)}` : `${origin}/pages`;
}

export function makeOmnibox(d: OmniboxDeps) {
  let seq = 0; // bumped for every new text: answers for older text are dropped
  let cancelTimer: (() => void) | undefined;
  let controller: AbortController | undefined;
  let offered = new Set<string>(); // URLs suggested for the current text
  let action: EnterAction = 'search';
  let current = ''; // the default line, as shown

  const line = (s: string) => {
    current = d.markup ? escapeXml(s) : s;
    d.setDefault(current);
  };

  function stop() {
    cancelTimer?.();
    cancelTimer = undefined;
    controller?.abort();
    controller = undefined;
  }

  async function run(q: string, my: number, suggest: (s: Suggestion[]) => void) {
    const s = await d.settings();
    if (my !== seq) return;
    if (!s) {
      action = 'options';
      line(LINES.notSetUp);
      suggest([]);
      return;
    }
    if ((await d.syncStatus()) === 'key-rejected') {
      if (my !== seq) return;
      action = 'options';
      line(LINES.keyRejected);
      suggest([]);
      return;
    }
    controller = new AbortController();
    const r = await d.search(s, q, controller.signal);
    if (my !== seq) return; // the text changed meanwhile
    switch (r.kind) {
      case 'ok': {
        const hits = r.value.slice(0, LIMIT);
        offered = new Set(hits.map((h) => h.url));
        line(hits.length ? LINES.results(q) : LINES.none(q));
        suggest(hits.map((h) => ({ content: h.url, description: describeHit(h, q, d.markup) })));
        return;
      }
      case 'unauthorized':
        action = 'options';
        line(LINES.keyRejected);
        suggest([]);
        return;
      default:
        line(LINES.unreachable);
        suggest([]);
    }
  }

  return {
    /** The default line currently shown (browsers can't read it back). */
    get line(): string {
      return current;
    },

    /** The text after "wm " changed. Returns at once; suggestions come later. */
    changed(text: string, suggest: (s: Suggestion[]) => void): void {
      const q = text.trim();
      const my = ++seq;
      stop();
      offered = new Set();
      action = 'search';
      if (!q) {
        line(LINES.empty);
        suggest([]);
        return;
      }
      line(LINES.searching(q));
      cancelTimer = d.schedule(() => {
        cancelTimer = undefined;
        void run(q, my, suggest);
      }, DEBOUNCE_MS);
    },

    /** Enter: text is a suggestion's content (a URL we offered) or the typed text. */
    async entered(text: string, disposition: Disposition): Promise<void> {
      stop();
      seq++;
      if (offered.has(text)) {
        d.open(text, disposition);
        return;
      }
      const s = await d.settings();
      if (!s || action === 'options') {
        d.openOptions();
        return;
      }
      d.open(pagesUrl(s.origin, text.trim()), disposition);
    },
  };
}

/** Connects the omnibox to the browser. Returns the handler (for the e2e hook). */
export function wireOmnibox(b: Browser, schedule: Schedule = defaultSchedule) {
  const omnibox = makeOmnibox({
    settings: () => b.storage.get<Settings>('settings'),
    syncStatus: async () => (await b.storage.get<{ status?: string }>('state'))?.status,
    search: (s, q, signal) => makeClient({ origin: s.origin, key: s.key, fetch: b.fetch }).search(q, LIMIT, signal, TIMEOUT_MS),
    markup: b.omnibox.markup,
    setDefault: (desc) => b.omnibox.setDefault(desc),
    open: (url, disposition) => b.openTab(url, disposition),
    openOptions: () => b.openOptions(),
    schedule,
  });
  b.omnibox.onInputChanged((text, suggest) => omnibox.changed(text, suggest));
  b.omnibox.onInputEntered((text, disposition) => void omnibox.entered(text, disposition));
  return omnibox;
}

const defaultSchedule: Schedule = (fn, ms) => {
  const t = setTimeout(fn, ms);
  return () => clearTimeout(t);
};
