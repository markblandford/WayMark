# Design

## Context

- **Manifests** come from `extension/manifest.json` through `manifests.mjs`, which adds the Firefox block (`browser_specific_settings.gecko`: the placeholder ID `waymark@waymark.invalid`, `strict_min_version` 142, `data_collection_permissions`). `test/manifest.test.ts` checks them. The version is `0.1.0`.
- **Build:** `npm run build` writes `dist/chromium`, `dist/firefox` (and `dist/chromium-e2e` with `--e2e`). `web-ext` 10.10.0 is a pinned dev dependency; `npm run lint:firefox` lints `dist/firefox`.
- **No CI exists** (`.github/` is absent). The repository is `github.com/markblandford/WayMark`, private until the user makes it public.
- **Mozilla's signing** (addons.mozilla.org API v5, used by `web-ext sign`): an **unlisted** version is signed after automatic review, usually within minutes, and never listed. Each version number can be signed only once and must be higher than earlier ones. Signing needs an API key (JWT issuer) and secret from the AMO developer hub.
- **Firefox updates** for self-distributed add-ons read `browser_specific_settings.gecko.update_url` (HTTPS), expecting `{"addons": {"<id>": {"updates": [{"version": "…", "update_link": "…"}]}}}`.

## Goals / Non-Goals

**Goals:**
- One tag produces a signed, self-updating Firefox add-on and a Chromium package, from a clean CI build.
- Nothing is published unless the checks pass and the tag matches the version.

**Non-Goals:**
- Store listings (Chrome Web Store, public AMO listing).
- Signing the Chromium package (Chromium doesn't accept self-hosted `.crx` installs outside managed policies).
- Releasing the server (it's built on the server from the repository, `deploy/build-image.sh`).

## Decisions

### 1. The ID and update address

`manifests.mjs` sets, for Firefox only:

```js
gecko: {
  id: 'waymark@blandford.dev',
  update_url: 'https://github.com/markblandford/WayMark/releases/latest/download/updates.json',
  strict_min_version: '142.0',
  data_collection_permissions: { … as now … },
}
```

- `releases/latest/download/<file>` always redirects to the newest non-prerelease release's file, so the address never changes. **Only extension releases are made as GitHub releases**; if server releases are ever added, they must be created as pre-releases or this address must move to a fixed `updates.json` (recorded in the docs).
- The Chromium manifests don't get the Firefox block (as now).

### 2. Packaging and `updates.json`

`extension/release.mjs` (Node, no dependencies), used by CI and locally:

- `node release.mjs check <tag>`: fails unless `<tag>` is `ext-v` + the manifest's version, with "The tag ext-v0.3.1 doesn't match the manifest version 0.3.0".
- `node release.mjs package`: after `npm run build`, runs `web-ext build` for `dist/chromium` (into `artifacts/waymark-chromium-X.Y.Z.zip`) and for `dist/firefox` (into `artifacts/waymark-firefox-X.Y.Z-unsigned.zip`, for a local look only).
- `node release.mjs updates <version>`: writes `artifacts/updates.json` with `update_link: https://github.com/markblandford/WayMark/releases/download/ext-vX.Y.Z/waymark-firefox-X.Y.Z.xpi`.

`package.json` gains `"package": "node release.mjs package"`.

### 3. The workflow

`.github/workflows/extension-release.yml`, on `push: tags: ['ext-v*']`, one job on `ubuntu-latest`, `permissions: contents: write`:

1. `actions/checkout`, `actions/setup-node` (Node LTS, npm cache), pinned to full commit SHAs (with the tag in a comment) so a compromised action tag can't change what runs.
2. `cd extension && npm ci`.
3. `node release.mjs check "$GITHUB_REF_NAME"`.
4. `npm run typecheck`, `npm test`, `npm run build`, `npm run lint:firefox`.
5. `node release.mjs package`.
6. `npx web-ext sign --source-dir dist/firefox --channel unlisted --api-key "$AMO_JWT_ISSUER" --api-secret "$AMO_JWT_SECRET" --artifacts-dir artifacts/signed --approval-timeout 900000`, then rename the signed file to `artifacts/waymark-firefox-X.Y.Z.xpi`.
7. `node release.mjs updates X.Y.Z`.
8. `gh release create "$GITHUB_REF_NAME" --title "WayMark extension X.Y.Z" --notes-file …` with the `.xpi`, `updates.json` and the Chromium zip, using `GITHUB_TOKEN`.

The secrets are only available to this workflow's run for a pushed tag (not pull requests). The Playwright suite isn't run in CI: it needs the Chromium extension environment and the Go server, and is run by the user before tagging (in the release steps).

### 4. Licence

`LICENSE`: MIT, "Copyright (c) 2027 Mark Blandford". The vendored files keep their own licence headers; `README.md` gains a Licence section naming them (Open Props MIT, Lucide ISC, Mozilla Readability Apache-2.0).

### 5. Moving existing installs

The signed add-on has a new ID, so Firefox treats it as a different add-on: its storage starts empty. On each machine: install the signed add-on, set up WayMark in its options (server and a new device key, then first sync, which finds this browser's bookmarks already match), then remove the old temporary add-on (it goes anyway at the next restart). Documented in `extension.md`.

### 6. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Signed add-on from a release (the ID); Firefox updates itself (the address) | `manifest.test.ts`: the Firefox manifest has `id: 'waymark@blandford.dev'` and the `update_url`; Chromium manifests have no `gecko` block | Unit |
| Tag and version disagree | `release.test.ts`: `check` accepts `ext-v0.1.0` for 0.1.0, refuses `ext-v0.1.1`, `v0.1.0` and `ext-v0.1`, naming both versions | Unit |
| Firefox updates itself (the file) | `release.test.ts`: `updates` writes the exact JSON for the ID, version and download address | Unit |
| Chromium package | `release.test.ts` runs `package` on a build and checks the zip holds `manifest.json` at its top level; the user loads it unpacked once | Unit and manual |
| A failing test | The workflow's step order (checks before signing), reviewed in the YAML; a test reads the workflow file and checks `web-ext sign` comes after `npm test` and `release.mjs check` | Unit: the order is what matters |
| Install on a new machine; a new release | The user's first two tagged releases: install 0.1.0 from the release, restart Firefox, then tag 0.1.1 and see Firefox update | Manual: needs Mozilla, GitHub and Firefox |

## Risks / Trade-offs

- **[Risk] Mozilla's automatic review holds a version** (rare for small add-ons). The workflow waits up to 15 minutes, then fails without publishing; re-running it later picks up the signed file (`web-ext sign` resumes by version).
- **[Trade-off] The repository must be public** for Firefox to download updates. The add-on does nothing without a WayMark server and a device key.
- **[Risk] A second kind of GitHub release** would change what "latest" points at (Decision 1); documented.
- **[Trade-off] Every release needs a version bump,** since Mozilla signs each version once; the check step makes a mismatch obvious.

## Migration Plan

Merge, make the repository public, add the two secrets, then tag `ext-v0.1.0`. Install the signed add-on on each machine and set it up once; remove the temporary add-on.
