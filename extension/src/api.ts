// Client for WayMark's extension API (docs/sync-api.md). Every call resolves
// to a tagged result instead of throwing, so callers handle each outcome.
import type { Roots } from './tree.ts';

export const TIMEOUT_MS = 15_000;

export type Result<T> =
  | { kind: 'ok'; value: T }
  | { kind: 'stale'; current: number; body?: Record<string, unknown> } // 409: the base is not the current version
  | { kind: 'unauthorized'; inboxOnly?: true } // 401: missing, unknown or revoked key; 403 inboxOnly: a phone Shortcut's key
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

/** One capture for POST /api/ext/captures (docs/capture.md). */
export type CaptureUpload = {
  url: string;
  kind: 'click' | 'auto';
  title: string;
  excerpt: string;
  text: string;
  image: Blob;
  thumb: Blob;
};

/** A page's note and tags, as GET /api/ext/pages returns them. */
export type PageNotes = {
  id: number;
  url: string;
  title: string;
  notes: string;
  tags: string[];
  edits: number;
  bookmarked: boolean;
  capture?: { kind: string; at: string } | null;
};

/** The outcome of saving a page's note and tags. */
export type SaveNotes =
  | { kind: 'saved'; edits: number }
  | { kind: 'changed'; notes: string; tags: string[]; edits: number }; // changed elsewhere since

/** The server's summary of its current version (GET /api/ext/tree). */
export type VersionSummary = { bookmarks: number; folders: number; createdAt: string; from: string };

export type Pulled =
  | { notModified: true }
  | {
      notModified: false; version: number; roots: Roots; current?: VersionSummary | null;
      /** The version's random tag ("" for version 0; absent from older servers). */
      tag?: string;
      /** Whether the server's history still has the version named in `synced`
       *  (false after a restore from a backup). Absent unless asked. */
      syncedKnown?: boolean;
    };

/** What a pull can say about the version this install last synced. */
export type PullOptions = {
  /** The tag of `have`, so only the same number and tag count as unchanged. */
  tag?: string;
  /** Ask whether this version is still in the server's history. */
  synced?: { version: number; tag: string };
};

export type Client = {
  me(): Promise<Result<{ id: number; email: string }>>;
  currentVersion(): Promise<Result<number>>;
  /** The current tree, or notModified if it is still version `have` (with
   *  `opts.tag`, the same number and tag). */
  pull(have?: number, opts?: PullOptions): Promise<Result<Pulled>>;
  /** Saves a safety snapshot; saved is false when the server already has an identical current version. */
  snapshot(reason: 'first-sync' | 'conflict', roots: Roots): Promise<Result<{ saved: boolean }>>;
  /** With baseTag, the server refuses the push unless the base's tag is the
   *  current version's too (409 "stale"). */
  push(base: number | undefined, roots: Roots, baseTag?: string): Promise<Result<{ version: number; changed: boolean; tag?: string }>>;
  /** The key owner's pages matching q, most relevant first. signal cancels it early. */
  search(q: string, limit: number, signal?: AbortSignal, timeoutMs?: number): Promise<Result<Hit[]>>;
  /** Saves an address to the WayMark Inbox (title empty: the server finds one). */
  inbox(url: string, title: string): Promise<Result<{ added: boolean; version: number }>>;
  /** Uploads a capture. 404 (no page) and 409 (automatic, not needed) are "rejected". */
  capture(c: CaptureUpload): Promise<Result<{ pageId: number; kind: string }>>;
  /** Whether a bookmarked address needs an automatic capture, and if not,
   *  why ("no-page": the server has no page for it yet, e.g. not synced). */
  captureNeeded(url: string): Promise<Result<{ needed: boolean; reason?: string }>>;
  /** The key owner's page for an address (404: "rejected"). */
  page(url: string): Promise<Result<PageNotes>>;
  /** Saves a page's note and tags (tags as typed, comma-separated) from the
   *  edit count they started from. */
  savePage(id: number, notes: string, tags: string, edits: number): Promise<Result<SaveNotes>>;
  tags(): Promise<Result<string[]>>;
  /** A page's capture thumbnail (404 when it has none: "rejected"). */
  pageThumb(id: number): Promise<Result<Blob>>;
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
    // FormData bodies are sent as they are (fetch sets the multipart boundary).
    const raw = body instanceof FormData;
    const signal = opts.signal ? AbortSignal.any([timeout, opts.signal]) : timeout;
    let res: Response;
    try {
      res = await o.fetch(o.origin + path, {
        method,
        headers: {
          Authorization: `Bearer ${o.key}`,
          ...(body !== undefined && !raw && { 'Content-Type': 'application/json' }),
          ...headers,
        },
        body: raw ? (body as FormData) : body !== undefined ? JSON.stringify(body) : undefined,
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
      case 403:
        // An Inbox-only key (made for a phone Shortcut) can't sync, search or
        // read pages. Treated as a key that isn't accepted, with a reason.
        if (json.reason === 'inbox-only-key') return { kind: 'unauthorized', inboxOnly: true };
        return { kind: 'unreachable', message: `The server returned an error (${res.status}).` };
      case 409:
        return { kind: 'stale', current: Number(json.current), body: json };
      case 400:
      case 404:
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
    async pull(have, opts = {}) {
      const id = (v: number, tag?: string) => (tag ? `${v}.${tag}` : `${v}`);
      const query = opts.synced ? `?synced=${encodeURIComponent(id(opts.synced.version, opts.synced.tag))}` : '';
      const r = await call('GET', `/api/ext/tree${query}`, undefined, have !== undefined ? { 'If-None-Match': `"${id(have, opts.tag)}"` } : {});
      if (r.kind !== 'ok') return r;
      if (r.value.notModified) return { kind: 'ok', value: { notModified: true } };
      return {
        kind: 'ok',
        value: {
          notModified: false, version: Number(r.value.version), roots: r.value.roots, current: r.value.current ?? null,
          ...(typeof r.value.tag === 'string' && { tag: r.value.tag }),
          ...(typeof r.value.syncedKnown === 'boolean' && { syncedKnown: r.value.syncedKnown }),
        },
      };
    },
    async snapshot(reason, roots) {
      const r = await call('POST', '/api/ext/snapshots', { reason, roots });
      return r.kind === 'ok' ? { kind: 'ok', value: { saved: Boolean(r.value.saved) } } : r;
    },
    async push(base, roots, baseTag) {
      const r = await call('PUT', '/api/ext/tree', base === undefined ? { roots } : { base, ...(baseTag && { baseTag }), roots });
      if (r.kind !== 'ok') return r;
      return { kind: 'ok', value: { version: Number(r.value.version), changed: Boolean(r.value.changed), ...(typeof r.value.tag === 'string' && { tag: r.value.tag }) } };
    },
    async search(q, limit, signal, searchTimeoutMs) {
      const qs = new URLSearchParams({ q, limit: String(limit) });
      const r = await call('GET', `/api/ext/search?${qs}`, undefined, {}, { signal, timeoutMs: searchTimeoutMs });
      return r.kind === 'ok' ? { kind: 'ok', value: (r.value.results ?? []) as Hit[] } : r;
    },
    async inbox(url, title) {
      const r = await call('POST', '/api/ext/inbox', title ? { url, title } : { url });
      return r.kind === 'ok' ? { kind: 'ok', value: { added: Boolean(r.value.added), version: Number(r.value.version) } } : r;
    },
    async capture(c) {
      const form = new FormData();
      for (const k of ['url', 'kind', 'title', 'excerpt', 'text'] as const) form.set(k, c[k]);
      form.set('image', c.image, 'image');
      form.set('thumb', c.thumb, 'thumb');
      const r = await call('POST', '/api/ext/captures', form);
      if (r.kind === 'stale') return { kind: 'rejected', status: 409, message: 'This page doesn’t need an automatic capture.' };
      return r.kind === 'ok' ? { kind: 'ok', value: { pageId: Number(r.value.pageId), kind: String(r.value.kind) } } : r;
    },
    async page(url) {
      const r = await call('GET', `/api/ext/pages?${new URLSearchParams({ url })}`);
      return r.kind === 'ok' ? { kind: 'ok', value: r.value as PageNotes } : r;
    },
    async savePage(id, notes, tags, edits) {
      const r = await call('PUT', `/api/ext/pages/${id}`, { notes, tags, edits });
      if (r.kind === 'ok') return { kind: 'ok', value: { kind: 'saved', edits: Number(r.value.edits) } };
      if (r.kind === 'stale') {
        const b = r.body ?? {};
        return { kind: 'ok', value: { kind: 'changed', notes: String(b.notes ?? ''), tags: (b.tags as string[] | undefined) ?? [], edits: Number(b.edits) } };
      }
      return r;
    },
    async pageThumb(id) {
      // Not JSON, so fetched directly rather than through call().
      try {
        const res = await o.fetch(`${o.origin}/api/ext/pages/${id}/thumb`, {
          headers: { Authorization: `Bearer ${o.key}` },
          signal: AbortSignal.timeout(timeoutMs),
        });
        if (res.ok) return { kind: 'ok', value: await res.blob() };
        if (res.status === 401) return { kind: 'unauthorized' };
        return { kind: 'rejected', status: res.status, message: 'no thumbnail' };
      } catch {
        return { kind: 'unreachable', message: `Couldn't reach ${o.origin}.` };
      }
    },
    async tags() {
      const r = await call('GET', '/api/ext/tags');
      return r.kind === 'ok' ? { kind: 'ok', value: (r.value.tags ?? []) as string[] } : r;
    },
    async captureNeeded(url) {
      const r = await call('GET', `/api/ext/captures/needed?${new URLSearchParams({ url })}`);
      return r.kind === 'ok' ? { kind: 'ok', value: { needed: Boolean(r.value.needed), reason: r.value.reason as string | undefined } } : r;
    },
  };
}
