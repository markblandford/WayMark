// Builds a FakeBookmarks store holding a given neutral tree, by direct calls
// (not through the planner), for setting up planner and sync tests.
import { MENU_TITLE, MOBILE_TITLE, SEPARATOR_TITLE, SEPARATOR_URL } from '../src/map.ts';
import type { Node, Roots } from '../src/tree.ts';
import { FakeBookmarks, type Layout } from './fake-bookmarks.ts';

const ROOTS: Record<Layout, Partial<Record<keyof Roots, string>>> = {
  chromium: { toolbar: '1', other: '2', mobile: '3' },
  firefox: { toolbar: 'toolbar_____', menu: 'menu________', other: 'unfiled_____', mobile: 'mobile______' },
};

async function add(b: FakeBookmarks, parentId: string, nodes: Node[]) {
  for (const n of nodes) {
    if (n.type === 'separator') {
      if (b.layout === 'firefox') await b.create({ parentId, type: 'separator' });
      else await b.create({ parentId, title: SEPARATOR_TITLE, url: SEPARATOR_URL });
    } else if (n.type === 'bookmark') {
      await b.create({ parentId, title: n.title, url: n.url });
    } else {
      const f = await b.create({ parentId, title: n.title });
      await add(b, f.id, n.children);
    }
  }
}

/** A store holding roots, as WayMark would have laid them out: in Chromium,
 *  the menu (and, without a Mobile root, Mobile bookmarks) in stand-ins at
 *  the end of Other bookmarks. */
export async function seed(layout: Layout, roots: Roots, opts: { mobileRoot?: boolean } = {}):
  Promise<{ b: FakeBookmarks; menuFolderId?: string; mobileFolderId?: string }> {
  const b = new FakeBookmarks(layout, { ...(opts.mobileRoot && { mobileRoot: true }) });
  const mobileRoot = layout === 'firefox' || opts.mobileRoot;
  for (const name of ['toolbar', 'menu', 'other', 'mobile'] as const) {
    const id = ROOTS[layout][name];
    if (id && (name !== 'mobile' || mobileRoot)) await add(b, id, roots[name]);
  }
  let menuFolderId: string | undefined;
  let mobileFolderId: string | undefined;
  if (layout === 'chromium' && roots.menu.length) {
    const f = await b.create({ parentId: '2', title: MENU_TITLE });
    menuFolderId = f.id;
    await add(b, f.id, roots.menu);
  }
  if (layout === 'chromium' && !mobileRoot && roots.mobile.length) {
    const f = await b.create({ parentId: '2', title: MOBILE_TITLE });
    mobileFolderId = f.id;
    await add(b, f.id, roots.mobile);
  }
  b.calls = [];
  return { b, ...(menuFolderId && { menuFolderId }), ...(mobileFolderId && { mobileFolderId }) };
}

export const empty = (): Roots => ({ toolbar: [], menu: [], other: [], mobile: [] });
export const bm = (title: string, url = `https://${title.toLowerCase().replace(/\W+/g, '')}.example/`): Node => ({ type: 'bookmark', title, url });
export const folder = (title: string, children: Node[]): Node => ({ type: 'folder', title, children });
export const sep = (): Node => ({ type: 'separator' });
