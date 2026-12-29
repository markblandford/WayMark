import { test } from 'node:test';
import assert from 'node:assert/strict';
import { originPattern, parseKey, parseServerUrl } from '../src/settings.ts';

test('accepts https and localhost http URLs', () => {
  assert.deepEqual(parseServerUrl('https://waymark.example.com'), { ok: true, value: 'https://waymark.example.com' });
  assert.deepEqual(parseServerUrl(' http://127.0.0.1:8080 '), { ok: true, value: 'http://127.0.0.1:8080' });
  assert.deepEqual(parseServerUrl('http://localhost:8080/'), { ok: true, value: 'http://localhost:8080' });
});

test('rejects insecure remote URLs', () => {
  const r = parseServerUrl('http://waymark.example.com');
  assert.equal(r.ok, false);
  assert.match(!r.ok ? r.error : '', /must use https/);
  assert.equal(parseServerUrl('ftp://waymark.example.com').ok, false);
  assert.equal(parseServerUrl('waymark.example.com').ok, false);
});

test('rejects malformed keys', () => {
  const good = 'wm_' + 'A'.repeat(43);
  assert.deepEqual(parseKey(` ${good} `), { ok: true, value: good });
  for (const bad of ['', 'wm_', 'xx_' + 'A'.repeat(43), 'wm_' + 'A'.repeat(42), 'wm_' + '!'.repeat(43)]) {
    const r = parseKey(bad);
    assert.equal(r.ok, false, bad);
    assert.match(!r.ok ? r.error : '', /not a WayMark device key/);
  }
});

test('stores the origin only', () => {
  assert.deepEqual(parseServerUrl('https://waymark.example.com/some/path?x=1#y'), { ok: true, value: 'https://waymark.example.com' });
  assert.equal(originPattern('http://127.0.0.1:8080'), 'http://127.0.0.1/*');
  assert.equal(originPattern('https://waymark.example.com'), 'https://waymark.example.com/*');
});
