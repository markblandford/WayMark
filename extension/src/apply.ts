// Carries out a plan in small batches, yielding to the browser between them,
// then checks that the result equals the target.
import { canonicalKeyed, firstDifference } from './canonical.ts';
import { mapTree, type Mapped } from './map.ts';
import { plan, type Op, type Ref } from './plan.ts';
import type { NativeNode, Roots } from './tree.ts';

export const BATCH_SIZE = 25;

/** The bookmark write calls apply.ts needs; browser.ts provides them. */
export interface BookmarkWriter {
  create(d: { parentId: string; index: number; title?: string; url?: string; type?: 'separator' }): Promise<{ id: string }>;
  update(id: string, changes: { title?: string; url?: string }): Promise<unknown>;
  move(id: string, dest: { parentId: string; index: number }): Promise<unknown>;
  remove(id: string): Promise<unknown>;
  removeTree(id: string): Promise<unknown>;
}

export type ApplyDeps = {
  read: () => Promise<NativeNode[]>;
  writer: BookmarkWriter;
  /** Lets the browser run between batches. */
  yieldNow?: () => Promise<void>;
  batchSize?: number;
};

export type ApplyResult = {
  ok: boolean;
  mapped: Mapped;
  menuFolderId?: string;
  /** Chromium without a Mobile root: the "Mobile bookmarks" stand-in's ID. */
  mobileFolderId?: string;
  operations: number;
  /** When not ok: the first bookmark or folder that differs, for the message. */
  differs?: { path: string; title: string };
};

const defaultYield = () => new Promise<void>((r) => setTimeout(r, 0));

export async function execute(ops: Op[], d: ApplyDeps): Promise<Map<number, string>> {
  const refs = new Map<number, string>();
  const resolve = (r: Ref) => ('id' in r ? r.id : refs.get(r.ref)!);
  const size = d.batchSize ?? BATCH_SIZE;
  const yieldNow = d.yieldNow ?? defaultYield;
  for (let i = 0; i < ops.length; i++) {
    const o = ops[i]!;
    switch (o.op) {
      case 'create': {
        const created = await d.writer.create({
          parentId: resolve(o.parent), index: o.index,
          ...(o.separator ? { type: 'separator' as const } : { title: o.title }),
          ...(o.url !== undefined && { url: o.url }),
        });
        refs.set(o.ref, created.id);
        break;
      }
      case 'update':
        await d.writer.update(o.id, o.url !== undefined ? { title: o.title, url: o.url } : { title: o.title });
        break;
      case 'move':
        await d.writer.move(o.id, { parentId: resolve(o.parent), index: o.index });
        break;
      case 'remove':
        await (o.tree ? d.writer.removeTree(o.id) : d.writer.remove(o.id));
        break;
    }
    if ((i + 1) % size === 0 && i + 1 < ops.length) await yieldNow();
  }
  return refs;
}

/** Plans, executes and verifies. ok is false if the browser's tree does not
 *  equal the target afterwards (for example, the user edited meanwhile). */
export async function applyTree(target: Roots, d: ApplyDeps, opts: { menuFolderId?: string; mobileFolderId?: string } = {}): Promise<ApplyResult> {
  const p = plan(await d.read(), target, opts);
  const refs = await execute(p.ops, d);
  const idOf = (r: Ref | undefined) => (r ? ('id' in r ? r.id : refs.get(r.ref)) : undefined);
  const menuFolderId = idOf(p.menu);
  const mobileFolderId = idOf(p.mobile);
  const mapped = mapTree(await d.read(), { ...(menuFolderId && { menuFolderId }), ...(mobileFolderId && { mobileFolderId }) });
  // Compared by address key: the browser may have stored its own spelling of
  // an address (specs/bookmark-sync).
  const ok = canonicalKeyed(mapped.roots) === canonicalKeyed(target);
  const differs = ok ? undefined : firstDifference(mapped.roots, target);
  return { ok, mapped, operations: p.ops.length, ...(menuFolderId && { menuFolderId }), ...(mobileFolderId && { mobileFolderId }), ...(differs && { differs }) };
}
