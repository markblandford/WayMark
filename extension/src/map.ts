// Maps a browser's native bookmark tree onto WayMark's four neutral roots.
import type { NativeNode, Node, RootName, Roots } from './tree.ts';

// Chromium has no menu root and no separators, so WayMark uses stand-ins
// there; both map back to the real thing (see plan.ts for the other direction).
export const MENU_TITLE = 'Bookmarks Menu';
// Desktop Chromium has no Mobile bookmarks root unless it syncs with a phone;
// WayMark's Mobile bookmarks then live in a stand-in folder with this title.
export const MOBILE_TITLE = 'Mobile bookmarks';
export const SEPARATOR_URL = 'about:blank#waymark-separator';
export const SEPARATOR_TITLE = '────────';

export type Kind = 'chromium' | 'firefox';

// Root folders are recognised by their fixed IDs, which Chromium and Firefox
// have used for years; Chromium's newer folderType is a fallback.
const ROOT_IDS: Record<string, RootName> = {
  // Chromium
  '1': 'toolbar',
  '2': 'other',
  '3': 'mobile',
  // Firefox
  toolbar_____: 'toolbar',
  menu________: 'menu',
  unfiled_____: 'other',
  mobile______: 'mobile',
};
const FOLDER_TYPES: Record<string, RootName> = {
  'bookmarks-bar': 'toolbar',
  other: 'other',
  mobile: 'mobile',
};

export type Mapped = {
  roots: Roots;
  warnings: string[];
  bookmarks: number;
  folders: number;
  kind: Kind;
  /** Chromium: the native ID of the "Bookmarks Menu" stand-in, if present. */
  menuFolderId?: string;
  /** Chromium without a Mobile root: the "Mobile bookmarks" stand-in's ID. */
  mobileFolderId?: string;
  /** The native ID of each root that exists in this browser. */
  rootIds: Partial<Record<RootName, string>>;
};

export function browserKind(tree: NativeNode[]): Kind {
  return tree[0]?.id === 'root________' || tree[0]?.children?.some((c) => c.id === 'menu________') ? 'firefox' : 'chromium';
}

/**
 * tree is what the browser's bookmarks getTree() returns: one invisible root
 * node. menuFolderId is the stand-in folder WayMark created in Chromium, if
 * it remembers one.
 */
export function mapTree(tree: NativeNode[], opts: { menuFolderId?: string; mobileFolderId?: string } = {}): Mapped {
  const roots: Roots = { toolbar: [], menu: [], other: [], mobile: [] };
  const warnings: string[] = [];
  const counts = { bookmarks: 0, folders: 0 };
  const kind = browserKind(tree);
  const rootIds: Partial<Record<RootName, string>> = {};
  let menuFolderId: string | undefined;
  let mobileFolderId: string | undefined;
  const rootName = (top: NativeNode) => ROOT_IDS[top.id] ?? (top.folderType ? FOLDER_TYPES[top.folderType] : undefined);
  const hasMobileRoot = (tree[0]?.children ?? []).some((t) => rootName(t) === 'mobile');
  let leftoverMobile: Node[] = []; // a Mobile stand-in's contents, when the real root exists too

  for (const top of tree[0]?.children ?? []) {
    const name = rootName(top);
    if (!name) {
      warnings.push(`Skipped "${top.title}": not a standard bookmark folder, so it was not synced.`);
      continue;
    }
    rootIds[name] = top.id;
    let children = top.children ?? [];
    if (kind === 'chromium' && name === 'other') {
      const s = findStandIns(children, opts, !hasMobileRoot);
      if (s.menu) {
        menuFolderId = s.menu.id;
        roots.menu = mapChildren(s.menu.children ?? [], counts);
      }
      if (s.mobile) {
        mobileFolderId = s.mobile.id;
        const nodes = mapChildren(s.mobile.children ?? [], counts);
        if (hasMobileRoot) leftoverMobile = nodes; else roots.mobile = nodes;
      }
      children = children.filter((c) => c !== s.menu && c !== s.mobile);
    }
    roots[name] = mapChildren(children, counts);
  }
  if (leftoverMobile.length) roots.mobile = [...roots.mobile, ...leftoverMobile];
  return { roots, warnings, ...counts, kind, rootIds, ...(menuFolderId && { menuFolderId }), ...(mobileFolderId && { mobileFolderId }) };
}

const isFolder = (n: NativeNode | undefined) => n !== undefined && n.url === undefined && n.type !== 'separator';

/** Chromium's stand-ins among Other bookmarks' children: each found by its
 *  remembered ID, or else among the last two children by title, in the order
 *  WayMark creates them ("Bookmarks Menu", then "Mobile bookmarks"). Without
 *  lookForMobile (the browser has a Mobile root), the Mobile stand-in is only
 *  found by its remembered ID: a leftover to move into the real folder. */
export function findStandIns(children: NativeNode[], known: { menuFolderId?: string; mobileFolderId?: string }, lookForMobile = true):
  { menu?: NativeNode; mobile?: NativeNode } {
  const byId = (id?: string) => (id ? children.find((c) => c.id === id && isFolder(c)) : undefined);
  let mobile = byId(known.mobileFolderId);
  const last = children[children.length - 1];
  if (!mobile && lookForMobile && isFolder(last) && last!.title === MOBILE_TITLE) mobile = last;
  let menu = byId(known.menuFolderId);
  if (!menu) {
    const rest = children.filter((c) => c !== mobile);
    const end = rest[rest.length - 1];
    if (isFolder(end) && end!.title === MENU_TITLE) menu = end;
  }
  return { ...(menu && { menu }), ...(mobile && { mobile }) };
}


function mapChildren(nodes: NativeNode[], counts: { bookmarks: number; folders: number }): Node[] {
  return nodes.map((n): Node => {
    // Firefox says what a node is; in Chromium, a node with a URL is a bookmark.
    const kind = n.type ?? (n.url !== undefined ? 'bookmark' : 'folder');
    if (kind === 'separator' || (kind === 'bookmark' && n.url === SEPARATOR_URL)) {
      return { type: 'separator' };
    }
    const added = n.dateAdded !== undefined ? new Date(n.dateAdded).toISOString() : undefined;
    if (kind === 'bookmark') {
      counts.bookmarks++;
      return { type: 'bookmark', title: n.title, url: n.url ?? '', ...(added && { added }) };
    }
    counts.folders++;
    return { type: 'folder', title: n.title, ...(added && { added }), children: mapChildren(n.children ?? [], counts) };
  });
}
