import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { join } from 'node:path';
import vm from 'node:vm';

// Runs the real src/page.ts as the browser would (a plain script), with a
// fake window, document and extension runtime.
function load(hello: unknown, syncReply: unknown = { status: 'ok' }) {
  const sent: unknown[] = [];
  const posted: unknown[] = [];
  const events: string[] = [];
  const listeners: ((e: unknown) => void)[] = [];
  const window = {
    addEventListener: (_t: string, f: (e: unknown) => void) => { listeners.push(f); },
    postMessage: (data: unknown, origin: string) => { posted.push({ data, origin }); },
  };
  const ctx = {
    window,
    location: { origin: 'https://wm.example' },
    document: {
      documentElement: { dataset: {} as Record<string, string> },
      dispatchEvent: (e: { type: string }) => { events.push(e.type); },
    },
    Event: class { type: string; constructor(type: string) { this.type = type; } },
    chrome: {
      runtime: {
        sendMessage: async (m: { type: string }) => { sent.push(m); return m.type === 'page-hello' ? hello : syncReply; },
      },
    },
  };
  const src = stripTypeScriptTypes(readFileSync(join(import.meta.dirname, '..', 'src', 'page.ts'), 'utf8'));
  vm.runInNewContext(src, ctx);
  const tick = () => new Promise((r) => setTimeout(r, 0));
  const fromPage = async (data: unknown, source: unknown = window, origin = 'https://wm.example') => {
    listeners.forEach((f) => f({ data, source, origin }));
    await tick();
  };
  // Objects made inside the sandbox have its prototypes: compare plain copies.
  const plain = <T>(x: T): T => JSON.parse(JSON.stringify(x));
  return { ctx, get sent() { return plain(sent); }, get posted() { return plain(posted); }, events, listeners, tick, fromPage, window };
}

test('on the configured server: marks the page and forwards a sync request', async () => {
  const p = load({ ok: true }, { status: 'choice', reason: 'conflict', message: undefined, secret: 'wm_key' });
  await p.tick();
  assert.equal(p.ctx.document.documentElement.dataset.waymarkExtension, '1');
  assert.deepEqual(p.events, ['waymark-extension']);
  await p.fromPage({ waymark: 'sync-request' });
  assert.deepEqual(p.sent, [{ type: 'page-hello' }, { type: 'sync-now' }]);
  // Only the status fields go back to the page.
  assert.deepEqual(p.posted, [{ data: { waymark: 'sync-result', status: 'choice', reason: 'conflict' }, origin: 'https://wm.example' }]);
});

test('elsewhere: no marker, nothing forwarded', async () => {
  const p = load({ error: 'not allowed' });
  await p.tick();
  assert.equal(p.ctx.document.documentElement.dataset.waymarkExtension, undefined);
  assert.equal(p.listeners.length, 0);
});

test('only an exact sync request from the page itself is forwarded', async () => {
  const p = load({ ok: true });
  await p.tick();
  await p.fromPage({ waymark: 'sync-request', extra: 1 });
  await p.fromPage({ waymark: 'save-settings' });
  await p.fromPage({ type: 'sync-now' });
  await p.fromPage('sync-request');
  await p.fromPage({ waymark: 'sync-request' }, {}); // from another frame
  await p.fromPage({ waymark: 'sync-request' }, p.window, 'https://evil.example');
  assert.deepEqual(p.sent, [{ type: 'page-hello' }], 'nothing but the hello reached the extension');
  assert.deepEqual(p.posted, []);
});

test('a failed sync is reported as an error', async () => {
  const p = load({ ok: true });
  p.ctx.chrome.runtime.sendMessage = async (m: { type: string }) => {
    if (m.type === 'page-hello') return { ok: true };
    throw new Error('extension reloaded');
  };
  await p.tick();
  await p.fromPage({ waymark: 'sync-request' });
  assert.deepEqual(p.posted, [{ data: { waymark: 'sync-result', status: 'error' }, origin: 'https://wm.example' }]);
});
