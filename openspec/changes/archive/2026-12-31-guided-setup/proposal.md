# Proposal

## Why

Connecting a browser to WayMark takes five steps, but the options page shows them as an unordered form, a tip and a separate Sync section at the bottom. The first sync, the step that actually connects the browser's bookmarks to WayMark, is easy to miss. And when WayMark already has bookmarks, the first sync asks you to choose between "Use WayMark's bookmarks" and "Keep this browser's" with nothing to go on. This is the second of four user-experience changes (popup, setup, kept pages, styling).

## What Changes

- **Numbered setup steps on the options page.** Each step unlocks when the one before is done and gets a ✓. The steps are:
  1. **Server address.**
  2. **Create a device key:** a link to the server's Devices page, suggesting the browser's name for the key.
  3. **Paste the key and save:** the browser asks for access to the server, then the connection is **tested automatically**.
  4. **Turn off the browser's own bookmark sync:** a "Done" checkbox. WayMark can't check it, so it doesn't block step 5.
  5. **First sync.**
- **The first-sync step shows both sides before anything happens:**
  - WayMark's bookmark count, and when and from where it last changed (a device's name, an Inbox save, or a restore);
  - this browser's bookmark count.

  It suggests **Use WayMark's bookmarks** when this browser has fewer than half as many bookmarks as WayMark, and suggests neither otherwise. It says what each choice does. Then **Start first sync**. When WayMark has nothing yet, or both sides are the same, the step says so and starting just does the obvious.
- **After setup** the steps fold away. The page starts with "Set up ✓ Connected to ⟨server⟩ as ⟨email⟩", followed by the connection settings, **Capture** and **Sync**.
- **Changing the server address** starts the steps again from step 3, since a different server needs a new key and a new first sync. Changing only the key re-runs the connection test.
- **On install,** the options page opens by itself.
- **Server:** `GET /api/ext/tree` gains `"current": {"bookmarks", "folders", "createdAt", "from"}`, describing the current version. It's an additive field.

Out of scope:
- the popup (done);
- kept pages in the web view;
- styling (the last change).

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `extension-setup`:
  - adds "Guided setup steps" and "Options open on install";
  - "Test the connection" also runs by itself after saving.
- `bookmark-sync`:
  - adds "First sync shows both sides first" (the preview and the suggestion);
  - "Recommend turning off the browser's bookmark sync" becomes a setup step with a checkbox.

## Impact

- **Server:**
  - `internal/web/tree_api.go` adds the current version's summary to `GET /api/ext/tree`, using the existing version metadata (bookmark and folder counts, date, device, Inbox and restore origins);
  - test updates.
- **Extension:**
  - `options.html`, `options.ts` and `options-logic.ts` are restructured into steps;
  - a new browser-free `setup.ts` holds the step states and the first-sync suggestion;
  - `background.ts` opens the options page on install;
  - `api.ts` gets the `current` field;
  - no new permissions (`runtime.onInstalled` needs none).
- **Tests:**
  - `node:test` for the step states and suggestions;
  - Playwright: setup from scratch to a first sync with the preview shown;
  - updated Firefox checklist setup steps.
- **Docs:** `docs/extension.md` "Setting up" and "First sync", `docs/sync-api.md` (the `current` field), and the Firefox checklist.
