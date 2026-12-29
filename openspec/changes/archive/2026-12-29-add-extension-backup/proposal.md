# Proposal

## Why

The server can now store and version bookmark trees, but nothing sends it a real browser's bookmarks. A browser extension is the only way to read native bookmarks. Starting with a **read-only, one-way backup** gives immediate value (every change to the browser's bookmarks lands in WayMark's history) without any risk to the browser's own bookmarks. It also settles the extension toolchain and the browser-to-neutral mapping before the riskier change that writes bookmarks.

## What Changes

- New browser extension in `/extension`: TypeScript, Manifest V3, one codebase built for Chromium and Firefox.
- **Options page:**
  - enter the WayMark server URL and a device key, granting access to that server only;
  - a "Test connection" button that shows which account the key belongs to.
- **Backup:**
  - reads the browser's native bookmark tree and maps it onto WayMark's neutral roots;
  - pushes it with the last known version as the base;
  - runs after bookmark changes (debounced) and when the user chooses "Back up now". There are no timed or start-up backups.
  - It **never changes the browser's bookmarks.**
- **Conflicts:** a stale-base answer (409) pauses backup. The extension shows why and offers "Back up this browser anyway", which pushes on top of the server's current version. A first install against a server that already has bookmarks behaves the same way.
- **Status:** the popup and options page show:
  - the last backup time, the version and the counts;
  - the paused or error state, also shown as a badge on the toolbar icon.
- Out of scope:
  - applying the server's tree to the browser;
  - the first-sync prompt and its saved-but-not-current snapshot;
  - the WayMark Inbox;
  - publishing to the browser stores, and Firefox signing.

## Capabilities

### New Capabilities

- `extension-setup`: connecting an extension install to a WayMark server with a device key: settings, access to the server, and checking the connection.
- `bookmark-backup`: reading the browser's bookmarks, mapping them to the neutral format, pushing them, and reporting backup status, including pausing on conflicts.

### Modified Capabilities

None. The extension uses `device-api-keys` and `tree-sync` exactly as specified, and the server code doesn't change.

## Impact

- **New code:**
  - `/extension`: TypeScript sources, manifest template, options and popup pages, icons;
  - a small Node build script that writes `dist/chromium` and `dist/firefox`;
  - `node:test` tests.
- **New dev dependencies, all in `/extension`:**
  - `typescript`, to compile;
  - `@types/chrome`, for typed browser APIs;
  - `web-ext`, Mozilla's tool to run and lint the Firefox build.

  None of them ship in the extension. There's no bundler and no polyfill: both browsers support the promise-based `chrome.*` APIs in Manifest V3.
- **Tests:**
  - `node:test` for extension logic;
  - a Playwright journey that loads the Chromium build;
  - a manual Firefox checklist using `web-ext run`.
- **Docs:**
  - new `docs/extension.md`, covering installing and using the extension;
  - new `docs/extension-firefox-checklist.md`;
  - an extension section in `docs/development.md`;
  - `docs/devices.md`, which links to the extension setup;
  - links from `README.md`.
- **Distribution:** Chromium browsers can load the unpacked build permanently. Release versions of Firefox only allow unsigned extensions as temporary add-ons, which are removed on restart. Signing is a later change.
