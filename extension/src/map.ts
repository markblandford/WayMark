// Maps a browser's native bookmark tree onto WayMark's four neutral roots.
import type { NativeNode, Node, RootName, Roots } from './tree.ts';

// Chromium has no menu root and no separators, so WayMark uses stand-ins
// there; both map back to the real thing (see plan.ts for the other direction).
export const MENU_TITLE = 'Bookmarks Menu';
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
export function mapTree(tree: NativeNode[], opts: { menuFolderId?: string } = {}): Mapped {
  const roots: Roots = { toolbar: [], menu: [], other: [], mobile: [] };
  const warnings: string[] = [];
  const counts = { bookmarks: 0, folders: 0 };
  const kind = browserKind(tree);
  const rootIds: Partial<Record<RootName, string>> = {};
  let menuFolderId: string | undefined;

  for (const top of tree[0]?.children ?? []) {
    const name = ROOT_IDS[top.id] ?? (top.folderType ? FOLDER_TYPES[top.folderType] : undefined);
    if (!name) {
      warnings.push(`Skipped "${top.title}": not a standard bookmark folder, so it was not synced.`);
      continue;
    }
    rootIds[name] = top.id;
    let children = top.children ?? [];
    if (kind === 'chromium' && name === 'other') {
      const menu = findMenuFolder(children, opts.menuFolderId);
      if (menu) {
        menuFolderId = menu.id;
        children = children.filter((c) => c !== menu);
        roots.menu = mapChildren(menu.children ?? [], counts);
      }
    }
    roots[name] = mapChildren(children, counts);
  }
  return { roots, warnings, ...counts, kind, rootIds, ...(menuFolderId && { menuFolderId }) };
}

/** The stand-in is the folder WayMark created (by ID), or else the last
 *  child of Other bookmarks if it is a folder with exactly that title. */
export function findMenuFolder(children: NativeNode[], knownId?: string): NativeNode | undefined {
  const byId = knownId ? children.find((c) => c.id === knownId && c.url === undefined) : undefined;
  if (byId) return byId;
  const last = children[children.length - 1];
  return last && last.url === undefined && last.type !== 'separator' && last.title === MENU_TITLE ? last : undefined;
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
