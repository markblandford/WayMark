# Design

## Context

- **The mark today** is one drawing, `internal/web/static/waymark.svg` (a 32-unit view box), used for the favicon, the navigation logo, the extension's popup and options headers (via `build.mjs`, copied to `icons/waymark.svg`) and, through `e2e/scripts/render-icons.mjs`, every PNG icon: `extension/icons/icon-{16,32,48,128}.png` and `internal/web/static/icon-{192,512}.png` and `icon-maskable-512.png` (the mark at 74 % of a gray-0 square).
- **The contrast test** checks `markPairs`: orange-5 and gray-0 each against cyan-11, at 3:1. It doesn't read the SVG.
- **The chosen drawings** (option B2 and its small version) were compared at 16, 32 and 128 px on light, grey and dark toolbars. They use the same three colours as today.

## Goals / Non-Goals

**Goals:**
- A mark that reads at every size where it appears.
- The right drawing at each size without browsers or the extension having to choose at run time.

**Non-Goals:**
- Changing WayMark's colours or the in-app icons (Lucide).
- A dark-mode variant of the mark (the light outline already keeps it visible on dark toolbars).

## Decisions

### 1. The two drawings

Both use a 32-unit view box and only cyan-11 `#074652`, orange-5 `#ff922b` and gray-0 `#f8f9fa`.

**The full mark**, `waymark.svg`:

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">
    <path d="M7 1.5 H25 A2 2 0 0 1 27 3.5 V30 L16 23.5 L5 30 V3.5 A2 2 0 0 1 7 1.5 Z" fill="#074652" stroke="#f8f9fa" stroke-width="1.5" stroke-linejoin="round"/>
    <path d="M9.6 11.8 A6.6 6.6 0 0 1 21.2 7.6" fill="none" stroke="#ff922b" stroke-width="3.4" stroke-linecap="round"/>
    <path d="M23.4 3.4 L23.2 10.6 L16.4 8.4 Z" fill="#ff922b"/>
    <path d="M22.4 14.6 A6.6 6.6 0 0 1 10.8 18.8" fill="none" stroke="#f8f9fa" stroke-width="3.4" stroke-linecap="round"/>
    <path d="M8.6 22.6 L8.8 15.4 L15.6 17.6 Z" fill="#f8f9fa"/>
  </svg>
```

**The small mark**, `waymark-small.svg`:

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">
    <path d="M7 1.5 H25 A2 2 0 0 1 27 3.5 V30 L16 23.5 L5 30 V3.5 A2 2 0 0 1 7 1.5 Z" fill="#074652" stroke="#f8f9fa" stroke-width="1.5" stroke-linejoin="round"/>
    <path d="M21.5 13.5 A5.8 5.8 0 1 1 18.2 8.1" fill="none" stroke="#ff922b" stroke-width="4" stroke-linecap="round"/>
    <path d="M15.2 4.2 L23.4 7.6 L16.6 12.6 Z" fill="#ff922b"/>
  </svg>
```

Each file gets a comment naming the colours and pointing to the contrast test, as today.

### 2. Which drawing where

| Use | Size shown | Drawing |
|---|---|---|
| Extension toolbar icons `icon-16.png`, `icon-32.png` | 16, 32 px (and 2x on high-resolution screens) | small |
| Extension icons `icon-48.png`, `icon-128.png` | extensions page, store listing | full |
| Web app icons `icon-192.png`, `icon-512.png`, `icon-maskable-512.png` | Android home screen, install dialog | full |
| Favicon (`<link rel="icon">`) | 16 px in tabs (32 px on high-resolution screens) | small (SVG) |
| Navigation logo, popup and options headers | about 22 to 28 px | small (SVG) |

- **Why the favicon is the small drawing:** a tab always shows it at 16 or 32 pixels. Offering both (an SVG plus sized PNGs) leaves the choice to each browser, and Chrome and Firefox prefer the SVG when there is one, so the small SVG alone gives the right result everywhere.
- **Why the headers use the small drawing:** at under 32 pixels the full loop is as muddy as in the toolbar.
- The extension manifest already lists each PNG by size, so the browser picks 16/32 for the toolbar and 48/128 elsewhere with no code change.

### 3. Rendering

`render-icons.mjs` reads both files and renders each output from its drawing (table above). **The maskable icon** places the full mark inside Android's safe zone, the central circle of 80 % of the square. The ribbon with its outline spans about 23.5 by 30 of the 32 units, a diagonal of about 38 units, so the mark is drawn at 64 % of the square (`MASKABLE_SCALE = 0.64`), on gray-0 as now. The script checks this by computing the ribbon's corner distance and failing if it's outside the circle, so a future redraw can't silently break it.

### 4. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| A colour outside the mark's palette | `TestContrast` gains a check: every `fill` and `stroke` colour in `waymark.svg` and `waymark-small.svg` is one of the `markPairs` colours; a test case feeds it a drawing with another colour and expects the file and colour named | Unit: reads the real files |
| Toolbar icon; larger icons | The manifest test (icon files exist, as now); `TestStatic_StylesAndIcons` (`/static/waymark-small.svg` served as SVG; the favicon link uses it); checking the regenerated PNGs by eye at each size; the user's look at the toolbar, a tab, the extensions page and an Android home screen | Unit, web and manual: whether a mark "reads" is a judgement |
| No regressions | All Go, extension and Playwright tests (the look check still finds the stylesheet and icons, with no security-policy errors) | Integration |

## Risks / Trade-offs

- **[Trade-off] Two drawings to keep in step.** They share the ribbon and colours; the docs say to change both, and the colour check covers both.
- **[Risk] Browsers cache favicons and installed app icons.** After deploying, a tab may show the old mark until the cache clears; an installed Android app updates its icon when Chrome next checks the manifest (see `docs/android.md`). Noted in the docs.

## Migration Plan

No data changes. Deploy the server (favicon, web app icons) and reload or rebuild the extension (toolbar icons).
