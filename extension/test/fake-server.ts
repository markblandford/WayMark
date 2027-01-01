// An in-memory WayMark server implementing the Client interface, with the
// real rules: versions with tags, stale bases (409), 304s, identical pushes,
// snapshots, and whether a device's last version is still known.
import type { Client, Result } from '../src/api.ts';
import { canonical } from '../src/canonical.ts';
import type { Roots } from '../src/tree.ts';

let tagCounter = 0;
const newTag = () => (++tagCounter).toString(16).padStart(12, '0');

export class FakeServer {
  versions: Roots[] = []; // versions[n-1] is version n
  tags: string[] = []; // tags[n-1] is version n's tag
  snapshots: { reason: string; roots: Roots }[] = [];
  down = false; // every call answers "unreachable"
  snapshotDown = false; // only snapshots fail
  calls: string[] = [];

  get current(): number { return this.versions.length; }
  get currentTag(): string { return this.tags[this.current - 1] ?? ''; }

  /** Another device pushes a tree. */
  pushFromElsewhere(r: Roots): number { this.add(r); return this.current; }

  /** A restore from a backup taken at version n: later versions are gone,
   *  and new ones will reuse their numbers with new tags. */
  restore(n: number): void { this.versions.length = n; this.tags.length = n; }

  private add(r: Roots): void { this.versions.push(structuredClone(r)); this.tags.push(newTag()); }

  private known(v: number, tag: string): boolean { return v === 0 || (v <= this.current && this.tags[v - 1] === tag); }

  client(): Client {
    const unreachable: Result<never> = { kind: 'unreachable', message: "Couldn't reach https://wm.example." };
    return {
      me: async () => ({ kind: 'ok', value: { id: 1, email: 'you@example.com' } }),
      currentVersion: async () => { this.calls.push('current'); return this.down ? unreachable : { kind: 'ok', value: this.current }; },
      pull: async (have, opts = {}) => {
        this.calls.push(`pull ${have ?? '-'}`);
        if (this.down) return unreachable;
        // Like the real ETag: the number and tag must both match (version 0 has no tag).
        if (have !== undefined && have === this.current && (opts.tag ?? '') === this.currentTag) return { kind: 'ok', value: { notModified: true } };
        const roots = this.current ? structuredClone(this.versions[this.current - 1]!) : { toolbar: [], menu: [], other: [], mobile: [] };
        return {
          kind: 'ok',
          value: {
            notModified: false, version: this.current, tag: this.currentTag, roots,
            ...(opts.synced && { syncedKnown: this.known(opts.synced.version, opts.synced.tag) }),
          },
        };
      },
      push: async (base, roots, baseTag) => {
        this.calls.push(`push ${base ?? '-'}`);
        if (this.down) return unreachable;
        const ok = (base === undefined && this.current === 0) || (base === this.current && (!baseTag || baseTag === this.currentTag));
        if (!ok) return { kind: 'stale', current: this.current };
        const last = this.versions[this.current - 1];
        if (last && canonical(last) === canonical(roots)) return { kind: 'ok', value: { version: this.current, changed: false, tag: this.currentTag } };
        this.add(roots);
        return { kind: 'ok', value: { version: this.current, changed: true, tag: this.currentTag } };
      },
      snapshot: async (reason, roots) => {
        this.calls.push(`snapshot ${reason}`);
        if (this.down || this.snapshotDown) return unreachable;
        const last = this.versions[this.current - 1];
        if (last && canonical(last) === canonical(roots)) return { kind: 'ok', value: { saved: false } };
        this.snapshots.push({ reason, roots: structuredClone(roots) });
        return { kind: 'ok', value: { saved: true } };
      },
    };
  }
}
