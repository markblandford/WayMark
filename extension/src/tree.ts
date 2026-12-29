// WayMark's browser-neutral tree format, as defined by the server's sync API
// (docs/sync-api.md). Only types: this file produces no JavaScript.

export type Folder = { type: 'folder'; title: string; added?: string; children: Node[] };
export type Bookmark = { type: 'bookmark'; title: string; url: string; added?: string };
export type Separator = { type: 'separator' };
export type Node = Folder | Bookmark | Separator;

export type RootName = 'toolbar' | 'menu' | 'other' | 'mobile';
export type Roots = Record<RootName, Node[]>;

/** The parts of the browser's BookmarkTreeNode type that the mapping reads. */
export type NativeNode = {
  id: string;
  title: string;
  url?: string;
  dateAdded?: number; // milliseconds since the epoch
  children?: NativeNode[];
  type?: 'bookmark' | 'folder' | 'separator'; // Firefox only
  folderType?: string; // newer Chromium only, e.g. "bookmarks-bar"
};
