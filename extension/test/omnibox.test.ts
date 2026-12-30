import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fakeBrowser } from './fake-browser.ts';
import { DEBOUNCE_MS, escapeXml, wireOmnibox, type Schedule } from '../src/omnibox.ts';
import type { Hit } from '../src/api.ts';

/** A clock the test advances by hand. */
function manualClock() {
  let jobs: { fn: () => void; ms: number; live: boolean }[] = [];
  const schedule: Schedule = (fn, ms) => {
    const j = { fn, ms, live: true };
    jobs.push(j);
    return () => { j.live = false; };
  };
  return {
    schedule,
    pending: () => jobs.filter((j) => j.live).length,
    /** Runs every live job (the pause in typing has happened). */
    flush() {
      const due = jobs.filter((j) => j.live);
      jobs = [];
      for (const j of due) {
        assert.equal(j.ms, DEBOUNCE_MS);
        j.fn();
      }
    },
  };
}

const settle = async () => { for (let i = 0; i < 10; i++) await new Promise((r) => setImmediate(r)); };

const hit = (title: string, url: string): Hit => ({ id: 1, url, title, domain: new URL(url).hostname, description: '', bookmarked: true });

type Answer = { status: number; body?: unknown } | 'hang' | 'network';

/** A browser with settings saved, and a search API answering from a function. */
function setup(answer: (q: string) => Answer, opts: { markup?: boolean; settings?: boolean } = {}) {
  const queries: string[] = [];
  const f = (async (url: string, init: RequestInit) => {
    const u = new URL(url);
    assert.equal(u.pathname, '/api/ext/search');
    const q = u.searchParams.get('q')!;
    queries.push(q);
    const a = answer(q);
    if (a === 'network') throw new TypeError('fetch failed');
    if (a === 'hang') {
      return new Promise((_, reject) => init.signal!.addEventListener('abort', () => reject(init.signal!.reason)));
    }
    return Response.json(a.body ?? {}, { status: a.status });
  }) as unknown as typeof fetch;
  const fb = fakeBrowser({ fetch: f, markup: opts.markup });
  if (opts.settings !== false) fb.store.set('settings', { origin: 'https://wm.example', key: 'wm_k' });
  const clock = manualClock();
  const omnibox = wireOmnibox(fb.b, clock.schedule);
  /** Types text, lets the pause pass and the answer arrive. */
  const type = async (text: string) => {
    fb.fire.omniboxChanged(text);
    clock.flush();
    await settle();
  };
  return { fb, clock, omnibox, queries, type, last: () => fb.rec.suggestions.at(-1), line: () => fb.rec.defaults.at(-1) };
}

const results = (...hits: Hit[]): Answer => ({ status: 200, body: { results: hits } });

test('suggests title and address', async () => {
  const t = setup(() => results(hit('Kubernetes networking', 'https://k8s.example/net')), { markup: false });
  await t.type('kube net');
  assert.deepEqual(t.queries, ['kube net']);
  assert.deepEqual(t.last(), [{ content: 'https://k8s.example/net', description: 'Kubernetes networking – k8s.example/net' }]);
  assert.equal(t.line(), 'Search WayMark for “kube net”');
});

test('highlights matching words', async () => {
  const t = setup(() => results(hit('Café Kubernetes networking', 'https://k8s.example/net')));
  await t.type('kube CAFE -networking');
  assert.equal(t.last()![0]!.description,
    '<match>Café</match> <match>Kubernetes</match> networking <dim>–</dim> <url>k8s.example/net</url>');
});

test('escapes markup', async () => {
  const t = setup(() => results(hit(`<b>Tips & "tricks"</b>`, `https://x.example/?a=1&b=<2>`)));
  await t.type('tips & <b>');
  const d = t.last()![0]!.description;
  assert.equal(d, '&lt;<match>b</match>&gt;<match>Tips</match> &amp; &quot;tricks&quot;&lt;/<match>b</match>&gt; <dim>–</dim> <url>x.example/?a=1&amp;b=&lt;2&gt;</url>');
  // No raw & or < survives outside the tags we add.
  assert.doesNotMatch(d.replace(/<\/?(match|dim|url)>/g, ''), /[<>]|&(?!amp;|lt;|gt;|quot;|apos;)/);
  assert.equal(t.line(), 'Search WayMark for “tips &amp; &lt;b&gt;”');
  assert.equal(escapeXml(`'`), '&apos;');
});

test('plain text without markup', async () => {
  const t = setup(() => results(hit('<b>A & B</b>', 'https://a.example/')), { markup: false });
  await t.type('a & b');
  assert.equal(t.last()![0]!.description, '<b>A & B</b> – a.example/');
  assert.equal(t.line(), 'Search WayMark for “a & b”');
});

test('chosen suggestion opens the site with its disposition', async () => {
  const t = setup(() => results(hit('Kubernetes networking', 'https://k8s.example/net')));
  for (const d of ['currentTab', 'newForegroundTab', 'newBackgroundTab'] as const) {
    await t.type('kube');
    await t.omnibox.entered('https://k8s.example/net', d);
    assert.deepEqual(t.fb.rec.opened.at(-1), { url: 'https://k8s.example/net', disposition: d });
  }
});

test('enter opens WayMark search', async () => {
  const t = setup(() => results(hit('Kubernetes networking', 'https://k8s.example/net')));
  await t.type('kube net');
  await t.omnibox.entered('kube net', 'newForegroundTab');
  assert.deepEqual(t.fb.rec.opened, [{ url: 'https://wm.example/pages?q=kube%20net', disposition: 'newForegroundTab' }]);
});

test('empty text opens pages', async () => {
  const t = setup(() => assert.fail('no request for empty text'));
  await t.type('   ');
  assert.equal(t.line(), 'Search your WayMark pages');
  assert.equal(t.clock.pending(), 0);
  await t.omnibox.entered('', 'currentTab');
  assert.deepEqual(t.fb.rec.opened, [{ url: 'https://wm.example/pages', disposition: 'currentTab' }]);
});

test('typed URL is searched, not opened', async () => {
  const t = setup(() => results(hit('Other', 'https://other.example/')));
  await t.type('https://k8s.example/net');
  await t.omnibox.entered('https://k8s.example/net', 'currentTab');
  assert.deepEqual(t.fb.rec.opened, [{ url: 'https://wm.example/pages?q=https%3A%2F%2Fk8s.example%2Fnet', disposition: 'currentTab' }]);
});

test('not set up', async () => {
  const t = setup(() => assert.fail('no request without settings'), { settings: false });
  await t.type('kube');
  assert.equal(t.line(), 'WayMark isn’t set up – press Enter to open its options');
  assert.deepEqual(t.last(), []);
  await t.omnibox.entered('kube', 'currentTab');
  assert.equal(t.fb.rec.optionsOpened, 1);
  assert.deepEqual(t.fb.rec.opened, []);
});

test('key rejected', async () => {
  const t = setup(() => ({ status: 401, body: { error: 'unauthorized' } }));
  await t.type('kube');
  assert.equal(t.line(), 'WayMark didn’t accept this browser’s device key – press Enter to open options');
  await t.omnibox.entered('kube', 'currentTab');
  assert.equal(t.fb.rec.optionsOpened, 1);
  // A key already rejected by sync skips the request.
  const u = setup(() => assert.fail('no request with a rejected key'));
  u.fb.store.set('state', { status: 'key-rejected' });
  await u.type('kube');
  assert.equal(u.line(), 'WayMark didn’t accept this browser’s device key – press Enter to open options');
});

test('unreachable and timeout', async () => {
  for (const a of ['network', { status: 502 }] as Answer[]) {
    const t = setup(() => a);
    await t.type('kube');
    assert.equal(t.line(), 'WayMark couldn’t be reached – press Enter to search in WayMark');
    assert.deepEqual(t.last(), []);
    await t.omnibox.entered('kube', 'currentTab');
    assert.deepEqual(t.fb.rec.opened, [{ url: 'https://wm.example/pages?q=kube', disposition: 'currentTab' }]);
  }
  // A server that never answers is given up on after the timeout (2 s).
  const t = setup(() => 'hang');
  const start = Date.now();
  t.fb.fire.omniboxChanged('kube');
  t.clock.flush();
  while (t.line() !== 'WayMark couldn’t be reached – press Enter to search in WayMark') {
    assert.ok(Date.now() - start < 5000, 'still waiting after 5 s');
    await new Promise((r) => setTimeout(r, 50));
  }
  assert.ok(Date.now() - start >= 1900, 'gave up before the timeout');
});

test('no matches', async () => {
  const t = setup(() => results());
  await t.type('zzzz');
  assert.equal(t.line(), 'No WayMark pages match “zzzz” – press Enter to search in WayMark');
  assert.deepEqual(t.last(), []);
  await t.omnibox.entered('zzzz', 'currentTab');
  assert.deepEqual(t.fb.rec.opened, [{ url: 'https://wm.example/pages?q=zzzz', disposition: 'currentTab' }]);
});

test('debounces typing', async () => {
  const t = setup(() => results());
  for (const prefix of ['k', 'ku', 'kub', 'kube', 'kuber', 'kubernetes']) t.fb.fire.omniboxChanged(prefix);
  assert.equal(t.clock.pending(), 1, 'one pending request after fast typing');
  assert.equal(t.fb.rec.defaults.at(-1), 'Searching WayMark for “kubernetes”…', 'the line updates at once');
  t.clock.flush();
  await settle();
  assert.deepEqual(t.queries, ['kubernetes']);
});

test('drops late answers', async () => {
  let release!: () => void;
  const gate = new Promise<void>((r) => { release = r; });
  const queries: string[] = [];
  const fb = fakeBrowser({
    fetch: (async (url: string) => {
      const q = new URL(url).searchParams.get('q')!;
      queries.push(q);
      if (q === 'kube') await gate; // "kube" answers late
      return Response.json({ results: [hit(`Result for ${q}`, `https://${q.replace(' ', '-')}.example/`)] });
    }) as unknown as typeof fetch,
  });
  fb.store.set('settings', { origin: 'https://wm.example', key: 'wm_k' });
  const clock = manualClock();
  wireOmnibox(fb.b, clock.schedule);
  fb.fire.omniboxChanged('kube');
  clock.flush();
  await settle();
  fb.fire.omniboxChanged('kube net');
  clock.flush();
  await settle();
  release();
  await settle();
  assert.deepEqual(queries, ['kube', 'kube net']);
  const shown = fb.rec.suggestions.flat().map((s) => s.content);
  assert.deepEqual(shown, ['https://kube-net.example/'], 'the kube results were never shown');
});

test('leaves sync state and badge alone', async () => {
  const t = setup(() => ({ status: 401 }));
  const state = { status: 'ok', synced: { at: '2026-12-30T12:00:00Z', version: 3 } };
  t.fb.store.set('state', state);
  await t.type('kube');
  await t.omnibox.entered('kube', 'currentTab');
  assert.deepEqual(t.fb.store.get('state'), state);
  assert.deepEqual([...t.fb.store.keys()].sort(), ['settings', 'state']);
  assert.deepEqual(t.fb.rec.badges, []);
});
