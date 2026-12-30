// Client for WayMark's extension API (docs/sync-api.md). Every call resolves
// to a tagged result instead of throwing, so callers handle each outcome.
import type { Roots } from './tree.ts';

export const TIMEOUT_MS = 15_000;

export type Result<T> =
  | { kind: 'ok'; value: T }
  | { kind: 'stale'; current: number } // 409: the base is not the current version
  | { kind: 'unauthorized' } // 401: missing, unknown or revoked key
  | { kind: 'rejected'; status: number; message: string } // 400, 413, 415: the server refused the request
  | { kind: 'unreachable'; message: string }; // network failure, timeout or 5xx

export type ClientOptions = {
  origin: string;
  key: string;
  fetch: typeof fetch;
  timeoutMs?: number;
};

/** A page found by GET /api/ext/search. */
export type Hit = { id: number; url: string; title: string; domain: string; description: string; bookmarked: boolean };

export type Pulled = { notModified: true } | { notModified: false; version: number; roots: Roots };

export type Client = {
  me(): Promise<Result<{ id: number; email: string }>>;
  currentVersion(): Promise<Result<number>>;
  /** The current tree, or notModified if it is still version `have`. */
  pull(have?: number): Promise<Result<Pulled>>;
  /** Saves a safety snapshot; saved is false when the server already has an identical current version. */
  snapshot(reason: 'first-sync' | 'conflict', roots: Roots): Promise<Result<{ saved: boolean }>>;
  push(base: number | undefined, roots: Roots): Promise<Result<{ version: number; changed: boolean }>>;
  /** The key owner's pages matching q, most relevant first. signal cancels it early. */
  search(q: string, limit: number, signal?: AbortSignal, timeoutMs?: number): Promise<Result<Hit[]>>;
};

export function makeClient(o: ClientOptions): Client {
  const timeoutMs = o.timeoutMs ?? TIMEOUT_MS;

  async function call(
    method: string,
    path: string,
    body?: unknown,
    headers: Record<string, string> = {},
    opts: { signal?: AbortSignal; timeoutMs?: number } = {},
  ): Promise<Result<any>> {
    const limitMs = opts.timeoutMs ?? timeoutMs;
    // AbortSignal.timeout aborts the request if it takes too long; the fetch
    // then rejects with a DOMException named "TimeoutError". AbortSignal.any
    // also aborts when the caller's signal does (named "AbortError").
    const timeout = AbortSignal.timeout(limitMs);
    const signal = opts.signal ? AbortSignal.any([timeout, opts.signal]) : timeout;
    let res: Response;
    try {
      res = await o.fetch(o.origin + path, {
        method,
        headers: {
          Authorization: `Bearer ${o.key}`,
          ...(body !== undefined && { 'Content-Type': 'application/json' }),
          ...headers,
        },
        body: body !== undefined ? JSON.stringify(body) : undefined,
        cache: 'no-store',
        signal,
      });
    } catch (err) {
      if (err instanceof Error && err.name === 'TimeoutError') {
        return { kind: 'unreachable', message: `The server did not respond within ${Math.round(limitMs / 1000)} seconds.` };
      }
      if (err instanceof Error && err.name === 'AbortError') {
        return { kind: 'unreachable', message: 'Cancelled.' };
      }
      return { kind: 'unreachable', message: `Couldn't reach ${o.origin}.` };
    }

    if (res.status === 304) return { kind: 'ok', value: { notModified: true } };
    const json = await res.json().catch(() => ({}));
    if (res.ok) return { kind: 'ok', value: json };
    switch (res.status) {
      case 401:
        return { kind: 'unauthorized' };
      case 409:
        return { kind: 'stale', current: Number(json.current) };
      case 400:
      case 413:
      case 415:
        return { kind: 'rejected', status: res.status, message: String(json.error ?? res.statusText) };
      default:
        return { kind: 'unreachable', message: `The server returned an error (${res.status}).` };
    }
  }

  return {
    me: () => call('GET', '/api/ext/me'),
    async currentVersion() {
      const r = await call('GET', '/api/ext/tree');
      return r.kind === 'ok' ? { kind: 'ok', value: Number(r.value.version) } : r;
    },
    async pull(have) {
      const r = await call('GET', '/api/ext/tree', undefined, have !== undefined ? { 'If-None-Match': `"${have}"` } : {});
      if (r.kind !== 'ok') return r;
      if (r.value.notModified) return { kind: 'ok', value: { notModified: true } };
      return { kind: 'ok', value: { notModified: false, version: Number(r.value.version), roots: r.value.roots } };
    },
    async snapshot(reason, roots) {
      const r = await call('POST', '/api/ext/snapshots', { reason, roots });
      return r.kind === 'ok' ? { kind: 'ok', value: { saved: Boolean(r.value.saved) } } : r;
    },
    push: (base, roots) => call('PUT', '/api/ext/tree', base === undefined ? { roots } : { base, roots }),
    async search(q, limit, signal, searchTimeoutMs) {
      const qs = new URLSearchParams({ q, limit: String(limit) });
      const r = await call('GET', `/api/ext/search?${qs}`, undefined, {}, { signal, timeoutMs: searchTimeoutMs });
      return r.kind === 'ok' ? { kind: 'ok', value: (r.value.results ?? []) as Hit[] } : r;
    },
  };
}
