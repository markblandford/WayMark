# Design

## Context

- **Web app styles:**
  - all in an inline `<style>` in `internal/web/templates/layout.html` (about 40 rules);
  - the security policy is `default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'`;
  - no template uses `style=` attributes;
  - `/static/search.js` is already served from `internal/web/static/` (embedded).
- **Extension styles:** `extension/src/ui.css` (`color-scheme: light dark`, system colours) is shared by the popup and the options page. `build.mjs` copies `src/*.css` and `icons/` into each `dist/`.
- **Icons today:**
  - text: ⚙ (popup Options), ✓ (setup steps, via CSS `content`), ✕ (filter chips);
  - `extension/icons/icon-*.png` are placeholders;
  - the web app has no favicon.
- **Tools:**
  - ImageMagick's SVG rendering is unreliable, and there's no `rsvg-convert`;
  - Playwright's Chromium is installed for e2e, and can render an SVG to PNG at any size.
- **Versions:** `open-props` is at 1.7.23, and `lucide-static` (ISC) at 1.98.0.

## Goals / Non-Goals

**Goals:**
- **One source of truth for colour:** role variables in `waymark.css`, checked by a test.
- **The same tokens and roles** across the web app and the extension.
- **Pinned, vendored assets** that are reproducible by a script.

**Non-Goals:**
- A manual theme switch.
- Web fonts.
- Changes to layout or structure.
- Redesigning the extension's flows.

## Decisions

### 1. Files and how they're shared

`internal/web/static/` is the source for:
- **`open-props.css`:** the token subsets WayMark uses (colours, sizes, font stacks, radii, shadows), copied from `open-props@1.7.23`, with the version and licence (MIT) in a header comment;
- **`waymark.css`:** colour roles, base element styles, components (nav, chips, tables, cards, buttons, forms, notices, the trail stripe) and the web app's layout;
- **`icons.svg`:** a `<symbol>` sprite of the Lucide icons used, with the version and licence (ISC) in a comment;
- **`waymark.svg`:** the mark, also served as the favicon.

**The server:**
- embeds `static/` and serves these at `/static/…` with their content types and a `max-age`;
- `layout.html` links `open-props.css` and `waymark.css`, and `<link rel="icon" href="/static/waymark.svg" type="image/svg+xml">`;
- the inline `<style>` is deleted, and the security policy becomes `style-src 'self'`.

**The extension:**
- `build.mjs` copies `open-props.css`, `waymark.css` and `icons.svg` from `../internal/web/static/` into each `dist/`;
- the popup and options link them, followed by `ui.css`, which keeps only extension-specific layout (the 360 px popup, the setup step list), written with the same role variables;
- one source, so the web app and the extension can't drift apart.

**Why not npm at run time:** neither the server binary nor the extension package should fetch or bundle a package. A script refreshes the vendored files (Decision 6), and the repository holds exactly what ships.

### 2. Colour roles

`waymark.css` defines role variables on `:root`, and redefines them in `@media (prefers-color-scheme: dark)`. Components use only roles, never raw tokens.

| Role | Light | Dark | Used for |
|---|---|---|---|
| `--wm-bg` | `gray-0` | `gray-12` | page background |
| `--wm-surface` | white | `gray-11` | cards, table rows, popup sections |
| `--wm-text` | `gray-9` | `gray-1` | body text |
| `--wm-muted` | `gray-7` | `gray-4` | hints, dates |
| `--wm-link` | `cyan-9` | `cyan-3` | links, text buttons |
| `--wm-accent` | `cyan-8` | `cyan-4` | primary button fill |
| `--wm-on-accent` | white | `gray-12` | text on the primary fill |
| `--wm-mark` | `orange-3` | `orange-8` | `<mark>`, active chip fill |
| `--wm-on-mark` | `gray-12` | white | text on marks |
| `--wm-stripe` | `orange-5` | `orange-5` | the trail stripe (never behind text) |
| `--wm-border` | `gray-5` | `gray-7` | control borders (3:1) |
| `--wm-divider` | `gray-3` | `gray-10` | decorative separators (exempt) |
| `--wm-focus` | `cyan-8` | `cyan-3` | focus ring (3:1) |

These are the starting values. The contrast test decides: any that fail are adjusted along the same scale until they pass, and the final values are recorded in `waymark.css`. `color-scheme: light dark` is set on `:root`, so form controls and scroll bars follow the mode.

### 3. The contrast test

`internal/web/contrast_test.go`:
1. Parses `open-props.css` for colour tokens (`--name: #hex`), and `waymark.css` for role definitions in the light `:root` block and the dark media block, resolving `var(--token)` to hex.
2. Checks a declared list of pairs, with the WCAG 2.2 relative-luminance formula:
   - text on backgrounds at 4.5:1: `text/bg`, `text/surface`, `muted/bg`, `muted/surface`, `link/bg`, `link/surface`, `on-accent/accent`, `on-mark/mark`;
   - UI parts at 3:1: `border/bg`, `border/surface`, `focus/bg`, `focus/surface`, `accent/bg` for the button shape, and `stripe/bg` and `stripe/surface` for the stripe's visibility.
3. Also checks every role used in `waymark.css` with `color:` against every background role it sits on (a declared map), so a new colour without a checked pair fails the test ("unchecked colour role").
4. Checks the mark: the stripe (`orange-5`) against the post (`cyan-11`) at 3:1, and the outline (`gray-0`) against the post at 3:1.

Failures name the pair, the mode and the ratio. It runs with `go test ./...`, with no browser needed.

### 4. The trail stripe and components

- **The stripe:** a 4 px wide, 1.1 em tall `--wm-stripe` bar, drawn with `::before` (decorative, so no text). It appears on:
  - the current nav link (`aria-current="page"`);
  - active filter chips, along with the mark fill;
  - the primary button, as a left edge;
  - the current setup step.
- **Search matches** use `<mark>` with `--wm-mark` and `--wm-on-mark`.
- **Cards:** `--wm-surface` with `radius-2`, a soft `shadow-1` in light mode and a border in dark, for setup steps, the popup's sections, Removed rows and notices.
- **Tables:** relaxed row padding (`size-2`), dividers instead of grid lines, and thumbnails vertically centred.
- **Focus:** a `:focus-visible` outline, 2 px solid `--wm-focus`, with a 2 px offset, on everything focusable.
- **Typography:** `font-sans` (the system stack), and the size scale from Open Props (`font-size-1` for body text, `font-size-0` for hints).

### 5. Icons

- **The sprite** holds about 20 Lucide icons: `search`, `settings`, `bookmark`, `inbox`, `notebook-pen` (note), `tag`, `folder`, `globe` (domain), `history`, `monitor-smartphone` (devices), `camera` (capture), `archive` (removed), `trash-2`, `refresh-cw` (sync), `check`, `x`, `external-link`, `eye-off` (ignored), `chevron-right` and `log-out`.
- **Usage:** `<svg class="icon" aria-hidden="true"><use href="/static/icons.svg#search"/></svg>`, with `stroke="currentColor"` from the symbol, so it takes the text colour. In the extension the `href` is `icons.svg#…`.
- **Replacing the text symbols:**
  - **⚙:** the popup's options button becomes `settings`, with `aria-label="Options"` kept;
  - **✓:** setup steps use `check` through a template element instead of CSS `content`;
  - **✕:** chips use `x`, with the existing `aria-label` "Remove filter …".
- **Icon-only buttons** keep, or gain, an `aria-label`. Icons beside words are `aria-hidden`.

### 6. Scripts

- **`tools/vendor-ui.mjs`,** run with `node` from `extension/` so it can use its `node_modules`:
  - `open-props@1.7.23` and `lucide-static@1.98.0` are pinned devDependencies of the extension;
  - it writes `internal/web/static/open-props.css` (the token subsets) and `icons.svg` (the listed icons);
  - it's re-run only to update.
- **`e2e/scripts/render-icons.mjs`:** uses Playwright's Chromium to render `waymark.svg` at 16, 32, 48 and 128 px into `extension/icons/icon-*.png`. The outputs are committed, and it's re-run only when the mark changes.

### 7. The mark

`waymark.svg` is a 32 × 32 view box:
- a rounded vertical **post** in `cyan-11`, with a 1.5 px `gray-0` outline, so it reads on dark toolbars;
- a bright **`orange-5` horizontal stripe** across its upper third, the trail marker.

There are no letters, so it reads at 16 px. Its colour pairs are in the contrast test (Decision 3).

### 8. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Readable contrast (link, highlighted match, a failing colour) | `TestContrast` (all pairs, light and dark), plus `TestContrast_FailsBelowAA` (fed a bad CSS string, it names the pair) | Unit: pure colour arithmetic, fast and deterministic |
| Follows the system colour scheme | Playwright `look.spec.ts`: with `colorScheme: 'dark'`, the body's background is dark on Pages, the popup and the options | Browser: only a real browser applies the media query |
| Keyboard focus is visible | Playwright: Tab to a link, and its computed outline is 2 px wide and not `none` | Browser |
| Accessible icons (options control, icon beside a word) | `TestIcons_Labelled` (templates: every `<svg class="icon">` is `aria-hidden`, every icon-only button has an `aria-label`); `node:test` on `popup.html` and `options.html`; Playwright accessible name "Options" | Unit and browser |
| Styles and icons from WayMark | `TestStatic_StylesAndIcons` (served types and caching); `TestCSP_NoInlineStyles` (the header has no `'unsafe-inline'`, and no template has `<style` or `style=`); Playwright: no request leaves the WayMark origin | Web and browser |
| WayMark's mark | `TestContrast` (mark pairs); manifest test (icon paths exist); manual check at 16 px | Unit and manual |
| No regressions | All existing Go, extension and Playwright tests, plus the Firefox checklist run as a visual check | Integration and manual |

## Risks / Trade-offs

- **[Risk] Open Props' colour format.** Version 1.7's palette tokens are hex, but if a token isn't hex, the test's parser fails loudly. Fix it at vendoring time by resolving the token to hex in the vendored file.
- **[Risk] Dropping `'unsafe-inline'` breaks something unnoticed.** Before removing it, a test asserts that no template has `<style>` or a `style=` attribute. Playwright runs the whole app under the new policy, and a policy error is a console error that the look check watches for.
- **[Trade-off] Vendored files to update by hand:** intended, since what ships is what's reviewed. The scripts make updates one command.
- **[Risk] Visual regressions that tests don't catch:** the manual run-through in both browsers, guided by the Firefox checklist, covers this. Every page is reviewed once.

## Migration Plan

No data changes. Deploy the server and reload the extension. Browsers may cache the old styles for up to `max-age` (an hour), and the static file names stay the same. Rollback means the previous build.
