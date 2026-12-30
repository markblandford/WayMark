import { test } from 'node:test';
import assert from 'node:assert/strict';
import { makeAutoCapture, turnOff, turnOn, ALL_SITES, AUTO_SETTING, SETTLE_MS, type AutoDeps } from '../src/autocapture.ts';
import type { TabInfo } from '../src/browser.ts';
import { fakeBrowser } from './fake-browser.ts';

const tab: TabInfo = { id: 1, windowId: 9, url: 'https://a.example/post', title: 'Post', incognito: false, active: true };

function setup(over: Partial<AutoDeps> = {}) {
  const calls: string[] = [];
  const tabs = new Map<number, TabInfo>([[tab.id, tab]]);
  const d: AutoDeps = {
    enabled: async () => true,
    focusedWindowId: async () => 9,
    isBookmarked: async (url) => { calls.push('bookmarked? ' + url); return true; },
    needed: async (url) => { calls.push('needed? ' + url); return 'yes'; },
    getTab: async (id) => tabs.get(id),
    capture: async (t) => { calls.push('capture ' + t.url); return { kind: 'ok', pageId: 1 }; },
    delay: async (ms) => { calls.push('wait ' + ms); },
    ...over,
  };
  return { auto: makeAutoCapture(d), calls, tabs };
}

test('captures a bookmarked page once, after letting it render', async () => {
  const { auto, calls } = setup();
  assert.equal(await auto.loaded(tab), 'captured');
  assert.deepEqual(calls, ['bookmarked? https://a.example/post', 'needed? https://a.example/post', `wait ${SETTLE_MS}`, 'capture https://a.example/post']);
  calls.length = 0;
  assert.equal(await auto.loaded(tab), 'skipped', 'asked once per session');
  assert.deepEqual(calls, ['bookmarked? https://a.example/post']);
});

test('never asks the server about unbookmarked or private pages', async () => {
  const notBookmarked = setup({ isBookmarked: async () => false });
  assert.equal(await notBookmarked.auto.loaded(tab), 'skipped');
  assert.ok(!notBookmarked.calls.some((c) => c.startsWith('needed?')));
  for (const t of [{ ...tab, incognito: true }, { ...tab, url: 'about:blank' }, { ...tab, url: 'file:///x.html' }, { ...tab, url: undefined }, { ...tab, active: false }]) {
    const s = setup();
    assert.equal(await s.auto.loaded(t), 'skipped');
    assert.deepEqual(s.calls, [], JSON.stringify(t));
  }
});

test('skips when off, unfocused, or not needed', async () => {
  for (const over of [{ enabled: async () => false }, { focusedWindowId: async () => 4 }, { focusedWindowId: async () => undefined }]) {
    const s = setup(over as Partial<AutoDeps>);
    assert.equal(await s.auto.loaded(tab), 'skipped');
    assert.ok(!s.calls.some((c) => c.startsWith('needed?') || c.startsWith('capture')));
  }
  const notNeeded = setup({ needed: async (url) => { notNeeded.calls.push('needed? ' + url); return 'no'; } });
  assert.equal(await notNeeded.auto.loaded(tab), 'skipped');
  assert.ok(!notNeeded.calls.some((c) => c.startsWith('capture')));
  notNeeded.calls.length = 0;
  await notNeeded.auto.loaded(tab);
  assert.deepEqual(notNeeded.calls, ['bookmarked? https://a.example/post'], 'not asked again this session');
});

test('a bookmark the server does not know yet is asked about again next visit', async () => {
  let answer: 'yes' | 'no-page' = 'no-page'; // bookmarked here, not synced yet
  const s = setup({ needed: async () => answer });
  assert.equal(await s.auto.loaded(tab), 'skipped');
  answer = 'yes'; // the bookmark has synced since
  assert.equal(await s.auto.loaded(tab), 'captured');
});

test('re-checks the tab after waiting, and aborts if it changed', async () => {
  // The tab navigates away during the wait.
  const moved = setup({ delay: async () => { moved.tabs.set(tab.id, { ...tab, url: 'https://other.example/' }); } });
  assert.equal(await moved.auto.loaded(tab), 'skipped');
  assert.ok(!moved.calls.some((c) => c.startsWith('capture')));
  // Back on the page later: asked again, since nothing was captured.
  moved.tabs.set(tab.id, tab);
  const again = await makeAutoCapture({
    enabled: async () => true, focusedWindowId: async () => 9, isBookmarked: async () => true, needed: async () => 'yes',
    getTab: async () => tab, capture: async () => ({ kind: 'ok', pageId: 1 }), delay: async () => {},
  }).loaded(tab);
  assert.equal(again, 'captured');
  const hidden = setup({ delay: async () => { hidden.tabs.set(tab.id, { ...tab, active: false }); } });
  assert.equal(await hidden.auto.loaded(tab), 'skipped');
});

test('one capture at a time; failures are retried on the next visit', async () => {
  let release!: () => void;
  const gate = new Promise<void>((r) => { release = r; });
  const s = setup({ delay: async () => gate });
  const first = s.auto.loaded(tab);
  assert.equal(await s.auto.loaded({ ...tab, id: 2, url: 'https://b.example/' }), 'skipped', 'dropped while one runs');
  release();
  assert.equal(await first, 'captured');

  let fail = true;
  const f = setup({ capture: async () => (fail ? { kind: 'failed', message: 'down' } : { kind: 'ok', pageId: 1 }) });
  assert.equal(await f.auto.loaded(tab), 'failed');
  fail = false;
  assert.equal(await f.auto.loaded(tab), 'captured', 'tried again');
  const nn = setup({ capture: async () => ({ kind: 'failed', message: 'not needed', notNeeded: true }) });
  await nn.auto.loaded(tab);
  nn.calls.length = 0;
  assert.equal(await nn.auto.loaded(tab), 'skipped', 'a 409 is not retried this session');
});

test('switch on: stored only when access is granted', async () => {
  const fb = fakeBrowser();
  fb.env.grant = false;
  const declined = await turnOn(fb.b, fb.b.requestOrigins(ALL_SITES));
  assert.equal(declined.on, false);
  assert.match(declined.message!, /needs access to all sites/);
  assert.equal(fb.store.get(AUTO_SETTING), undefined);
  fb.env.grant = true;
  assert.equal((await turnOn(fb.b, fb.b.requestOrigins(ALL_SITES))).on, true);
  assert.equal(fb.store.get(AUTO_SETTING), true);
  assert.ok(await fb.b.hasOrigins(ALL_SITES));
});

test('switch off: gives back all-sites access and checks the server access', async () => {
  const fb = fakeBrowser();
  fb.store.set('settings', { origin: 'https://wm.example', key: 'wm_k' });
  fb.env.origins.add('https://wm.example/*');
  await turnOn(fb.b, fb.b.requestOrigins(ALL_SITES));
  const off = await turnOff(fb.b);
  assert.deepEqual({ on: off.on, lost: off.serverAccessLost }, { on: false, lost: undefined });
  assert.equal(fb.store.get(AUTO_SETTING), false);
  assert.ok(!(await fb.b.hasOrigins(['https://*/*'])));
  // A browser that also drops the server's access when removing https://*/*.
  fb.env.origins.add('https://*/*');
  fb.b.removeOrigins = async (o) => { o.forEach((x) => fb.env.origins.delete(x)); fb.env.origins.delete('https://wm.example/*'); return true; };
  const lost = await turnOff(fb.b);
  assert.equal(lost.serverAccessLost, true);
  assert.match(lost.message!, /allow it again/);
});
