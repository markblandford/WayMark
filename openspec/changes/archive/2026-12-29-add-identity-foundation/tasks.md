# Tasks

Test names below are the Go test functions or Playwright test titles each scenario maps to. Write each test before or with the code it covers.

Docs updated by this change (each is written in the group that introduces what it describes, and every command added to a doc is run as written):
- `README.md`: links to the docs below
- `docs/development.md`: prerequisites, building, the dev build, running tests
- `docs/deploy.md`: configuration, Cloudflare Access setup, container
- `docs/operations.md`: managing users and the recovery CLI
- `docs/devices.md`: creating, using and revoking device keys

## 1. Skeleton

- [x] 1.1 Run `go mod init` at the repo root, and add `modernc.org/sqlite`; verify `go version` and `go build ./...` succeed
- [x] 1.2 Create `cmd/waymark/main.go` with `serve` and `user` subcommands (stubs) and a `.gitignore` (binaries, `*.db`, `e2e/node_modules`); verify `go run ./cmd/waymark serve --help` prints usage
- [x] 1.3 Implement `internal/config` (env parsing, prod requires Access team domain and AUD; `user` subcommands need only `WAYMARK_DB`); verify `TestLoad_RequiresAccessConfigInProd` and `TestLoad_UserCommandsIgnoreAccess` pass
- [x] 1.4 Implement `internal/db` (open, pragmas, embedded migrations tracked by `user_version`) with `0001_users.sql` and `0002_api_keys.sql`; verify `TestMigrate_FreshDB` and `TestMigrate_Idempotent` pass against a temp SQLite file
- [x] 1.5 Write `docs/development.md`: prerequisites (Go 1.27, Node), `go build ./cmd/waymark`, `go test ./...`; verify by running each documented command as written from a clean checkout

## 2. Users

- [x] 2.1 Implement the `internal/users` store (create, get by email lowercased, list, set admin, disable/enable) with `TestCreate_EmailUniqueIgnoresCase` and `TestCreate_RejectsInvalidEmail`
- [x] 2.2 Implement the last-enabled-admin rule in the store with `TestSetAdmin_RefusesLastAdmin` and `TestDisable_RefusesLastAdmin`
- [x] 2.3 Implement `users.Bootstrap` with `TestBootstrap_CreatesAdmin`, `TestBootstrap_Idempotent`, `TestBootstrap_NewEmailKeepsOldAdmin`, `TestBootstrap_ReenablesDisabledEmail`, and `TestBootstrap_NoAdminNoEmailFails`
- [x] 2.4 Wire the `user` subcommands (`list`, `add`, `enable`, `grant-admin`) to the store with `TestCLI_RecoverAdmin` and `TestCLI_AddInvalidEmail` (exit code and message); verify the commands work on a DB that a running server has open (WAL)
- [x] 2.5 Write the recovery section of `docs/operations.md`: each `waymark user ...` subcommand, the `docker exec` form, and the "locked out" walkthrough; verify by running every documented subcommand against a temp DB and checking the output matches the doc

## 3. Access authentication

- [x] 3.1 Implement the JWT verifier in `internal/auth/access.go` (stdlib RS256, algorithm from the key, iss/aud/exp/nbf with 60 s leeway) with table-driven `TestVerify` covering: valid, missing, tampered signature, wrong issuer, wrong audience, expired, `alg: none`, HS256 with the public key, unknown kid
- [x] 3.2 Implement the key cache (startup fetch, hourly refresh, refetch on unknown kid at most every 30 s) against an `httptest` key server with `TestKeyCache_RotatesOnUnknownKid` and `TestKeyCache_RateLimitsRefetch`
- [x] 3.3 Implement the web-auth middleware (header, then verify, then user by lowercased email; 401/403/503) and the request-context user helpers with `TestWebAuth_ValidJWT`, `TestWebAuth_MissingJWT`, `TestWebAuth_InvalidJWT`, `TestWebAuth_EmailCaseInsensitive`, `TestWebAuth_UnknownEmail403`, `TestWebAuth_DisabledUser403`, and `TestWebAuth_NoKeysFailsClosed503`
- [x] 3.4 Add `http.CrossOriginProtection` to web routes with `TestWebAuth_CrossSitePostRejected`
- [x] 3.5 Write `docs/deploy.md`:
  - every environment variable (required, default, example);
  - creating the Access application and finding its audience tag;
  - the bypass policy for exactly `/api/ext/*`;
  - recommending a Cloudflare Tunnel over a published port;
  - the container run command with the `/data` volume.

  Verify by building the image and running the documented command with placeholder Access values, and by checking that the startup errors for each missing required variable match the doc. Also check that a web request gets 503 and `/api/ext/me` without a key gets 401.

## 4. Device API keys

- [x] 4.1 Implement `internal/apikeys` (generate `wm_` with 32 bytes, SHA-256 hash, prefix, create, list by owner, revoke by id and owner, throttled last-used) with `TestGenerate_Format`, `TestStore_NoPlaintextKey`, `TestStore_LastUsedThrottled` (injected clock), and `TestRevoke_OtherOwnerNoRows`
- [x] 4.2 Implement the API-key middleware for `/api/ext/*` and `GET /api/ext/me` with `TestAPIAuth_ValidKey`, `TestAPIAuth_MissingMalformedUnknown401`, `TestAPIAuth_AccessJWTAlone401`, `TestAPIAuth_DisabledOwner401`, and `TestAPIAuth_WorksWithoutAccessKeys`
- [x] 4.3 Build the devices page (list, create with name, shown-once panel, revoke) with `TestDevicesPage_KeyShownOnce`, `TestDevicesPage_NameRequired`, `TestDevicesPage_RevokeImmediate`, `TestDevicesPage_RevokeOtherUser404`, and `TestDevicesPage_ListsOnlyOwnKeys`
- [x] 4.4 Write `docs/devices.md`: creating a key (shown once, one per browser install), checking it with `curl -H "Authorization: Bearer wm_..." <host>/api/ext/me`, and revoking it (and what revoking does not do). Verify by running the documented `curl` against a dev build with a real key, before and after revoking it (200, then 401)

## 5. Admin page

- [x] 5.1 Add `requireAdmin` and the admin users page (list, add with the Access-policy reminder, disable/enable, grant/remove admin) with `TestAdmin_NonAdmin403`, `TestAdmin_AddUser`, `TestAdmin_AddInvalidEmail`, `TestAdmin_GrantAdmin`, and `TestAdmin_LastAdminProtected`
- [x] 5.2 Make disabling a user revoke their keys in the same transaction, with `TestDisable_RevokesKeysKeepsUser` (store) and `TestAdmin_DisableThenKeyRejected` / `TestAdmin_ReenableKeepsKeysRevoked` (handler)
- [x] 5.3 Write the user-management section of `docs/operations.md`:
  - `WAYMARK_ADMIN_EMAIL` bootstrap behaviour;
  - adding a user in both WayMark and the Access policy;
  - disabling, re-enabling and admin rights;
  - the last-admin rule.

  Verify by following the documented steps in a dev build and checking that each outcome matches the doc. No new commands.

## 6. Dev build

- [x] 6.1 Add `internal/auth/dev.go` (`//go:build dev`) and `nodev.go` (`//go:build !dev`) with the test user `dev@localhost` (admin) and the `serve` tripwire; verify with `go test -tags dev` for `TestDev_ServesTestUser`, `TestDev_APIStillNeedsKey`, `TestDevTripwire_NonLoopback`, and `TestDevTripwire_AccessConfigured`
- [x] 6.2 Add the production-build guard test `TestProd_NoTestUserWithoutJWT` (runs without tags), and verify that both `go test ./...` and `go test -tags dev ./...` pass
- [x] 6.3 Add the dev-build section to `docs/development.md`: `go run -tags dev ./cmd/waymark serve`, the test user, why it refuses non-loopback addresses and Access settings, and `go test -tags dev ./...`. Verify by running each documented command, including that `WAYMARK_LISTEN=0.0.0.0:8080` is refused with the documented error

## 7. End-to-end and README

- [x] 7.1 Set up `/e2e` (Playwright, TypeScript, Chromium) to build and start `waymark serve` with `-tags dev` on loopback using a temp DB; verify `npx playwright test` runs an empty suite
- [x] 7.2 Add Playwright tests "admin adds a user" and "create device key and call /api/ext/me" (key read from the shown-once panel, then used with `fetch`); verify both pass
- [x] 7.3 Add the end-to-end section to `docs/development.md` (`npm ci`, `npx playwright install chromium`, `npx playwright test` in `/e2e`); verify by running the documented commands as written from a clean `e2e/`
- [x] 7.4 Add a "Documentation" section to `README.md` linking to `docs/development.md`, `docs/deploy.md`, `docs/operations.md`, and `docs/devices.md`; verify every link resolves to an existing file
- [x] 7.5 Integration check:
  - run all Go tests (`go test ./...` and `go test -tags dev ./...`) and Playwright tests (`npx playwright test` in `/e2e`);
  - re-run every command in the four docs once more against the final build, to catch drift from later groups.

  Verify everything passes. There is no extension code yet, so there are no `node:test` or Firefox checks.

## Workflow follow-up

- Archive the change after review, which creates `openspec/specs/{user-accounts,web-authentication,device-api-keys,dev-authentication}`.
- Then trim the identity section of `openspec/config.yaml` down to its cross-cutting constraints, as the comment there says.
