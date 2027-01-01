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
    [409, { error: 'stale', current: 6 }, { kind: 'stale', current: 6, body: { error: 'stale', current: 6 } }],
    [401, { error: 'unauthorized' }, { kind: 'unauthorized' }],
    [400, { error: 'toolbar[0]: bookmark has no url' }, { kind: 'rejected', status: 400, message: 'toolbar[0]: bookmark has no url' }],
    [413, { error: 'tree is larger than 10 MiB' }, { kind: 'rejected', status: 413, message: 'tree is larger than 10 MiB' }],
    [502, {}, { kind: 'unreachable', message: 'The server returned an error (502).' }],
    // An Inbox-only key (a phone Shortcut's) is not a key this browser can use.
    [403, { error: 'This key can only save to the Inbox', reason: 'inbox-only-key' }, { kind: 'unauthorized', inboxOnly: true }],
    [403, { error: 'forbidden' }, { kind: 'unreachable', message: 'The server returned an error (403).' }],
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

test('page, savePage and tags', async () => {
  const calls: Call[] = [];
  const page = { id: 4, url: 'https://go.dev/doc', title: 'Go docs', notes: 'n', tags: ['Go'], edits: 2, bookmarked: true };
  assert.deepEqual(await client(answering(200, page, calls)).page('https://go.dev/doc'), { kind: 'ok', value: page });
  assert.equal(calls[0]?.url, 'https://wm.example/api/ext/pages?url=https%3A%2F%2Fgo.dev%2Fdoc');
  assert.equal((await client(answering(404, { error: 'no page for this address' })).page('https://x/')).kind, 'rejected');

  const put: Call[] = [];
  assert.deepEqual(await client(answering(200, { edits: 3, deleted: false }, put)).savePage(4, 'note', 'a, b', 2), { kind: 'ok', value: { kind: 'saved', edits: 3 } });
  assert.equal(put[0]?.init.method, 'PUT');
  assert.equal(put[0]?.url, 'https://wm.example/api/ext/pages/4');
  assert.deepEqual(JSON.parse(String(put[0]?.init.body)), { notes: 'note', tags: 'a, b', edits: 2 });
  assert.deepEqual(await client(answering(409, { error: 'changed', notes: 'B', tags: ['web'], edits: 5 })).savePage(4, 'A', '', 2),
    { kind: 'ok', value: { kind: 'changed', notes: 'B', tags: ['web'], edits: 5 } });
  assert.deepEqual(await client(answering(400, { error: 'a note can be at most 100000 characters' })).savePage(4, 'x', '', 2),
    { kind: 'rejected', status: 400, message: 'a note can be at most 100000 characters' });

  assert.deepEqual(await client(answering(200, { tags: ['Go', 'Reading'] })).tags(), { kind: 'ok', value: ['Go', 'Reading'] });
});

test('pageThumb returns the image, or rejected without one', async () => {
  const img = (async (url: string, init: RequestInit) => {
    assert.equal(url, 'https://wm.example/api/ext/pages/7/thumb');
    assert.equal((init.headers as Record<string, string>).Authorization, 'Bearer wm_k');
    return new Response(new Uint8Array([1, 2, 3]), { status: 200, headers: { 'Content-Type': 'image/webp' } });
  }) as unknown as typeof fetch;
  const r = await client(img).pageThumb(7);
  assert.equal(r.kind, 'ok');
  assert.equal(r.kind === 'ok' && r.value.size, 3);
  assert.equal((await client(answering(404, { error: 'no such capture' })).pageThumb(7)).kind, 'rejected');
});

test('pull names the version by number and tag, and asks whether it is still known', async () => {
  const calls: Call[] = [];
  const c = client(answering(200, { version: 12, tag: 'b2', roots, current: null, syncedKnown: false }, calls));
  const r = await c.pull(10, { tag: 'c3', synced: { version: 10, tag: 'c3' } });
  assert.deepEqual(r, { kind: 'ok', value: { notModified: false, version: 12, tag: 'b2', roots, current: null, syncedKnown: false } });
  assert.equal(calls[0]?.url, 'https://wm.example/api/ext/tree?synced=10.c3');
  assert.equal((calls[0]?.init.headers as Record<string, string>)['If-None-Match'], '"10.c3"');
  // Without a tag (an install that synced before tags): the number alone, no question.
  await c.pull(10);
  assert.equal(calls[1]?.url, 'https://wm.example/api/ext/tree');
  assert.equal((calls[1]?.init.headers as Record<string, string>)['If-None-Match'], '"10"');
});

test('push sends the base tag and returns the new tag', async () => {
  const calls: Call[] = [];
  const c = client(answering(200, { version: 8, tag: 'd4', changed: true }, calls));
  assert.deepEqual(await c.push(7, roots, 'a1'), { kind: 'ok', value: { version: 8, changed: true, tag: 'd4' } });
  assert.deepEqual(JSON.parse(String(calls[0]?.init.body)), { base: 7, baseTag: 'a1', roots });
  await c.push(7, roots);
  assert.deepEqual(JSON.parse(String(calls[1]?.init.body)), { base: 7, roots }, 'no tag: number only');
});
