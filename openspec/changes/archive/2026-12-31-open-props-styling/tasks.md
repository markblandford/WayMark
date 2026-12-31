# Tasks

## 1. Tokens, colours and the contrast test

- [x] 1.1 Add `open-props@1.7.23` and `lucide-static@1.98.0` as pinned devDependencies of the extension. Write `tools/vendor-ui.mjs` to produce `internal/web/static/open-props.css` (the colour, size, font, radius and shadow tokens, with a version and licence header) and `icons.svg` (the listed icons as `<symbol>`s, with a licence comment). Verify by running it, and check the files are reproducible (a second run gives no diff).
- [x] 1.2 Write `contrast_test.go` first (`TestContrast`, `TestContrast_FailsBelowAA`), then `waymark.css` with the colour roles for light and dark. Adjust the values until every declared pair passes WCAG 2.2 AA, including the mark's pairs. Verify with `go test ./internal/web/ -run Contrast`.

## 2. Web app

- [x] 2.1 Move the inline styles into `waymark.css`: base elements, nav with the trail stripe on the current page, chips, tables, cards, buttons, forms, notices, `<mark>`, and the focus ring. Link the stylesheets and favicon from `layout.html`, serve the new static files, and drop `'unsafe-inline'` from the security policy. Verify with `TestStatic_StylesAndIcons`, `TestCSP_NoInlineStyles` and all existing web tests.
- [x] 2.2 Add icons to the templates (nav, page actions, Removed, Ignored sites, Devices, History, chips' close) with `aria-hidden` or labels, and draw `waymark.svg`. Verify with `TestIcons_Labelled`.

## 3. Extension

- [x] 3.1 Have `build.mjs` copy the shared CSS and sprite. The popup and options link `open-props.css`, `waymark.css`, then a slimmed `ui.css` using the role variables. Replace ⚙ ✓ ✕ with icons, keeping accessible names. Write `e2e/scripts/render-icons.mjs` and regenerate `extension/icons/*.png` from the mark. Verify with `npm run build`, `npm test` (plus a check that the popup and options have no unlabelled icon buttons and that the manifest's icon files exist) and `npm run lint:firefox` (0 errors, 5 known warnings).

## 4. Checks

- [x] 4.1 Add Playwright `look.spec.ts` (Pages, the popup and the options in dark mode have a dark background; a Tab-focused link shows the outline; no request leaves the WayMark origin; no security-policy errors in the console), and add the popup and options to it through the extension project. Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.

## 5. Docs

- [x] 5.1 Write "Look and feel" in `docs/development.md`: the files, the colour roles and when to use each, the trail stripe, the contrast test and how to add a colour, icons (adding one through `tools/vendor-ui.mjs`, labels), and regenerating the PNG icons. Run both scripts as documented.

## 6. Integration

- [x] 6.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint, and the full Playwright suite (the user). The user does a visual run-through of every web page, the popup and the options in light and dark, in Firefox and Chromium, using the Firefox checklist as a route.

## Workflow follow-up

- Archive the change, syncing the `look-and-feel` spec.
- Update `openspec/config.yaml`: styling uses Open Props tokens through `waymark.css` roles; every colour pair must pass the contrast test; no inline styles; Lucide icons only, labelled.
- Commit with a script the user runs (signed commits).
