import { test } from 'node:test';
import assert from 'node:assert/strict';
import { urlKey } from '../src/urlkey.ts';

// Measured in Chromium: chrome.bookmarks.create(url) stored these.
const chromium: [string, string][] = [
  ['https://Example.com', 'https://example.com/'],
  ['https://example.com', 'https://example.com/'],
  ['HTTPS://EXAMPLE.COM/Path', 'https://example.com/Path'],
  ['https://example.com:443/a', 'https://example.com/a'],
  ['https://bücher.example/', 'https://xn--bcher-kva.example/'],
  ['https://example.com/a b', 'https://example.com/a%20b'],
  ['javascript:alert("hi there")', 'javascript:alert("hi there")'],
  ['place:sort=8&maxResults=10', 'place:sort=8&maxResults=10'],
  ['about:config', 'chrome://config/'],
  ['file:///home/x/a b.html', 'file:///home/x/a%20b.html'],
  ['https://example.com/#', 'https://example.com/#'],
  ['http://example.com/?', 'http://example.com/?'],
  ['https://user@example.com/', 'https://user@example.com/'],
  ['chrome://settings', 'chrome://settings/'],
  [' https://example.com/spaced ', 'https://example.com/spaced'],
];

test("the key of an address is Chromium's stored form, and the same for both", () => {
  for (const [given, stored] of chromium) {
    assert.equal(urlKey(given), urlKey(stored), `${given} and ${stored} are the same address`);
    assert.equal(urlKey(stored), stored, `${stored} is its own key`);
  }
});

test('about:blank is kept, as Chromium keeps it (WayMark\'s separator stand-in)', () => {
  assert.equal(urlKey('about:blank#waymark-separator'), 'about:blank#waymark-separator');
  assert.equal(urlKey('about:blank'), 'about:blank');
  assert.equal(urlKey('about:srcdoc'), 'about:srcdoc');
});

test('different addresses have different keys', () => {
  assert.notEqual(urlKey('https://example.com/a'), urlKey('https://example.com/b'));
  assert.notEqual(urlKey('https://example.com/Path'), urlKey('https://example.com/path'), 'paths are case-sensitive');
  assert.notEqual(urlKey('about:config'), urlKey('about:preferences'));
});

test('addresses that do not parse are kept, trimmed', () => {
  assert.equal(urlKey('not a url'), 'not a url');
  assert.equal(urlKey('  '), '');
  assert.equal(urlKey(''), '');
});
