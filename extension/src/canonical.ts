// The comparable form of a tree. Two trees are "the same" for sync when their
// canonical forms are equal: same roots, order, types, titles and URLs.
// Added dates are left out because an extension cannot set them: a bookmark
// WayMark creates always gets the current time.
import type { Node, Roots } from './tree.ts';

type Canon = { t: 'f'; n: string; c: Canon[] } | { t: 'b'; n: string; u: string } | { t: 's' };

function canonNodes(nodes: Node[]): Canon[] {
  return nodes.map((n): Canon => {
    switch (n.type) {
      case 'folder':
        return { t: 'f', n: n.title, c: canonNodes(n.children) };
      case 'bookmark':
        return { t: 'b', n: n.title, u: n.url };
      default:
        return { t: 's' };
    }
  });
}

/** A stable string: object keys are always built in the same order. */
export function canonical(r: Roots): string {
  return JSON.stringify([canonNodes(r.toolbar), canonNodes(r.menu), canonNodes(r.other), canonNodes(r.mobile)]);
}

/** SHA-256 of the canonical form, as hex. crypto.subtle exists in browsers
 *  (including extension service workers) and in Node. */
export async function treeHash(r: Roots): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(canonical(r)));
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join('');
}
