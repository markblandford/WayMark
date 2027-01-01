# Proposal

## Why

The extension can only be installed from a local build: permanently in Chromium with Developer mode, but only as a temporary add-on in release Firefox, which is removed at every restart. The user works mainly in Firefox (release 162 and Developer Edition on different machines). Mozilla signs add-ons for self-distribution without listing them publicly, so WayMark can ship a signed Firefox add-on that installs permanently and updates itself, published from GitHub.

## What Changes

- **A real add-on ID,** `waymark@blandford.dev`, replacing the placeholder `waymark@waymark.invalid`, and an update address in the Firefox manifest pointing at the latest GitHub release's `updates.json`.
- **A release workflow** (GitHub Actions), run when a tag `ext-vX.Y.Z` is pushed:
  1. checks the tag's version equals `extension/manifest.json`'s `version`;
  2. installs, typechecks, runs the extension tests, builds and lints the Firefox package;
  3. signs the Firefox package as **unlisted** on addons.mozilla.org with `web-ext sign`, using an API key and secret stored as repository secrets;
  4. writes `updates.json` naming this version and its download address;
  5. creates a GitHub release for the tag with `waymark-firefox-X.Y.Z.xpi`, `updates.json` and `waymark-chromium-X.Y.Z.zip` (the Chromium build, for Load unpacked).
- **Firefox updates itself:** it checks `updates.json` about once a day and installs a newer signed version.
- **An MIT licence** (`LICENSE`), with the vendored parts' own licences noted (Open Props, MIT; Lucide, ISC; Mozilla Readability, Apache-2.0). The user makes the repository public, so release files can be downloaded without signing in.
- **Docs:** installing from a release (Firefox: open the `.xpi`; Chromium: unzip, Load unpacked), moving from a temporary add-on (the new ID means setting WayMark up once more), and releasing (version, tag, secrets).

Out of scope: Chrome Web Store or Mozilla public listings; releases of the server.

## Capabilities

### New Capabilities

- `extension-distribution`: how the extension is packaged, signed, published and updated.

### Modified Capabilities

(none)

## Impact

- **Extension:** `manifests.mjs` (the Firefox ID and `update_url`); `test/manifest.test.ts`; `package.json` (a `package` script producing the two files with `web-ext build`).
- **New:** `.github/workflows/extension-release.yml`; `tools/release-extension.mjs` (checks the tag against the version, writes `updates.json`); `LICENSE`.
- **Secrets (the user):** `AMO_JWT_ISSUER` and `AMO_JWT_SECRET`, from addons.mozilla.org's API key page.
- **Docs:** `docs/extension.md`, `docs/development.md`, `README.md` (licence), `docs/extension-firefox-checklist.md` (installing the signed build).
- **Existing temporary installs** use the placeholder ID: the signed add-on is a different add-on to Firefox, so each machine sets WayMark up once more (server address and key), then the old temporary one can be removed.
