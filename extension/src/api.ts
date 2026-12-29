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

export type Client = {
  me(): Promise<Result<{ id: number; email: string }>>;
  currentVersion(): Promise<Result<number>>;
  push(base: number | undefined, roots: Roots): Promise<Result<{ version: number; changed: boolean }>>;
};

export function makeClient(o: ClientOptions): Client {
  const timeoutMs = o.timeoutMs ?? TIMEOUT_MS;

  async function call(method: string, path: string, body?: unknown): Promise<Result<any>> {
    let res: Response;
    try {
      res = await o.fetch(o.origin + path, {
        method,
        headers: {
          Authorization: `Bearer ${o.key}`,
          ...(body !== undefined && { 'Content-Type': 'application/json' }),
        },
        body: body !== undefined ? JSON.stringify(body) : undefined,
        cache: 'no-store',
        // AbortSignal.timeout aborts the request if it takes too long; the
        // fetch then rejects with a DOMException named "TimeoutError".
        signal: AbortSignal.timeout(timeoutMs),
      });
    } catch (err) {
      if (err instanceof Error && err.name === 'TimeoutError') {
        return { kind: 'unreachable', message: `The server did not respond within ${Math.round(timeoutMs / 1000)} seconds.` };
      }
      return { kind: 'unreachable', message: `Couldn't reach ${o.origin}.` };
    }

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
    push: (base, roots) => call('PUT', '/api/ext/tree', base === undefined ? { roots } : { base, roots }),
  };
}
