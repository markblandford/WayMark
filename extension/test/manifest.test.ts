import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-ignore: a plain .mjs module shared with build.mjs
import { manifests } from '../manifests.mjs';

const base = JSON.parse(readFileSync(join(import.meta.dirname, '..', 'manifest.json'), 'utf8'));

test('both browsers: wm keyword, capture permissions without install warnings', () => {
  const m = manifests(base);
  for (const name of ['chromium', 'firefox']) {
    assert.deepEqual(m[name].omnibox, { keyword: 'wm' }, name);
    // activeTab and scripting show no warning; "tabs" would ("Read your browsing history").
    assert.deepEqual(m[name].permissions, ['bookmarks', 'storage', 'alarms', 'activeTab', 'scripting'], name);
    assert.ok(!m[name].permissions.includes('tabs'), name);
    // All-sites access stays optional: requested only by the automatic-capture switch.
    assert.deepEqual(m[name].optional_host_permissions, ['https://*/*', 'http://*/*', 'http://localhost/*', 'http://127.0.0.1/*'], name);
    assert.equal(m[name].host_permissions, undefined, name);
  }
});

test('Firefox declares bookmarks and search terms as collected data', () => {
  assert.deepEqual(manifests(base).firefox.browser_specific_settings.gecko.data_collection_permissions, {
    required: ['bookmarksInfo', 'searchTerms'],
  });
});
