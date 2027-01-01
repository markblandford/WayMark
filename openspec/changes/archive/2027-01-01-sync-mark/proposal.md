# Proposal

## Why

WayMark's mark, a cyan trail post with an orange stripe, doesn't say what WayMark does. The new mark is a bookmark ribbon carrying a sync loop: bookmarks that stay in sync. It was chosen from drawn options (option B2, with a simpler small version) compared at real icon sizes.

## What Changes

- **Two drawings of one mark,** in the same colours as now (cyan-11, orange-5, gray-0):
  - **the full mark** (`waymark.svg`), for 48 px and up: a cyan bookmark ribbon with a light outline, carrying a two-arrow sync loop, one arrow orange and one light;
  - **the small mark** (`waymark-small.svg`), for 16 and 32 px: the same ribbon with a single bold orange loop arrow, because two arrows blur together at toolbar size.
- **Where each is used:**
  - small: the extension's 16 and 32 px toolbar icons, the web app's tab icon (favicon), and the logo beside "WayMark" in the web app's navigation and the extension's popup and options headers (all drawn at 16 to 28 px);
  - full: the extension's 48 and 128 px icons (the browser's extensions page) and the web app icons at 192 and 512 px, including the maskable one for Android.
- **`e2e/scripts/render-icons.mjs`** renders each PNG from the right drawing, and fits the ribbon inside Android's safe zone for the maskable icon.
- **The contrast test** also checks that both drawings use only the mark's checked colours.
- **Docs** describe the new mark and its two drawings.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `look-and-feel`: "WayMark's mark" describes the bookmark ribbon with a sync loop, drawn in full at large sizes and simplified at 16 and 32 px.

## Impact

- **Files:** `internal/web/static/waymark.svg` (redrawn), new `internal/web/static/waymark-small.svg`; regenerated `extension/icons/icon-{16,32,48,128}.png` and `internal/web/static/icon-{192,512}.png` and `icon-maskable-512.png`.
- **Server:** a route for `/static/waymark-small.svg`; `layout.html` uses it for the favicon and the navigation logo.
- **Extension:** `build.mjs` copies both drawings; the popup and options headers use the small one.
- **Tests:** `TestStatic_StylesAndIcons` (the new file), the contrast test (colours used by both drawings), the manifest test (icon files exist, as now), and checking the rendered icons by eye.
- **Docs:** `docs/development.md` (files table and the toolbar icons), `docs/android.md` (the mark's description).
- **No changes** to behaviour, the database or the API.
