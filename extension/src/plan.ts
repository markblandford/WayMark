// Plans the smallest practical set of native bookmark changes that turn the
// browser's current tree into a target tree. Pure: it only reads the native
// tree and returns operations; apply.ts carries them out.
//
// 1. Match: within each folder, target items claim existing items of the same
//    kind (bookmarks by URL and title, then URL; folders by title). Bookmarks
//    still unmatched are then looked up anywhere in the tree, so a bookmark
//    moved to another folder is moved, not deleted and recreated.
// 2. Place: walk the target tree in order and put each item right after the
//    previously placed one (moving matched items, creating new ones). Items
//    that are leaving a folder don't count as being in the way, so removing
//    or moving out one item never shifts its siblings.
// 3. Remove: whatever was not claimed is removed, after everything has moved
//    out of it.
import { findStandIns, mapTree, MENU_TITLE, MOBILE_TITLE, SEPARATOR_TITLE, SEPARATOR_URL, type Kind } from './map.ts';
import type { NativeNode, Node, RootName, Roots } from './tree.ts';
import { urlKey } from './urlkey.ts';

/** Two spellings of one address (a browser rewrites addresses it stores). */
const sameUrl = (a: string | undefined, b: string | undefined) => a === b || (a !== undefined && b !== undefined && urlKey(a) === urlKey(b));

export type Ref = { id: string } | { ref: number };

export type Op =
  | { op: 'remove'; id: string; tree: boolean }
  | { op: 'update'; id: string; title: string; url?: string }
  | { op: 'move'; id: string; parent: Ref; index: number }
  | { op: 'create'; ref: number; parent: Ref; index: number; title: string; url?: string; separator?: boolean };

export type Plan = { ops: Op[]; menu?: Ref; mobile?: Ref; kind: Kind };

type T = { kind: 'folder' | 'bookmark' | 'separator'; title: string; url?: string; children: T[]; isMenu?: boolean; isMobile?: boolean };
type L = { id: string; kind: 'folder' | 'bookmark' | 'separator'; title: string; url?: string; children: L[] };

const ROOT_ORDER: RootName[] = ['toolbar', 'menu', 'other', 'mobile'];

function toT(nodes: Node[], kind: Kind): T[] {
  return nodes.map((n): T => {
    if (n.type === 'separator') {
      return kind === 'chromium'
        ? { kind: 'bookmark', title: SEPARATOR_TITLE, url: SEPARATOR_URL, children: [] }
        : { kind: 'separator', title: '', children: [] };
    }
    if (n.type === 'bookmark') return { kind: 'bookmark', title: n.title, url: n.url, children: [] };
    return { kind: 'folder', title: n.title, children: toT(n.children, kind) };
  });
}

function toL(nodes: NativeNode[]): L[] {
  return nodes.map((n): L => {
    const kind = n.type ?? (n.url !== undefined ? 'bookmark' : 'folder');
    return { id: n.id, kind, title: n.title, ...(kind === 'bookmark' && { url: n.url }), children: toL(n.children ?? []) };
  });
}

export function plan(native: NativeNode[], target: Roots, opts: { menuFolderId?: string; mobileFolderId?: string } = {}): Plan {
  const mapped = mapTree(native, opts);
  const kind = mapped.kind;
  const tops = native[0]?.children ?? [];

  // Target and local children for each native root folder that exists.
  type Pair = { id: string; t: T[]; l: L[] };
  const pairs: Pair[] = [];
  let menuLocal: L | undefined;
  let mobileLocal: L | undefined;
  const hasMobileRoot = mapped.rootIds.mobile !== undefined;
  for (const name of ROOT_ORDER) {
    const rootId = mapped.rootIds[name];
    // Chromium has no menu root, and desktop Chromium usually no Mobile root:
    // their bookmarks go into stand-ins at the end of Other bookmarks.
    if (!rootId) continue;
    const nativeRoot = tops.find((t) => t.id === rootId)!;
    let t = toT(target[name], kind);
    let l = toL(nativeRoot.children ?? []);
    if (kind === 'chromium' && name === 'other') {
      const s = findStandIns(nativeRoot.children ?? [], opts, !hasMobileRoot);
      menuLocal = s.menu ? l.find((x) => x.id === s.menu!.id) : undefined;
      // With a real Mobile root, a leftover stand-in is an ordinary folder to
      // remove: its bookmarks are matched into the real root first.
      mobileLocal = s.mobile && !hasMobileRoot ? l.find((x) => x.id === s.mobile!.id) : undefined;
      if (target.menu.length) t = [...t, { kind: 'folder', title: MENU_TITLE, children: toT(target.menu, kind), isMenu: true }];
      if (!hasMobileRoot && target.mobile.length) t = [...t, { kind: 'folder', title: MOBILE_TITLE, children: toT(target.mobile, kind), isMobile: true }];
    }
    pairs.push({ id: rootId, t, l });
  }

  // 1. Match.
  const assigned = new Map<T, L>();
  const claimed = new Set<string>();
  const claim = (t: T, l: L) => { assigned.set(t, l); claimed.add(l.id); };

  function pickInFolder(t: T, ls: L[]): L | undefined {
    const free = ls.filter((l) => !claimed.has(l.id) && l.kind === t.kind);
    if (t.isMenu) return menuLocal && !claimed.has(menuLocal.id) ? menuLocal : undefined;
    if (t.isMobile) return mobileLocal && !claimed.has(mobileLocal.id) ? mobileLocal : undefined;
    if (t.kind === 'bookmark') return free.find((l) => sameUrl(l.url, t.url) && l.title === t.title) ?? free.find((l) => sameUrl(l.url, t.url));
    if (t.kind === 'folder') return free.find((l) => l !== menuLocal && l !== mobileLocal && l.title === t.title);
    return free[0]; // separator
  }
  function matchFolder(ts: T[], ls: L[]) {
    for (const t of ts) {
      const l = pickInFolder(t, ls);
      if (!l) continue;
      claim(t, l);
      if (t.kind === 'folder') matchFolder(t.children, l.children);
    }
  }
  for (const p of pairs) matchFolder(p.t, p.l);

  // Bookmarks still unmatched: look anywhere in the tree (a move between folders).
  const pool: L[] = [];
  const collect = (ls: L[]) => ls.forEach((l) => { if (l.kind === 'bookmark' && !claimed.has(l.id)) pool.push(l); collect(l.children); });
  pairs.forEach((p) => collect(p.l));
  const walkT = (ts: T[], fn: (t: T) => void) => ts.forEach((t) => { fn(t); walkT(t.children, fn); });
  for (const p of pairs) {
    walkT(p.t, (t) => {
      if (t.kind !== 'bookmark' || assigned.has(t)) return;
      const free = pool.filter((l) => !claimed.has(l.id));
      const l = free.find((x) => sameUrl(x.url, t.url) && x.title === t.title) ?? free.find((x) => sameUrl(x.url, t.url));
      if (l) claim(t, l);
    });
  }

  // 2. Place, simulating each folder's child list.
  const ops: Op[] = [];
  const kids = new Map<string, string[]>(); // folder key -> child keys
  const parentOf = new Map<string, string>(); // child key -> folder key
  const key = (r: Ref) => ('id' in r ? r.id : `ref:${r.ref}`);
  const index = (folder: string, ls: L[]) => {
    kids.set(folder, ls.map((l) => l.id));
    for (const l of ls) { parentOf.set(l.id, folder); index(l.id, l.children); }
  };
  pairs.forEach((p) => index(p.id, p.l));

  // Every new item gets its ref up front, so we know each existing item's
  // destination folder before placing anything.
  let nextRef = 1;
  const refOf = new Map<T, number>();
  const destOf = new Map<string, string>(); // local id -> destination folder key
  const prepare = (folderKey: string, ts: T[]) => ts.forEach((t) => {
    const l = assigned.get(t);
    let k: string;
    if (l) { destOf.set(l.id, folderKey); k = l.id; } else { const r = nextRef++; refOf.set(t, r); k = `ref:${r}`; }
    if (t.kind === 'folder') prepare(k, t.children);
  });
  pairs.forEach((p) => prepare(p.id, p.t));

  let menu: Ref | undefined;
  let mobile: Ref | undefined;
  const titleOf = (t: T) => (t.isMenu ? MENU_TITLE : t.isMobile ? MOBILE_TITLE : t.title);
  function place(parent: Ref, ts: T[]) {
    const pk = key(parent);
    const list = kids.get(pk)!;
    let last: string | undefined; // the previously placed item in this folder
    // Where the next item belongs: right after the previously placed one.
    const insertAt = () => (last === undefined ? 0 : list.indexOf(last) + 1);
    for (const t of ts) {
      const l = assigned.get(t);
      if (l) {
        const from = parentOf.get(l.id)!;
        let inPlace = false;
        if (from === pk) {
          // Already in place if everything between the previously placed item
          // and this one is leaving the folder (moved elsewhere or removed).
          const s = insertAt();
          const e = list.indexOf(l.id);
          inPlace = e >= s && list.slice(s, e).every((k) => destOf.get(k) !== pk);
        }
        if (!inPlace) {
          // The index is interpreted before removal, as the browsers do.
          const at = insertAt();
          ops.push({ op: 'move', id: l.id, parent, index: at });
          const old = kids.get(from)!;
          const oldIndex = old.indexOf(l.id);
          old.splice(oldIndex, 1);
          list.splice(from === pk && oldIndex < at ? at - 1 : at, 0, l.id);
          parentOf.set(l.id, pk);
        }
        last = l.id;
        const wantTitle = titleOf(t);
        // The browser's own spelling of the same address is no change
        // (it would store the same rewrite again: specs/bookmark-sync).
        if (t.kind === 'bookmark' && (l.title !== t.title || !sameUrl(l.url, t.url))) {
          ops.push({ op: 'update', id: l.id, title: t.title, url: t.url });
        } else if (t.kind === 'folder' && l.title !== wantTitle) {
          ops.push({ op: 'update', id: l.id, title: wantTitle });
        }
        if (t.isMenu) menu = { id: l.id };
        if (t.isMobile) mobile = { id: l.id };
        if (t.kind === 'folder') place({ id: l.id }, t.children);
      } else {
        const ref = refOf.get(t)!;
        const at = insertAt();
        ops.push({
          op: 'create', ref, parent, index: at, title: titleOf(t),
          ...(t.kind === 'bookmark' && { url: t.url }),
          ...(t.kind === 'separator' && { separator: true }),
        });
        const k = `ref:${ref}`;
        list.splice(at, 0, k);
        parentOf.set(k, pk);
        last = k;
        if (t.kind === 'folder') {
          kids.set(k, []);
          if (t.isMenu) menu = { ref };
          if (t.isMobile) mobile = { ref };
          place({ ref }, t.children);
        }
      }
    }
  }
  pairs.forEach((p) => place({ id: p.id }, p.t));

  // 3. Remove what was not claimed: the top-most unclaimed item of each branch.
  const remove = (ls: L[]) => ls.forEach((l) => {
    if (!claimed.has(l.id)) ops.push({ op: 'remove', id: l.id, tree: l.kind === 'folder' });
    else remove(l.children);
  });
  pairs.forEach((p) => remove(p.l));

  return { ops, kind, ...(menu && { menu }), ...(mobile && { mobile }) };
}
