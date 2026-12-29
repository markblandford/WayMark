// Maps a browser's native bookmark tree onto WayMark's four neutral roots.
import type { NativeNode, Node, RootName, Roots } from './tree.ts';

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

export type Mapped = { roots: Roots; warnings: string[]; bookmarks: number; folders: number };

/** tree is what the browser's bookmarks getTree() returns: one invisible root node. */
export function mapTree(tree: NativeNode[]): Mapped {
  const roots: Roots = { toolbar: [], menu: [], other: [], mobile: [] };
  const warnings: string[] = [];
  const counts = { bookmarks: 0, folders: 0 };

  for (const top of tree[0]?.children ?? []) {
    const name = ROOT_IDS[top.id] ?? (top.folderType ? FOLDER_TYPES[top.folderType] : undefined);
    if (!name) {
      warnings.push(`Skipped "${top.title}": not a standard bookmark folder, so it was not backed up.`);
      continue;
    }
    roots[name] = mapChildren(top.children ?? [], counts);
  }
  return { roots, warnings, ...counts };
}

function mapChildren(nodes: NativeNode[], counts: { bookmarks: number; folders: number }): Node[] {
  return nodes.map((n): Node => {
    // Firefox says what a node is; in Chromium, a node with a URL is a bookmark.
    const kind = n.type ?? (n.url !== undefined ? 'bookmark' : 'folder');
    if (kind === 'separator') {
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
