# Tasks

## 1. Finding the address in a share

- [x] 1.1 Write `TestSharedLink` first (text only, trailing punctuation and quotes, title and text given separately, no address, separators around the address, text over 1000 characters), then `sharedLink` in `internal/web/add.go`. Verify with `go test ./internal/web/ -run SharedLink`.
- [x] 1.2 Write `TestAddPage_FromShare` (`/add?text=…` fills the address and title and creates no version; `/add?url=…&title=…` without `text` is unchanged), then call `sharedLink` from `addPage` when `text` is present. Verify with the test and the existing `add_test.go`.

## 2. Manifest and icons

- [x] 2.1 Extend `e2e/scripts/render-icons.mjs` to write `internal/web/static/icon-192.png`, `icon-512.png` and `icon-maskable-512.png` (the mark inside the central 80 % circle on a solid `gray-0` square). Run it and check the images by eye.
- [x] 2.2 Write `TestManifest`, `TestManifest_RequiresAccess` and `TestLayout_LinksManifest` first, then add `static/manifest.webmanifest`, its route and the three icon routes, and the `<link rel="manifest" … crossorigin="use-credentials">` and `theme-color` in `layout.html`. Verify with the tests, plus `TestCSP_NoInlineStyles` and `TestStatic_StylesAndIcons`.

## 3. Phone layout

- [x] 3.1 Write Playwright `e2e/tests/share.spec.ts` first (at 360 × 740: open `/add?text=…`, check the filled fields, no sideways scroll, fields span the width, Save to Inbox at least 44 px tall; tap it and check the confirmation, also without sideways scroll; share again and see "already in your Inbox"). Then add the phone rules to `waymark.css` (nav wrapping, full-width search, email hidden, full-width inputs including `input:not([type])`, 44 px controls, `overflow-wrap` on notices). Verify with `go test ./internal/web/ -run Contrast` and the user running `/tmp/claude-1000/e2e-extension.sh`.

## 4. Docs

- [x] 4.1 Write `docs/android.md`: installing WayMark from Chrome's menu, sharing from another app, what to expect when the Access session has expired, and troubleshooting (WayMark missing from the share sheet; the last resort of an Access bypass for `/manifest.webmanifest` and the icons, which also needs a WayMark change). Link it from `docs/inbox.md` and the README if it lists docs. Run the icon command it names.

## 5. Integration

- [x] 5.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint (unchanged, as a regression check), and the full Playwright suite (the user).
- [x] 5.2 Manual check on an Android phone (the user), following `docs/android.md`: install WayMark from Chrome's menu and see its name and mark; open it and see Pages without the address bar; share a page from Chrome and from one other app and see the filled-in form; tap Save to Inbox and see the bookmark in a desktop browser's WayMark Inbox after a sync; share it again and see "already in your Inbox"; sign out of Access (or wait for the session to expire), share, sign in, and check the form is still filled in. If WayMark doesn't appear in the share sheet, add the pass-through service worker (design, Risks) with a test, and repeat.
