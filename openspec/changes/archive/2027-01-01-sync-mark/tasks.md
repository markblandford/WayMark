# Tasks

## 1. The drawings

- [x] 1.1 Write the contrast test's new check first (every fill and stroke colour in both drawings is a mark colour; a bad drawing is named with its colour), then replace `internal/web/static/waymark.svg` with the full mark and add `waymark-small.svg` (design, Decision 1). Verify with `go test ./internal/web/ -run Contrast`.

## 2. Using them

- [x] 2.1 Serve `/static/waymark-small.svg`; use it in `layout.html` for the favicon and the navigation logo; update `TestStatic_StylesAndIcons`. Have `build.mjs` copy both drawings into `icons/`, and use the small one in the popup and options headers. Verify with `go test ./internal/web/`, `npm test`, `npm run build` and `npm run lint:firefox` (0 errors, 5 known warnings).
- [x] 2.2 Update `e2e/scripts/render-icons.mjs` to render each PNG from the right drawing, with `MASKABLE_SCALE = 0.64` and a check that the ribbon's corners stay inside the safe circle. Run it, and check every PNG by eye (16, 32, 48, 128, 192, 512 and maskable).

## 3. Docs

- [x] 3.1 Update `docs/development.md` (the files table: both drawings and where each is used; the toolbar icons section: change both drawings together) and `docs/android.md` (the mark's description; installed apps update their icon when Chrome next checks the manifest). Run the icon command as documented.

## 4. Integration

- [x] 4.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint, and the full Playwright suite (the user).
- [ ] 4.2 The user looks at the new mark in place: the Chromium and Firefox toolbars, a browser tab, the extensions page, the popup and options headers, the web app's navigation, and, after deploying, the Android home screen icon. (Checked in Firefox: the toolbar icon and the popup and options headers. Still to check: Chromium's toolbar and extensions page, the web app's tab icon and navigation logo, and the Android icon after deploying.)
