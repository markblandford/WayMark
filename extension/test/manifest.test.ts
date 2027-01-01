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

test('the toolbar icons exist, drawn from the WayMark mark', async () => {
  const { existsSync } = await import('node:fs');
  for (const [size, path] of Object.entries(base.icons as Record<string, string>)) {
    assert.ok(existsSync(join(import.meta.dirname, '..', path)), `icon ${size}: ${path}`);
  }
});

test('popup and options: icons hidden from screen readers, icon-only buttons labelled', () => {
  for (const page of ['popup.html', 'options.html']) {
    const html = readFileSync(join(import.meta.dirname, '..', 'src', page), 'utf8');
    for (const svg of html.match(/<svg[^>]*>/g) ?? []) {
      assert.match(svg, /aria-hidden="true"/, `${page}: ${svg}`);
    }
    for (const [whole, attrs, inner] of html.matchAll(/<(?:a|button)\b([^>]*)>([\s\S]*?)<\/(?:a|button)>/g)) {
      const text = inner!.replace(/<[^>]+>/g, '').trim();
      if (!text && inner!.includes('<svg')) assert.match(attrs!, /aria-label=/, `${page}: icon-only control without a label: ${whole}`);
    }
    assert.doesNotMatch(html, /[⚙✓✕]/, `${page} still uses a text symbol`);
  }
});

test('Firefox: the signed add-on ID and its update address; Chromium has neither', () => {
  const m = manifests(base);
  const gecko = m.firefox.browser_specific_settings.gecko;
  assert.equal(gecko.id, 'waymark@blandford.dev');
  assert.equal(gecko.update_url, 'https://github.com/markblandford/WayMark/releases/latest/download/updates.json');
  assert.equal(gecko.strict_min_version, '142.0');
  for (const name of ['chromium', 'chromium-e2e']) {
    const mm = manifests(base, { e2e: true })[name];
    assert.equal(mm.browser_specific_settings, undefined, name);
  }
});
