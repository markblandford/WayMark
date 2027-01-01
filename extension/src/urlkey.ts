import type { Node, Roots } from './tree.ts';

// Comparing bookmark addresses (specs/bookmark-sync). Browsers rewrite an
// address when they store it: Chromium lowercases the host, adds "/" to a bare
// domain, drops default ports, percent-encodes spaces, converts non-ASCII
// hosts to punycode, trims spaces, and stores about:x as chrome://x/. The key
// is that stored form, so two spellings of one address compare equal.

/** The form a browser stores an address in, for comparing addresses. */
export function urlKey(url: string): string {
  let u = url.trim();
  // about:blank and about:srcdoc are real pages in every browser and are kept
  // (WayMark's Chromium separator stand-in is about:blank#waymark-separator,
  // and survives Chromium unchanged); other about: pages become chrome://.
  if (/^about:/i.test(u) && !/^about:(blank|srcdoc)([?#]|$)/i.test(u)) u = 'chrome://' + u.slice('about:'.length);
  try {
    const parsed = new URL(u);
    // Chromium treats chrome:// as a standard scheme and adds "/" to an empty
    // path; the WHATWG parser doesn't, for schemes it doesn't know.
    if (parsed.protocol === 'chrome:' && parsed.host !== '' && parsed.pathname === '') return parsed.href + '/';
    return parsed.href;
  } catch {
    return u; // not an address a browser parses: compare as written
  }
}


const mapBookmarks = (nodes: Node[], f: (url: string) => string): Node[] =>
  nodes.map((n) =>
    n.type === 'bookmark' ? { ...n, url: f(n.url) }
      : n.type === 'folder' ? { ...n, children: mapBookmarks(n.children, f) }
      : n);

const eachUrl = (nodes: Node[], f: (url: string) => void) =>
  nodes.forEach((n) => { if (n.type === 'bookmark') f(n.url); else if (n.type === 'folder') eachUrl(n.children, f); });

/** WayMark's spellings of the addresses a browser would store differently:
 *  key -> spelling. Kept in the sync state (State.urlForms), so the browser's
 *  rewrites can be turned back into WayMark's spellings. */
export function urlForms(roots: Roots): Record<string, string> {
  const forms: Record<string, string> = {};
  for (const root of [roots.toolbar, roots.menu, roots.other, roots.mobile]) {
    eachUrl(root, (u) => { const k = urlKey(u); if (k !== u) forms[k] = u; });
  }
  return forms;
}

/** The browser's tree with its rewrites of WayMark's addresses turned back
 *  into WayMark's spellings. An address with another key (one the user
 *  changed) is left as the browser has it. */
export function restoreUrlForms(roots: Roots, forms: Record<string, string> | undefined): Roots {
  if (!forms || Object.keys(forms).length === 0) return roots;
  const f = (u: string) => forms[urlKey(u)] ?? u;
  return { toolbar: mapBookmarks(roots.toolbar, f), menu: mapBookmarks(roots.menu, f), other: mapBookmarks(roots.other, f), mobile: mapBookmarks(roots.mobile, f) };
}
