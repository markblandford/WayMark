# Proposal

## Why

WayMark's web app, popup and options page each have a small hand-written stylesheet: system defaults, plain tables, no dark mode in the web app, and text symbols (⚙ ✓ ✕) for icons. It works, but it looks unfinished, and nothing guarantees readable contrast. This is the last of four user-experience changes (popup, setup, removed pages, styling): one consistent, distinctive look across every surface, built on Open Props' design tokens and checked against WCAG 2.2 AA.

## What Changes

- **A calm, neutral base with colours that pop:**
  - **cyan** for actions and links: `cyan-9` for text and links, `cyan-8` for large text, fills and borders, and lighter cyans in dark mode;
  - **orange** for marks and highlights (search matches, active filters, the current page), never as text on light backgrounds.
- **The trail-stripe motif:** a short bright orange stripe, like a painted trail marker, marks the current page in the nav, active filters, search highlights and primary actions.
- **WCAG 2.2 AA contrast** for every text and background pairing in light and dark: 4.5:1 for normal text, and 3:1 for large text and UI parts (borders, focus rings, controls). An automated test computes them.
- **Light and dark modes follow the system setting,** in the web app, the popup and the options page.
- **Open Props tokens only** (colours, sizes, fonts, radii, shadows), pinned at 1.7.23 and copied into the repository. WayMark writes its own base styles in **one shared `waymark.css`**, served by the server and copied into the extension. There's no CDN.
- **The web app's inline `<style>` moves into that file,** and the security policy drops `'unsafe-inline'` for styles.
- **Icons:** a sprite of about 20 Lucide icons (ISC), copied in at a pinned version, coloured to match the text. Icons beside words are hidden from screen readers, and icon-only buttons have text labels. They replace ⚙, ✓ and ✕.
- **WayMark's own mark:** an orange trail stripe on a cyan post, drawn as one SVG. It becomes the extension's icons (16, 32, 48 and 128 px) and the web favicon, with its contrast checked.
- **Styling only:** no page is restructured. System fonts are used, and the popup keeps its 360 px width.

Out of scope:
- a manual light and dark switch;
- web fonts;
- restructuring pages;
- the Android share target.

## Capabilities

### New Capabilities

- `look-and-feel`: what users can rely on across WayMark's surfaces:
  - readable contrast in light and dark;
  - following the system's colour scheme;
  - accessible icons;
  - a visible keyboard focus;
  - styles and icons served by WayMark itself;
  - the app icon.

### Modified Capabilities

(none: existing behaviour is unchanged)

## Impact

- **New files:**
  - `internal/web/static/`: `open-props.css` (vendored tokens), `waymark.css`, `icons.svg` (the Lucide sprite), `waymark.svg` (the mark) and `favicon.svg`;
  - `extension/icons/*.png`, regenerated from the mark.
- **Server:**
  - `layout.html` links the stylesheets and favicon instead of the inline `<style>`;
  - templates use the icon sprite;
  - static routes for the new files;
  - the security policy drops `'unsafe-inline'` from `style-src`.
- **Extension:**
  - `build.mjs` copies the shared CSS and icons;
  - the popup and options HTML link `waymark.css` (`ui.css` is reduced to extension-only layout);
  - text symbols are replaced with icons.
- **Tooling:**
  - a contrast test (Go, reading the colour roles from `waymark.css`);
  - an icon script that renders the mark to PNGs using Playwright's Chromium, committed outputs, rerun when the mark changes;
  - a script that rebuilds the sprite from `lucide-static`.
- **Tests:**
  - the contrast test;
  - all existing Go, extension and Playwright tests;
  - a Playwright check that styles and icons load and that dark mode applies;
  - a manual visual run in Firefox and Chromium.
- **Docs:** `docs/development.md` gains "Look and feel".
