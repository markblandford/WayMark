# Tasks

## 1. Key scope in the database and store

- [x] 1.1 Write `TestMigration0014` first (an existing key row becomes `full`; the CHECK refuses other values; `user_version` is 14), then `internal/db/migrations/0014_key_scope.sql`. Verify with `go test ./internal/db/`.
- [x] 1.2 Write the `apikeys` tests first (`Create` with `full` and `inbox`, `ErrInvalidScope`, `List` and `Authenticate` return the scope), then add `Scope` to `Create`, `Key`, `List` and `Authenticate`, and update the callers. Verify with `go test ./internal/apikeys/ ./internal/auth/`.

## 2. Enforcing Inbox-only keys

- [x] 2.1 Move the API routes into an `apiRoutes` table, put the key's scope in the request context in `auth.APIAuth`, and write `TestInboxOnlyKey_Saves`, `TestInboxOnlyKey_RefusedElsewhere` (every route in the table except `POST /api/ext/inbox`: 403 with the message and `reason: "inbox-only-key"`, no version created) and `TestInboxOnlyKey_Revoked` first, then `inboxOnly` in `web.go`. Verify with those tests and all existing web and auth tests.

## 3. Devices page

- [x] 3.1 Write `TestDevices_CreateInboxOnly` and `TestDevices_InvalidScope` first, then add the Access fieldset (Full checked by default), the Access column, and the Shortcut guidance after creating an Inbox-only key. Verify with the tests, `TestIcons_Labelled` and `TestCSP_NoInlineStyles`.

## 4. Extension

- [x] 4.1 Write the `node:test` cases first (`api.ts` maps a 403 with `reason: "inbox-only-key"` to `unauthorized` with `inboxOnly`, and a 403 without it as before; `connectionMessage` gives the Inbox-only text; a sync with such a key ends in `key-rejected` and changes no bookmarks), then implement them in `api.ts` and `options-logic.ts`. Verify with `npm test`, `npm run typecheck`, `npm run build` and `npm run lint:firefox` (0 errors, 5 known warnings).

## 5. End to end and docs

- [x] 5.1 Write Playwright `e2e/tests/ios-key.spec.ts`: create an Inbox-only key on Devices (see "Inbox only" in the list), save a URL with it through `POST /api/ext/inbox` (201), then `GET /api/ext/tree` with it gets 403 with the message. Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.
- [x] 5.2 Write `docs/ios.md` (creating an Inbox-only key, building the Save to WayMark Shortcut action by action, using it, what each notification means, keeping the key safe, troubleshooting). Update `docs/devices.md` (key access), `docs/sync-api.md` (the 403 and `reason`), `docs/inbox.md` (link to the iOS guide), `docs/deploy.md` or `operations.md` (revoke Inbox-only keys before rolling back past migration 14), and the README's doc list. Run the `curl` examples added to the docs against a dev build.

## 6. Integration

- [x] 6.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint, and the full Playwright suite (the user). Run the Firefox checklist's connection steps with an Inbox-only key and then a Full key (the user).
- [x] 6.2 Manual run on an iPhone (the user), following `docs/ios.md`: create an Inbox-only key, build the Shortcut, share a page from Safari and a link from another app, see "Saved to WayMark", see the bookmark in a desktop browser's WayMark Inbox after a sync, share it again and see "Already in your Inbox", then revoke the key and see the error.
