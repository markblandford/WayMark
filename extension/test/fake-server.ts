// An in-memory WayMark server implementing the Client interface, with the
// real rules: versions, stale bases (409), 304s, identical pushes, snapshots.
import type { Client, Result } from '../src/api.ts';
import { canonical } from '../src/canonical.ts';
import type { Roots } from '../src/tree.ts';

export class FakeServer {
  versions: Roots[] = []; // versions[n-1] is version n
  snapshots: { reason: string; roots: Roots }[] = [];
  down = false; // every call answers "unreachable"
  snapshotDown = false; // only snapshots fail
  calls: string[] = [];

  get current(): number { return this.versions.length; }

  /** Another device pushes a tree. */
  pushFromElsewhere(r: Roots): number { this.versions.push(structuredClone(r)); return this.current; }

  client(): Client {
    const unreachable: Result<never> = { kind: 'unreachable', message: "Couldn't reach https://wm.example." };
    return {
      me: async () => ({ kind: 'ok', value: { id: 1, email: 'you@example.com' } }),
      currentVersion: async () => { this.calls.push('current'); return this.down ? unreachable : { kind: 'ok', value: this.current }; },
      pull: async (have) => {
        this.calls.push(`pull ${have ?? '-'}`);
        if (this.down) return unreachable;
        if (have !== undefined && have === this.current) return { kind: 'ok', value: { notModified: true } };
        const roots = this.current ? structuredClone(this.versions[this.current - 1]!) : { toolbar: [], menu: [], other: [], mobile: [] };
        return { kind: 'ok', value: { notModified: false, version: this.current, roots } };
      },
      push: async (base, roots) => {
        this.calls.push(`push ${base ?? '-'}`);
        if (this.down) return unreachable;
        const ok = (base === undefined && this.current === 0) || base === this.current;
        if (!ok) return { kind: 'stale', current: this.current };
        const last = this.versions[this.current - 1];
        if (last && canonical(last) === canonical(roots)) return { kind: 'ok', value: { version: this.current, changed: false } };
        this.versions.push(structuredClone(roots));
        return { kind: 'ok', value: { version: this.current, changed: true } };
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
