# Development

## Prerequisites

- **Go 1.27** or later. Check with `go version`.
- **Node.js** (current LTS or later), only needed for the end-to-end tests in `/e2e`.

No C compiler is needed: the SQLite driver (`modernc.org/sqlite`) is pure Go.

## Build

From the repository root:

```sh
go build ./cmd/waymark
```

This produces a single `waymark` binary with its templates and database migrations embedded.

## Run the tests

```sh
go test ./...
```

Handler and database tests use a real temporary SQLite file in place of mocks, so no setup is needed. Each test gets its own file, which Go removes when the test ends (`t.TempDir()`). Because tests share nothing, most of them run in parallel (`t.Parallel()`), and the fake Cloudflare Access reuses its generated signing keys across tests. Check for accidental shared state with the race detector (it needs a C compiler):

```sh
CGO_ENABLED=1 go test -race ./...
```

## Run locally (dev build)

Locally there is no Cloudflare Access in front of WayMark, so use a **dev build**. It signs every web request in as a fixed test user, `dev@localhost`, who is an admin:

```sh
WAYMARK_DB=./waymark.db go run -tags dev ./cmd/waymark serve
```

Then open <http://127.0.0.1:8080>. The extension API (`/api/ext/*`) still requires a device key, even in a dev build. Create one on the **Devices** page.

The test user exists only in dev builds. `-tags dev` is a Go **build tag**: files that start with `//go:build dev` are compiled only when the tag is given, so a normal `go build` (and the container image) doesn't contain the test-user code at all.

As a second safeguard, a dev build refuses to start if it looks like production:

- **It only listens on loopback** (`127.0.0.1`, `::1` or `localhost`):

  ```sh
  WAYMARK_LISTEN=0.0.0.0:8080 go run -tags dev ./cmd/waymark serve
  # error: dev builds may only listen on loopback (127.0.0.1, ::1 or localhost), not "0.0.0.0:8080"
  ```

- **It refuses Access settings.** If `WAYMARK_ACCESS_TEAM_DOMAIN` or `WAYMARK_ACCESS_AUD` is set, it exits with `dev builds cannot use Access configuration`.

This also means a dev build can't run inside a container, because containers need to listen on `0.0.0.0`.

Some tests only exist in one build, so run the test suite in both:

```sh
go test ./...
go test -tags dev ./...
```

## End-to-end tests (Playwright)

The key user journeys are tested with Playwright in `/e2e`. Playwright builds a dev build itself, starts it on `127.0.0.1:18090`, and drives Chromium against it. Go must be on your `PATH`.

- **The test database** lives in `e2e/.data/` (git-ignored). It's emptied when a run starts and removed when it ends, so every run starts fresh and nothing is left behind.
- **The journeys run one at a time.** They all share the dev build's single test user, so in parallel one test's changes would shift another's versions.

From the repository root:

```sh
cd e2e
npm ci
npx playwright install chromium
npx playwright test
```

`npx playwright install chromium` downloads the browser once into Playwright's cache. On Linux, add `--with-deps` the first time if the browser fails to start because of missing system libraries.

The Cloudflare Access path can't run locally, so it's covered by the Go handler tests instead, which use generated signing keys.

## Browser extension

The extension lives in `/extension`: TypeScript, Manifest V3, one codebase built for Chromium and Firefox. It has no runtime dependencies. Its dev dependencies are `typescript` (compiler), `@types/chrome` (types for the browser APIs) and `web-ext` (Mozilla's tool to run and lint the Firefox build).

From the repository root:

```sh
cd extension
npm ci
npm run build
npm test
```

- `npm run build` compiles with `tsc` and writes `dist/chromium` and `dist/firefox`. Each gets the same code and a manifest with that browser's background settings.
- `npm test` runs the logic tests with Node's built-in test runner (`node:test`). Node runs the TypeScript sources directly, with no extra test runner.
- `npm run typecheck` runs the type checker without writing files.

To try the build in a browser:

- **Chromium (Chrome, Edge, Brave):** open `chrome://extensions`, turn on **Developer mode**, select **Load unpacked**, and choose `extension/dist/chromium`. After rebuilding, select the reload icon on the extension's card.
- **Firefox:** `npm run run:firefox` starts a separate Firefox profile with the extension loaded, and reloads it when `dist/firefox` changes. `npm run lint:firefox` checks the Firefox build.

For a manual run against a local server, start a dev build of the server first (see above). Then use `http://127.0.0.1:8080` as the server URL in the extension's options.


## Releasing the extension

Extension releases are built, signed and published by GitHub Actions (`.github/workflows/extension-release.yml`) when a tag `ext-vX.Y.Z` is pushed. The Firefox add-on is signed by Mozilla as **unlisted** (for self-distribution, never listed publicly), under the permanent ID `waymark@blandford.dev`. Each release carries:

| File | What |
|---|---|
| `waymark-firefox-X.Y.Z.xpi` | The signed Firefox add-on |
| `updates.json` | What installed copies check for updates (the manifest's `update_url` points at the latest release's copy) |
| `waymark-chromium-X.Y.Z.zip` | The Chromium build, for Load unpacked |

**One-time setup:**
1. The repository must be **public**, so Firefox can download updates without signing in.
2. On [addons.mozilla.org](https://addons.mozilla.org/developers/addon/api/key/), under **Developer Hub → Manage API Keys**, generate a key. Add its **JWT issuer** and **JWT secret** to the repository as Actions secrets named `AMO_JWT_ISSUER` and `AMO_JWT_SECRET` (**Settings → Secrets and variables → Actions**).

**To release:**
1. Set the new version in `extension/manifest.json` (`"version"`). Mozilla signs each version only once, so every release needs a higher number.
2. Run everything locally, including the Playwright suite, which CI doesn't run: `go test ./...`, the extension's `npm run typecheck`, `npm test` and `npm run lint:firefox`, and the e2e tests (see above).
3. Commit, then tag and push:

   ```sh
   git tag ext-v0.2.0
   git push origin ext-v0.2.0
   ```

4. Watch the **Extension release** workflow in the repository's **Actions** tab. It stops without publishing if the tag doesn't match the manifest version (`node release.mjs check` says which), or if any check fails.

**If signing times out:** Mozilla's automatic review usually takes minutes; the workflow waits up to 15. If it fails there, re-run the workflow later: `web-ext sign` picks up the version once Mozilla has signed it.

**Only extension releases are GitHub releases.** Installed add-ons follow "the latest release". If other kinds of release are ever published on GitHub, make them pre-releases, or move `update_url` to a fixed address first.

To package locally without signing (to look at the files): `npm run build && npm run package` in `extension/`, which writes the Chromium zip and an unsigned Firefox zip to `extension/artifacts/`.

## Look and feel

WayMark's web app, popup and options page share one look, built on [Open Props](https://open-props.style) design tokens, with WCAG 2.2 AA contrast in light and dark.

### Files

All in `internal/web/static/`, embedded by the server and copied into the extension by `extension/build.mjs`:

| File | What |
|---|---|
| `open-props.css` | Open Props tokens (colours, sizes, fonts, radii, shadows), vendored; don't edit |
| `waymark.css` | WayMark's colour roles, base styles and components |
| `icons.svg` | A sprite of the [Lucide](https://lucide.dev) icons WayMark uses, vendored; don't edit |
| `waymark.svg` | WayMark's mark, drawn in full: a bookmark ribbon carrying a two-arrow sync loop. The source of the icons at 48 px and up |
| `waymark-small.svg` | The same mark simplified for 16 and 32 px, with one loop arrow: the tab icon (favicon), the logo beside "WayMark" in the navigation and the extension's headers, and the extension's toolbar icons |

The extension's `extension/src/ui.css` adds only popup and options layout, using the same roles. Pages never use inline styles or scripts; the server's security policy forbids them.

### Colour roles

Components use only the `--wm-*` roles defined at the top of `waymark.css`, never raw colours or Open Props tokens. Each role has a light value and a dark value (chosen by the system setting):

- **`bg`, `surface`:** page and card backgrounds;
- **`text`, `muted`:** body text and hints;
- **`link`:** links and text buttons (cyan);
- **`accent`, `on-accent`:** the primary button's fill and its text;
- **`mark`, `on-mark`:** search highlights and active filter chips (orange) and their text;
- **`stripe`:** the trail stripe, never behind text;
- **`border`, `focus`, `divider`:** control borders, the keyboard focus ring, and decorative lines.

**The trail stripe** (a short orange bar, like a painted trail marker) marks "you are here": the current nav section, active filters, the primary button and the current setup step.

### The contrast test

`internal/web/contrast_test.go` reads `open-props.css` and `waymark.css` and checks every declared text and background pair at 4.5:1, and every UI pair (borders, focus ring, button shape, stripe) at 3:1, in both modes. It also checks the mark's colours. It fails if:
- any pair falls short (it names the pair, mode and ratio);
- a `color:` uses a role no pair checks;
- the extension's `ui.css` uses a raw colour.

```sh
go test ./internal/web/ -run Contrast
```

**To add a colour:** add a role (light and dark values) to `waymark.css`, add its pairs to `contrastPairs` in the test, and run the test. Adjust the values along the Open Props scale until it passes.

### Icons

Templates draw an icon with `{{icon "name"}}`, the extension with `<svg class="icon" aria-hidden="true" focusable="false"><use href="icons.svg#name"></use></svg>`. Icons take the text colour and are hidden from screen readers, so put a word next to them, or an `aria-label` on a button that is only an icon. Tests check both.

**To add an icon:**
1. Add its Lucide name to `ICONS` in `tools/vendor-ui.mjs`.
2. Add it to `iconNames` in `internal/web/pages.go`.
3. Re-run the script:

```sh
cd extension && npm ci && node ../tools/vendor-ui.mjs
```

The same command updates Open Props or Lucide after changing their pinned versions in `extension/package.json`. The outputs are committed.

### The mark and its icons

WayMark's mark has two drawings, because the full sync loop blurs at toolbar size: `waymark-small.svg` for 16 and 32 px, and `waymark.svg` from 48 px up. They share the ribbon and colours (cyan-11, orange-5 and gray-0); **change both together**. The contrast test fails if either uses another colour.

The PNG icons are drawn from them with Playwright's Chromium: `extension/icons/icon-{16,32}.png` from the small drawing, and `icon-{48,128}.png` plus the web app icons `internal/web/static/icon-{192,512}.png` and `icon-maskable-512.png` (see [android.md](android.md)) from the full one. The script refuses to draw the maskable icon if the ribbon would fall outside Android's crop circle. The PNGs are committed; re-run only when the mark changes:

```sh
cd e2e && npm ci && npx playwright install chromium && node scripts/render-icons.mjs
```
