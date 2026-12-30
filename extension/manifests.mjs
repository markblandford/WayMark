// The per-browser manifests, built from manifest.json. Shared by build.mjs
// and test/manifest.test.ts.
export function manifests(base, { e2e = false } = {}) {
  const targets = {
    chromium: { ...base, background: { service_worker: 'background.js', type: 'module' } },
    firefox: {
      ...base,
      background: { scripts: ['background.js'], type: 'module' },
      browser_specific_settings: {
        gecko: {
          id: 'waymark@waymark.invalid', // placeholder until the add-on is signed
          strict_min_version: '142.0',
          // Bookmarks are synced to the user's server; typed address-bar
          // searches (the "wm" keyword) are sent to it too.
          data_collection_permissions: { required: ['bookmarksInfo', 'searchTerms'] },
        },
      },
    },
  };
  if (e2e) {
    // Test build only: pre-granted access to the e2e server, and to all sites
    // in place of the toolbar click (activeTab) a test can't make.
    targets['chromium-e2e'] = { ...targets.chromium, host_permissions: ['<all_urls>'] };
  }
  return targets;
}
