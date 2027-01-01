// An in-memory bookmark store that behaves like the browsers' bookmarks API,
// including its index rules, so the planner and executor can be tested
// without a browser.
//
// Index rule (Chromium and Firefox): when moving within the same parent, the
// target index is interpreted against the list *before* the item is removed.
import type { NativeNode } from '../src/tree.ts';
import { urlKey } from '../src/urlkey.ts';

type Item = { id: string; title: string; url?: string; type?: 'bookmark' | 'folder' | 'separator'; dateAdded: number; children?: Item[] };

export type Layout = 'chromium' | 'firefox';

export class FakeBookmarks {
  private root: Item;
  private byId = new Map<string, Item>();
  private parentOf = new Map<string, Item>();
  private next = 100;
  private clock = 1_700_000_000_000;
  readonly layout: Layout;
  calls: string[] = []; // a log of write calls, for minimality checks

  /** Chromium rewrites addresses when it stores them (measured; see
   *  test/urlkey.test.ts), so its fake does too, unless a test asks not to. */
  private readonly rewrite: (u: string) => string;

  /** Desktop Chromium has no Mobile bookmarks root unless Chrome syncs with a
   *  phone (measured), so the Chromium fake has none unless a test asks. */
  constructor(layout: Layout, opts: { rewriteUrls?: boolean; mobileRoot?: boolean } = {}) {
    this.layout = layout;
    this.rewrite = (opts.rewriteUrls ?? layout === 'chromium') ? urlKey : (u) => u;
    const ff = layout === 'firefox';
    const folder = (id: string, title: string): Item => ({ id, title, dateAdded: this.clock, children: [], ...(ff && { type: 'folder' as const }) });
    this.root = folder(ff ? 'root________' : '0', '');
    const roots = ff
      ? [folder('menu________', 'Bookmarks Menu'), folder('toolbar_____', 'Bookmarks Toolbar'), folder('unfiled_____', 'Other Bookmarks'), folder('mobile______', 'Mobile Bookmarks')]
      : [folder('1', 'Bookmarks bar'), folder('2', 'Other bookmarks'), ...(opts.mobileRoot ? [folder('3', 'Mobile bookmarks')] : [])];
    this.index(this.root);
    for (const r of roots) this.attach(r, this.root, this.root.children!.length);
  }

  private index(it: Item) { this.byId.set(it.id, it); }
  private attach(it: Item, parent: Item, at: number) {
    parent.children!.splice(at, 0, it);
    this.parentOf.set(it.id, parent);
    this.index(it);
  }
  private get(id: string): Item {
    const it = this.byId.get(id);
    if (!it) throw new Error(`no bookmark ${id}`);
    return it;
  }
  private isRoot(id: string) { return id === this.root.id || this.parentOf.get(id) === this.root; }

  async getTree(): Promise<NativeNode[]> {
    const copy = (it: Item): NativeNode => ({
      id: it.id, title: it.title, dateAdded: it.dateAdded,
      ...(it.url !== undefined && { url: it.url }),
      ...(it.type && { type: it.type }),
      ...(it.children && { children: it.children.map(copy) }),
    });
    return [copy(this.root)];
  }

  async create(d: { parentId: string; index?: number; title?: string; url?: string; type?: 'separator' }): Promise<{ id: string }> {
    this.calls.push(`create ${d.title ?? d.type}`);
    const parent = this.get(d.parentId);
    if (!parent.children) throw new Error('parent is not a folder');
    if (d.type === 'separator' && this.layout !== 'firefox') throw new Error('Chromium has no separators');
    const ff = this.layout === 'firefox';
    const kind = d.type === 'separator' ? 'separator' : d.url !== undefined ? 'bookmark' : 'folder';
    const it: Item = {
      id: String(this.next++), title: kind === 'separator' ? '' : (d.title ?? ''), dateAdded: ++this.clock,
      ...(kind === 'bookmark' && { url: this.rewrite(d.url!) }),
      ...(kind === 'separator' && { url: 'data:' }),
      ...(kind === 'folder' && { children: [] }),
      ...(ff && { type: kind }),
    };
    const at = d.index === undefined ? parent.children.length : Math.min(d.index, parent.children.length);
    this.attach(it, parent, at);
    return { id: it.id };
  }

  async update(id: string, changes: { title?: string; url?: string }) {
    this.calls.push(`update ${id}`);
    if (this.isRoot(id)) throw new Error('cannot modify a root');
    const it = this.get(id);
    if (changes.title !== undefined) it.title = changes.title;
    if (changes.url !== undefined) it.url = this.rewrite(changes.url);
  }

  async move(id: string, dest: { parentId: string; index?: number }) {
    this.calls.push(`move ${id}`);
    if (this.isRoot(id)) throw new Error('cannot move a root');
    const it = this.get(id);
    const from = this.parentOf.get(id)!;
    const to = this.get(dest.parentId);
    let at = dest.index ?? to.children!.length;
    const oldIndex = from.children!.indexOf(it);
    // Same parent: the index refers to the list before removal.
    if (from === to && oldIndex < at) at--;
    from.children!.splice(oldIndex, 1);
    to.children!.splice(Math.min(at, to.children!.length), 0, it);
    this.parentOf.set(id, to);
  }

  async remove(id: string) {
    this.calls.push(`remove ${id}`);
    const it = this.get(id);
    if (it.children && it.children.length) throw new Error('folder not empty: use removeTree');
    this.detach(it);
  }

  async removeTree(id: string) {
    this.calls.push(`removeTree ${id}`);
    if (this.isRoot(id)) throw new Error('cannot remove a root');
    this.detach(this.get(id));
  }

  private detach(it: Item) {
    const p = this.parentOf.get(it.id)!;
    p.children!.splice(p.children!.indexOf(it), 1);
    const drop = (x: Item) => { this.byId.delete(x.id); this.parentOf.delete(x.id); x.children?.forEach(drop); };
    drop(it);
  }

  /** Test helper: the ids of a folder's children, in order. */
  childIds(id: string): string[] {
    return this.get(id).children!.map((c) => c.id);
  }
}
