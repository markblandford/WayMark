import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-ignore: a plain .mjs module shared with build.mjs
import { manifests } from '../manifests.mjs';

const base = JSON.parse(readFileSync(join(import.meta.dirname, '..', 'manifest.json'), 'utf8'));

test('both browsers get the wm keyword and no new site or API access', () => {
  const m = manifests(base);
  for (const name of ['chromium', 'firefox']) {
    assert.deepEqual(m[name].omnibox, { keyword: 'wm' }, name);
    assert.deepEqual(m[name].permissions, ['bookmarks', 'storage', 'alarms'], name);
    assert.deepEqual(m[name].optional_host_permissions, ['https://*/*', 'http://localhost/*', 'http://127.0.0.1/*'], name);
    assert.equal(m[name].host_permissions, undefined, name);
  }
});

test('Firefox declares bookmarks and search terms as collected data', () => {
  assert.deepEqual(manifests(base).firefox.browser_specific_settings.gecko.data_collection_permissions, {
    required: ['bookmarksInfo', 'searchTerms'],
  });
});
