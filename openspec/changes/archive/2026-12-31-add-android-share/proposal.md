# Proposal

## Why

There's no way to save a page to WayMark from an Android phone. The Add bookmark page and the WayMark Inbox already exist, but Android's share sheet can't reach them. Installing WayMark as a web app with a share target puts "WayMark" in the share sheet of every Android app, so saving from a phone is two taps: Share, then Save to Inbox.

## What Changes

- **A web app manifest** at `/manifest.webmanifest`:
  - name WayMark, standalone display, start address `/pages`;
  - icons drawn from WayMark's mark at 192 and 512 px, plus a maskable 512 px icon;
  - a `share_target` that opens `/add` with the shared `title`, `text` and `url` (GET).
- **The layout links the manifest with `crossorigin="use-credentials"`,** so the browser sends the Cloudflare Access session with the request and Access lets it through. Nothing becomes public.
- **No service worker.** Chrome on Android installs from its menu without one (since Chrome 108). A minimal pass-through service worker is the fallback only if the manual check shows WayMark installed but missing from the share sheet.
- **`/add` finds the address in shared text:** it uses `url` when it's given, otherwise the first `http(s)` address in `text`. The rest of the text becomes the title when no title was shared. As now, nothing is saved until the user taps **Save to Inbox**, and the existing "already in your Inbox" and "also bookmarked in" messages apply.
- **Phone layout** for the pages a share touches: the Add bookmark form, its confirmation, and the nav above them at phone width (360 px), with no sideways scrolling and controls large enough to tap.
- **Docs:**
  - installing WayMark on Android from Chrome's menu, and sharing to it;
  - what happens when the Access session has expired;
  - if installing fails, the last resort: an Access bypass for the manifest and icon paths only. That also needs WayMark to serve those two paths without a token, which isn't part of this change.

Out of scope:
- an iOS Shortcut;
- a phone pass over every web page;
- offline use.

## Capabilities

### New Capabilities

- `share-target`: installing WayMark as an app on Android, receiving shares into the Add bookmark form, and the phone layout of that form.

### Modified Capabilities

(none: the Inbox's save behaviour and its pre-filled form are unchanged; finding an address in shared text is part of `share-target`)

## Impact

- **Server:**
  - a `GET /manifest.webmanifest` route (`application/manifest+json`), behind Access like every other web route;
  - the 192, 512 and maskable PNG icons served from `internal/web/static/`;
  - `layout.html` links the manifest and a `theme-color`;
  - `addPage` reads `text` and extracts the address and title.
- **Styles:** phone-width rules in `waymark.css` for the nav and the Add bookmark form.
- **Tooling:** `e2e/scripts/render-icons.mjs` also writes the web app icons (including a maskable one with safe-zone padding).
- **Tests:** Go tests for the manifest, the link, and finding the address and title; a Playwright test that opens `/add` the way a share does, at phone size; a manual check on an Android phone.
- **Docs:** a new `docs/android.md`, linked from `docs/inbox.md`.
- **No changes** to the database, the extension or the API.
