// The comparable form of a tree. Two trees are "the same" for sync when their
// canonical forms are equal: same roots, order, types, titles and URLs.
// Added dates are left out because an extension cannot set them: a bookmark
// WayMark creates always gets the current time.
import type { Node, Roots } from './tree.ts';
import { urlKey } from './urlkey.ts';

type Canon = { t: 'f'; n: string; c: Canon[] } | { t: 'b'; n: string; u: string } | { t: 's' };

function canonNodes(nodes: Node[], url: (u: string) => string = (u) => u): Canon[] {
  return nodes.map((n): Canon => {
    switch (n.type) {
      case 'folder':
        return { t: 'f', n: n.title, c: canonNodes(n.children, url) };
      case 'bookmark':
        return { t: 'b', n: n.title, u: url(n.url) };
      default:
        return { t: 's' };
    }
  });
}

/** A stable string: object keys are always built in the same order. */
export function canonical(r: Roots): string {
  return JSON.stringify([canonNodes(r.toolbar), canonNodes(r.menu), canonNodes(r.other), canonNodes(r.mobile)]);
}

/** The canonical form with every address replaced by its key: equal when the
 *  trees differ only in how a browser spelled addresses. */
export function canonicalKeyed(r: Roots): string {
  return JSON.stringify([canonNodes(r.toolbar, urlKey), canonNodes(r.menu, urlKey), canonNodes(r.other, urlKey), canonNodes(r.mobile, urlKey)]);
}

/** The first node (in tree order) where two trees differ, allowing for
 *  rewritten addresses: its folder path and title, for messages. */
export function firstDifference(a: Roots, b: Roots): { path: string; title: string } | undefined {
  const labels = { toolbar: 'Toolbar', menu: 'Menu', other: 'Other bookmarks', mobile: 'Mobile bookmarks' } as const;
  const walk = (x: Node[], y: Node[], path: string): { path: string; title: string } | undefined => {
    for (let i = 0; i < Math.max(x.length, y.length); i++) {
      const p = x[i], q = y[i];
      const node = p ?? q!;
      const title = node.type === 'separator' ? '(separator)' : node.title;
      if (!p || !q || p.type !== q.type) return { path, title };
      if (p.type === 'bookmark' && q.type === 'bookmark' && (p.title !== q.title || urlKey(p.url) !== urlKey(q.url))) return { path, title: q.title };
      if (p.type === 'folder' && q.type === 'folder') {
        if (p.title !== q.title) return { path, title: q.title };
        const d = walk(p.children, q.children, `${path} › ${q.title}`);
        if (d) return d;
      }
    }
    return undefined;
  };
  for (const root of ['toolbar', 'menu', 'other', 'mobile'] as const) {
    const d = walk(a[root], b[root], labels[root]);
    if (d) return d;
  }
  return undefined;
}

/** SHA-256 of the canonical form, as hex. crypto.subtle exists in browsers
 *  (including extension service workers) and in Node. */
export async function treeHash(r: Roots): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(canonical(r)));
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join('');
}
