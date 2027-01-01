# Tasks

## 1. Manifest, packaging and licence

- [x] 1.1 Write the `manifest.test.ts` cases first (the Firefox ID and `update_url`; no `gecko` block for Chromium), then update `manifests.mjs`. Verify with `npm test`, `npm run build` and `npm run lint:firefox` (0 errors, 5 known warnings).
- [x] 1.2 Write `test/release.test.ts` first (`check`, `updates`, `package`), then `extension/release.mjs` and the `package` script. Verify with `npm test`, and by running `npm run build && npm run package` and listing the zips.
- [x] 1.3 Add `LICENSE` (MIT) and a Licence section in `README.md` naming the vendored parts' licences.

## 2. Workflow

- [x] 2.1 Write the workflow-order test first (reads the YAML; `release.mjs check`, `npm test`, build and lint come before `web-ext sign`, and `gh release create` last), then `.github/workflows/extension-release.yml` with actions pinned to commit SHAs. Verify with the test and by reading the file once more against Decision 3.

## 3. Docs

- [x] 3.1 Update `docs/extension.md` ("Installing": from a release for Firefox and Chromium, building it yourself as the alternative; "Moving from a temporary add-on"), `docs/development.md` ("Releasing the extension": bump the version, run all tests and the Playwright suite, tag, push; the two secrets and where to get them; what to do if signing times out; the "latest release" rule), and the Firefox checklist's setup (install the signed build, or a temporary one for unreleased changes).

## 4. Integration

- [x] 4.1 Run all Go, extension and Playwright tests (the user), and the Firefox lint.
- [ ] 4.2 The user: make the repository public, add `AMO_JWT_ISSUER` and `AMO_JWT_SECRET`, push `ext-v0.1.0`, install the signed add-on in Firefox 162 and Developer Edition, restart and check it stays; set it up on each machine. Then release `ext-v0.1.1` and check Firefox updates by itself (Add-ons → gear → Check for Updates to hurry it). (Not yet done when archived: needs this change on GitHub, the repository public and the secrets added.)
