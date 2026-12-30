import { test } from 'node:test';
import assert from 'node:assert/strict';
import { capturePage, cutText, makeImages, IMAGE_MAX, TEXT_MAX, type CaptureDeps, type ImageType } from '../src/capture.ts';
import { makeClient, type CaptureUpload } from '../src/api.ts';

const tab = { id: 7, windowId: 3, url: 'https://a.example/article', title: 'Tab title' };

/** Deps whose encoder returns blobs of a given size per (width, quality), as
 *  WebP unless webp is false (then it pretends to only produce PNG for WebP). */
function deps(opts: { webp?: boolean; size?: (w: number, q: number) => number; upload?: CaptureDeps['upload']; extract?: CaptureDeps['extract']; screenshot?: CaptureDeps['screenshot'] } = {}) {
  const encodes: { width: number; type: ImageType; quality: number }[] = [];
  const uploads: CaptureUpload[] = [];
  const d: CaptureDeps = {
    screenshot: opts.screenshot ?? (async () => 'data:image/png;base64,AAAA'),
    async encode(_url, width, type, quality) {
      encodes.push({ width, type, quality });
      const out = type === 'image/webp' && opts.webp === false ? 'image/png' : type;
      return new Blob([new Uint8Array(opts.size?.(width, quality) ?? width * 10)], { type: out });
    },
    extract: opts.extract ?? (async () => ({ title: 'Doc title', excerpt: '  An   excerpt ', text: 'Main\n\n  text' })),
    upload: opts.upload ?? (async (c) => { uploads.push(c); return { kind: 'ok', value: { pageId: 42, kind: c.kind } }; }),
  };
  return { d, encodes, uploads };
}

test('captures two WebP sizes, the main text and uploads', async () => {
  const { d, encodes, uploads } = deps();
  assert.deepEqual(await capturePage(d, tab, 'click'), { kind: 'ok', pageId: 42 });
  assert.deepEqual(encodes.map((e) => [e.width, e.type, e.quality]), [[500, 'image/webp', 0.8], [160, 'image/webp', 0.8]]);
  const u = uploads[0]!;
  assert.equal(u.url, tab.url);
  assert.equal(u.kind, 'click');
  assert.equal(u.title, 'Doc title');
  assert.equal(u.excerpt, 'An excerpt');
  assert.equal(u.text, 'Main text');
  assert.equal(u.image.size, 5000);
  assert.equal(u.thumb.size, 1600);
});

test('falls back to JPEG when the browser cannot encode WebP', async () => {
  const { d, encodes, uploads } = deps({ webp: false });
  await capturePage(d, tab, 'auto');
  assert.deepEqual(encodes.map((e) => e.type), ['image/webp', 'image/jpeg', 'image/jpeg']);
  assert.equal(uploads[0]!.image.type, 'image/jpeg');
  assert.equal(uploads[0]!.thumb.type, 'image/jpeg');
});

test('re-encodes once at lower quality when too large', async () => {
  const big = (w: number, q: number) => (w === 500 && q === 0.8 ? IMAGE_MAX + 1 : 1000);
  const { d, encodes } = deps({ size: big });
  const r = await makeImages(d, 'data:');
  assert.equal(typeof r, 'object');
  assert.deepEqual(encodes.map((e) => [e.width, e.quality]), [[500, 0.8], [500, 0.6], [160, 0.8]]);
  const huge = deps({ size: () => IMAGE_MAX + 1 });
  assert.match(String(await makeImages(huge.d, 'data:')), /too large/);
});

test('cuts text to 200 KB at a character boundary', () => {
  const s = 'é'.repeat(TEXT_MAX); // 2 bytes each
  const t = cutText(s);
  assert.ok(new TextEncoder().encode(t).length <= TEXT_MAX);
  assert.equal(t, 'é'.repeat(TEXT_MAX / 2));
  assert.equal(cutText('a  b\n\tc '), 'a b c');
});

test('text is best effort; the tab title is used when the page has none', async () => {
  const { d, uploads } = deps({ extract: async () => { throw new Error('Cannot access contents of the page'); } });
  assert.equal((await capturePage(d, tab, 'click')).kind, 'ok');
  assert.equal(uploads[0]!.title, 'Tab title');
  assert.equal(uploads[0]!.text, '');
});

test('reports each failure without throwing', async () => {
  const shot = deps({ screenshot: async () => { throw new Error('denied'); } });
  assert.deepEqual(await capturePage(shot.d, tab, 'click'), { kind: 'failed', message: 'Couldn’t take a screenshot (denied).' });
  const cases: [Awaited<ReturnType<CaptureDeps['upload']>>, object][] = [
    [{ kind: 'unauthorized' }, { kind: 'failed', message: 'The device key wasn’t accepted. Create a new key on the Devices page.' }],
    [{ kind: 'rejected', status: 404, message: 'no page for this address: bookmark it first' }, { kind: 'failed', message: 'no page for this address: bookmark it first', notNeeded: false, noPage: true }],
    [{ kind: 'rejected', status: 409, message: 'not needed' }, { kind: 'failed', message: 'not needed', notNeeded: true, noPage: false }],
    [{ kind: 'unreachable', message: 'Couldn’t reach https://wm.example.' }, { kind: 'failed', message: 'Couldn’t reach https://wm.example.' }],
  ];
  for (const [answer, want] of cases) {
    const { d } = deps({ upload: async () => answer });
    assert.deepEqual(await capturePage(d, tab, 'click'), want);
  }
});

test('the API client sends a multipart capture and maps 404 and 409', async () => {
  const seen: { url: string; init: RequestInit }[] = [];
  let status = 201;
  const f = (async (url: string, init: RequestInit) => {
    seen.push({ url, init });
    const body = status === 201 ? { pageId: 9, kind: 'auto' } : { error: status === 404 ? 'no page' : 'not needed' };
    return Response.json(body, { status });
  }) as unknown as typeof fetch;
  const c = makeClient({ origin: 'https://wm.example', key: 'wm_k', fetch: f });
  const up: CaptureUpload = { url: 'https://a.example/', kind: 'auto', title: 'T', excerpt: 'E', text: 'X', image: new Blob(['i'], { type: 'image/webp' }), thumb: new Blob(['t'], { type: 'image/webp' }) };
  assert.deepEqual(await c.capture(up), { kind: 'ok', value: { pageId: 9, kind: 'auto' } });
  const sent = seen[0]!;
  assert.equal(sent.url, 'https://wm.example/api/ext/captures');
  assert.ok(sent.init.body instanceof FormData);
  assert.equal((sent.init.headers as Record<string, string>)['Content-Type'], undefined, 'fetch sets the multipart boundary');
  assert.equal((sent.init.body as FormData).get('kind'), 'auto');
  status = 404;
  assert.deepEqual(await c.capture(up), { kind: 'rejected', status: 404, message: 'no page' });
  status = 409;
  assert.equal((await c.capture(up)).kind, 'rejected');
});
