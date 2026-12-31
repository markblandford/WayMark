import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fakeBrowser, fakeTreeApi } from './fake-browser.ts';
import { wire } from '../src/triggers.ts';
import { popupCapture, type CaptureReply } from '../src/capture-actions.ts';
import type { TabInfo } from '../src/browser.ts';

const tab: TabInfo = { id: 5, windowId: 2, url: 'https://a.example/article', title: 'An article', incognito: false, active: true };

/** A server with the tree API, the Inbox and captures; inbox/capture answers can be changed. */
function server() {
  const tree = fakeTreeApi();
  const log: string[] = [];
  const answers = { inbox: 201 as number | 'down', capture: 201 as number | 'down', captureAfterPush: false };
  let pushed = false;
  const f = (async (url: string, init: RequestInit) => {
    const path = new URL(url).pathname;
    if (path === '/api/ext/inbox') {
      log.push('inbox ' + JSON.parse(String(init.body)).url);
      if (answers.inbox === 'down') throw new TypeError('fetch failed');
      return Response.json(answers.inbox === 201 ? { added: true, version: 2, alsoIn: [] } : { error: 'bad' }, { status: answers.inbox });
    }
    if (path === '/api/ext/captures') {
      const form = init.body as FormData;
      log.push(`capture ${form.get('kind')} ${form.get('url')}`);
      if (answers.capture === 'down') throw new TypeError('fetch failed');
      if (answers.captureAfterPush && !pushed) {
        return Response.json({ error: 'no page for this address: bookmark it first' }, { status: 404 });
      }
      return Response.json(answers.capture === 201 ? { pageId: 12, kind: 'click' } : { error: 'no page for this address: bookmark it first' }, { status: answers.capture });
    }
    log.push(`${init.method ?? 'GET'} ${path}`);
    if (init.method === 'PUT') pushed = true;
    return tree.fetch(url, init);
  }) as unknown as typeof fetch;
  return { f, log, answers };
}

function setup() {
  const srv = server();
  const fb = fakeBrowser({ fetch: srv.f });
  fb.store.set('settings', { origin: 'https://wm.example', key: 'wm_k' });
  fb.env.tabs.set(tab.id, tab);
  wire(fb.b);
  const capture = (save: boolean) => fb.send({ type: 'capture', tabId: tab.id, save }) as Promise<CaptureReply>;
  return { fb, srv, capture };
}

const settle = async () => { for (let i = 0; i < 20; i++) await new Promise((r) => setImmediate(r)); };

test('popup offers Save page, Update page, waits for loading pages, or explains', () => {
  assert.deepEqual(popupCapture(tab, false), { state: 'ready', label: 'Save page', save: true });
  assert.deepEqual(popupCapture(tab, true), { state: 'ready', label: 'Update page', save: false });
  for (const url of ['chrome://settings', 'about:addons', 'file:///home/me/a.html', undefined]) {
    assert.deepEqual(popupCapture({ ...tab, url }, false), { state: 'unavailable', note: 'Pages like this can’t be captured.' }, String(url));
  }
  assert.deepEqual(popupCapture(undefined, false), { state: 'unavailable', note: 'Pages like this can’t be captured.' });
  // Opened while a new page is still loading: its address isn't known yet.
  assert.deepEqual(popupCapture({ ...tab, url: 'about:blank', loading: true }, false), { state: 'waiting' });
  assert.deepEqual(popupCapture({ ...tab, loading: true }, false), { state: 'ready', label: 'Save page', save: true });
});

test('the popup puts this page first, then the note, then sync', async () => {
  const { readFileSync } = await import('node:fs');
  const html = readFileSync(new URL('../src/popup.html', import.meta.url), 'utf8');
  const at = (re: RegExp) => html.search(re);
  assert.ok(at(/<section id="page"/) > 0, 'page section');
  assert.ok(at(/<section id="page"/) < at(/<section id="note-section"/), 'page before note');
  assert.ok(at(/<section id="note-section"/) < at(/<details id="sync">/), 'note before sync');
  assert.match(html, /id="capture-btn" class="primary" disabled>Checking this page…</);
  assert.match(html, /id="open-options" class="icon-button" aria-label="Options"/);
  assert.doesNotMatch(html, /<textarea/, 'no editor in the popup');
});


test('Save page: Inbox first, then the capture, then a sync', async () => {
  const { srv, capture } = setup();
  assert.deepEqual(await capture(true), { kind: 'ok', link: 'https://wm.example/pages/12', saved: true });
  await settle();
  assert.deepEqual(srv.log.slice(0, 2), ['inbox https://a.example/article', 'capture click https://a.example/article']);
  assert.ok(srv.log.some((l) => l === 'GET /api/ext/tree'), 'a sync ran');
});

test('Update page captures without the Inbox', async () => {
  const { srv, capture } = setup();
  assert.deepEqual(await capture(false), { kind: 'ok', link: 'https://wm.example/pages/12', saved: false });
  assert.deepEqual(srv.log, ['capture click https://a.example/article']);
});

test('Update page on a bookmark not synced yet: syncs, then captures', async () => {
  const { fb, srv, capture } = setup();
  srv.answers.captureAfterPush = true; // the server has no page until this browser pushes
  await fb.bookmarks.create({ parentId: '1', title: 'An article', url: tab.url });
  assert.deepEqual(await capture(false), { kind: 'ok', link: 'https://wm.example/pages/12', saved: false });
  assert.equal(srv.log.filter((l) => l.startsWith('capture')).length, 2, 'captured, synced, captured again');
  assert.ok(srv.log.includes('PUT /api/ext/tree'), 'the new bookmark was pushed');
  assert.ok(srv.log.indexOf('PUT /api/ext/tree') < srv.log.lastIndexOf('capture click https://a.example/article'));
});

test('nothing half-saved when the server is unreachable', async () => {
  const { srv, capture } = setup();
  srv.answers.inbox = 'down';
  const r = await capture(true);
  assert.equal(r.kind, 'failed');
  assert.match((r as { message: string }).message, /^Not saved: Couldn't reach/);
  assert.deepEqual(srv.log, ['inbox https://a.example/article'], 'no capture sent without the bookmark');
});

test('saved but the capture failed: says to try Update page', async () => {
  const { srv, capture } = setup();
  srv.answers.capture = 'down';
  const r = await capture(true);
  assert.deepEqual({ kind: r.kind, savedOnly: (r as { savedOnly?: boolean }).savedOnly }, { kind: 'failed', savedOnly: true });
  assert.match((r as { message: string }).message, /Saved to the WayMark Inbox, but the capture failed: try Update page/);
});

test('not set up, or not a web page', async () => {
  const { fb, capture } = setup();
  fb.env.tabs.set(tab.id, { ...tab, url: 'chrome://settings' });
  assert.deepEqual(await capture(false), { kind: 'failed', message: 'This isn’t a web page.' });
  fb.store.delete('settings');
  assert.deepEqual(await capture(false), { kind: 'failed', message: 'Set up WayMark in the options first.' });
});
