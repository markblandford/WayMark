import { test } from 'node:test';
import assert from 'node:assert/strict';
import { beginSave, connectionMessage, testAndRemember, CONNECTED_KEY } from '../src/options-logic.ts';
import type { Settings } from '../src/settings.ts';

const KEY = 'wm_' + 'A'.repeat(43);

test('save requests the origin and stores nothing when declined', async () => {
  const requested: string[] = [];
  const saved: Settings[] = [];
  const declined = await beginSave('https://waymark.example.com', KEY, undefined,
    async (p) => { requested.push(p); return false; }, async (s) => { saved.push(s); });
  assert.deepEqual(requested, ['https://waymark.example.com/*']);
  assert.equal(declined.ok, false);
  assert.match(!declined.ok ? declined.error : '', /needs access.*Nothing was saved/);
  assert.deepEqual(saved, []);

  const granted = await beginSave('https://waymark.example.com', KEY, undefined, async () => true, async (s) => { saved.push(s); });
  assert.deepEqual(granted, { ok: true, message: 'Saved.' });
  assert.deepEqual(saved, [{ origin: 'https://waymark.example.com', key: KEY }]);
});

test('save asks for access synchronously and not at all when invalid', async () => {
  let asked = 0;
  const pending = beginSave('http://127.0.0.1:8080', KEY, undefined, async () => { asked++; return true; }, async () => {});
  assert.equal(asked, 1, 'requestOrigin was called before beginSave returned');
  await pending;

  asked = 0;
  const bad = await beginSave('http://waymark.example.com', KEY, undefined, async () => { asked++; return true; }, async () => {});
  assert.equal(asked, 0);
  assert.equal(bad.ok, false);
  const badKey = await beginSave('https://w.example', 'nope', undefined, async () => { asked++; return true; }, async () => {});
  assert.match(!badKey.ok ? badKey.error : '', /not a WayMark device key/);
  assert.equal(asked, 0);
});

test('an empty key field keeps the saved key', async () => {
  const saved: Settings[] = [];
  await beginSave('https://w.example', '  ', KEY, async () => true, async (s) => { saved.push(s); });
  assert.equal(saved[0]?.key, KEY);
});

test('test connection messages', () => {
  assert.deepEqual(connectionMessage({ kind: 'ok', value: { id: 1, email: 'you@example.com' } }, 'https://w.example'),
    { ok: true, text: 'Connected as you@example.com' });
  assert.match(connectionMessage({ kind: 'unauthorized' }, 'https://w.example').text, /not accepted.*Devices page/);
  assert.deepEqual(connectionMessage({ kind: 'unauthorized', inboxOnly: true }, 'https://w.example'), {
    ok: false,
    text: 'This key can only save to the Inbox (for a phone Shortcut). Create a Full key on the Devices page for this browser.',
  });
  assert.equal(connectionMessage({ kind: 'unreachable', message: "Couldn't reach https://w.example." }, 'https://w.example').text,
    "Couldn't reach https://w.example. (tried https://w.example)");
});

test('a successful test is remembered for that server; a failure forgets it', async () => {
  const store = new Map<string, unknown>();
  const storage = { set: async (k: string, v: unknown) => { store.set(k, v); }, remove: async (k: string) => { store.delete(k); } };
  const ok = await testAndRemember({ test: async () => ({ kind: 'ok', value: { id: 1, email: 'you@example.com' } }), storage }, 'https://wm.example');
  assert.deepEqual(ok, { ok: true, text: 'Connected as you@example.com' });
  assert.deepEqual(store.get(CONNECTED_KEY), { origin: 'https://wm.example', email: 'you@example.com' });
  const bad = await testAndRemember({ test: async () => ({ kind: 'unauthorized' }), storage }, 'https://wm.example');
  assert.equal(bad.ok, false);
  assert.equal(store.has(CONNECTED_KEY), false);
});
