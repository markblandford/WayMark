# Proposal

## Why

Every later WayMark feature (sync, pages, labels, capture) stores records that belong to a user and is reached either through Cloudflare Access (web view) or with a device API key (extension). None of that can be built safely until every request resolves to one internal user ID, so identity comes first.

## What Changes

- Minimal server skeleton: Go module, single binary, HTTP server, SQLite database with schema migrations. There is no code yet, so this change creates it.
- Users with an internal ID, a unique email, an admin flag and an enabled/disabled state.
- Web requests authenticated by validating the Cloudflare Access JWT, then matched to a user by email. Unknown or disabled users are refused. Users are never created automatically.
- Bootstrap admin from `WAYMARK_ADMIN_EMAIL` at startup.
- Admin web page to add users, disable or re-enable them, and grant or remove admin, with the last enabled admin protected.
- Recovery CLI subcommands, run against the database file, for when the web view is unreachable (for example, locked out).
- Device API keys for `/api/ext/*`: created in the web view and shown once, stored only as hashes, named, with created/last-used times, and revocable. A minimal authenticated endpoint lets a client check its key.
- Development-only test user, compiled only into dev builds, which refuse to start when they look like production.
- Out of scope: bookmark sync, pages, labels, content fetching, mobile, backups, and the browser extension itself.

## Capabilities

### New Capabilities

- `user-accounts`: users, the bootstrap admin, admin management of users, and the recovery CLI.
- `web-authentication`: resolving a web request to a user via the Cloudflare Access JWT.
- `device-api-keys`: issuing, using and revoking per-install API keys for the extension API, scoped to their owner.
- `dev-authentication`: the development-only fixed test user and the safeguards that keep it out of production.

### Modified Capabilities

None. There are no existing specs.

## Impact

- New code: Go module at the repo root (`cmd/waymark`, `internal/...`), SQLite schema, HTML templates for the account, device-key and admin pages, and a minimal Playwright setup in `/e2e`.
- Dependencies: `modernc.org/sqlite`, which is already named in the project stack. No new third-party dependencies. JWT verification uses only the standard library (see design.md).
- Configuration (environment): Access team domain and audience tag, `WAYMARK_ADMIN_EMAIL`, database path, listen address.
- Deployment: Cloudflare Access must have a bypass policy for `/api/ext/*` only, and every new user must also be allowed by the Access policy.
- Docs (new): `docs/development.md`, `docs/deploy.md`, `docs/operations.md`, `docs/devices.md`, plus links from `README.md`.
- Tooling: Go 1.27 (current stable) is installed. Node is present for Playwright.
