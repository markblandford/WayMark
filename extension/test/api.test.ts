import { test } from 'node:test';
import assert from 'node:assert/strict';
import { makeClient } from '../src/api.ts';

type Call = { url: string; init: RequestInit };

/** A fake fetch that answers with the given status and JSON body. */
function answering(status: number, body: unknown, calls: Call[] = []): typeof fetch {
  return (async (url: string, init: RequestInit) => {
    calls.push({ url, init });
    return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  }) as typeof fetch;
}

const roots = { toolbar: [], menu: [], other: [], mobile: [] };
const client = (f: typeof fetch, timeoutMs?: number) =>
  makeClient({ origin: 'https://wm.example', key: 'wm_k', fetch: f, ...(timeoutMs && { timeoutMs }) });

test('me returns the email', async () => {
  const calls: Call[] = [];
  const r = await client(answering(200, { id: 3, email: 'you@example.com' }, calls)).me();
  assert.deepEqual(r, { kind: 'ok', value: { id: 3, email: 'you@example.com' } });
  assert.equal(calls[0]?.url, 'https://wm.example/api/ext/me');
  assert.equal((calls[0]?.init.headers as Record<string, string>).Authorization, 'Bearer wm_k');
});

test('push maps every response kind', async () => {
  const cases: [number, unknown, unknown][] = [
    [200, { version: 5, changed: true }, { kind: 'ok', value: { version: 5, changed: true } }],
    [409, { error: 'stale', current: 6 }, { kind: 'stale', current: 6 }],
    [401, { error: 'unauthorized' }, { kind: 'unauthorized' }],
    [400, { error: 'toolbar[0]: bookmark has no url' }, { kind: 'rejected', status: 400, message: 'toolbar[0]: bookmark has no url' }],
    [413, { error: 'tree is larger than 10 MiB' }, { kind: 'rejected', status: 413, message: 'tree is larger than 10 MiB' }],
    [502, {}, { kind: 'unreachable', message: 'The server returned an error (502).' }],
  ];
  for (const [status, body, want] of cases) {
    assert.deepEqual(await client(answering(status, body)).push(4, roots), want, `status ${status}`);
  }
});

test('push sends the base only when there is one', async () => {
  const calls: Call[] = [];
  const c = client(answering(200, { version: 1, changed: true }, calls));
  await c.push(undefined, roots);
  await c.push(7, roots);
  assert.deepEqual(JSON.parse(String(calls[0]?.init.body)), { roots });
  assert.deepEqual(JSON.parse(String(calls[1]?.init.body)), { base: 7, roots });
  assert.equal(calls[1]?.init.method, 'PUT');
  assert.equal((calls[1]?.init.headers as Record<string, string>)['Content-Type'], 'application/json');
});

test('currentVersion reads the version from a pull', async () => {
  assert.deepEqual(await client(answering(200, { version: 6, roots })).currentVersion(), { kind: 'ok', value: 6 });
});

test('network failure is reported as unreachable', async () => {
  const failing = (async () => { throw new TypeError('Failed to fetch'); }) as unknown as typeof fetch;
  assert.deepEqual(await client(failing).me(), { kind: 'unreachable', message: "Couldn't reach https://wm.example." });
});

test('a request with no answer is aborted after the timeout', async () => {
  // Never answers; rejects only when the request's signal aborts.
  const hanging = ((_url: string, init: RequestInit) =>
    new Promise((_resolve, reject) => {
      init.signal?.addEventListener('abort', () => reject(init.signal?.reason));
    })) as unknown as typeof fetch;
  const started = Date.now();
  const r = await client(hanging, 50).push(1, roots);
  assert.equal(r.kind, 'unreachable');
  assert.match(r.kind === 'unreachable' ? r.message : '', /did not respond within/);
  assert.ok(Date.now() - started < 2000, 'gave up promptly');
});

test('search returns hits', async () => {
  const calls: Call[] = [];
  const hit = { id: 2, url: 'https://go.dev/blog', title: 'Go blog', domain: 'go.dev', description: '', bookmarked: true };
  const r = await client(answering(200, { results: [hit] }, calls)).search('go blog', 6);
  assert.deepEqual(r, { kind: 'ok', value: [hit] });
  assert.equal(calls[0]?.url, 'https://wm.example/api/ext/search?q=go+blog&limit=6');
});

test('search 401 is unauthorized', async () => {
  assert.deepEqual(await client(answering(401, { error: 'unauthorized' })).search('go', 6), { kind: 'unauthorized' });
});

test('search aborts on signal and on its own timeout', async () => {
  const hanging = ((_u: string, init: RequestInit) =>
    new Promise((_, reject) => init.signal!.addEventListener('abort', () => reject(init.signal!.reason)))) as unknown as typeof fetch;
  const ac = new AbortController();
  const p = client(hanging).search('go', 6, ac.signal);
  ac.abort();
  assert.deepEqual(await p, { kind: 'unreachable', message: 'Cancelled.' });
  const start = Date.now();
  const t = await client(hanging).search('go', 6, undefined, 50);
  assert.equal(t.kind, 'unreachable');
  assert.ok(Date.now() - start < 1000);
});
