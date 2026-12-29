# Design

## Context

The repo has no code yet: only `README.md` and `openspec/`. See proposal.md (Why) for the motivation. The project context fixes the stack: Go standard library first, SQLite via `modernc.org/sqlite` (pure Go, so no cgo and a static binary), one container, no framework or ORM. The specs in this change define the behaviour; this document covers how it is built and tested.

## Goals / Non-Goals

**Goals:**
- A layout and patterns (config, migrations, middleware, templates, tests) that later changes extend rather than replace.
- One place that turns a request into a user ID, so every later handler and query receives it without knowing how it was derived.

**Non-Goals:**
- Any styling beyond plain, usable HTML.
- Fine-grained roles. There is only an admin flag.
- Rate limiting of failed API-key attempts. Keys are 256-bit random values, so guessing is not feasible. This can be revisited if logs show abuse.

## Decisions

### 1. Layout

```
cmd/waymark/main.go          subcommands: serve, user (recovery CLI)
internal/config/             env parsing and validation
internal/db/                 open, pragmas, embedded migrations (migrations/*.sql)
internal/users/              user store + rules (validation, last-admin)
internal/auth/               request -> user ID: access.go, apikey.go, dev.go (dev tag)
internal/apikeys/            key generation, hashing, store
internal/web/                handlers, templates (embedded), routing
e2e/                         Playwright (TypeScript)
```

`internal/` is a Go convention that the compiler enforces: packages under it cannot be imported from outside this module. It keeps the API surface honest.

Rules such as "last admin" and email validation live in `internal/users`, not in handlers, so the admin page and the CLI share them. This is what lets the recovery CLI enforce the same rules (spec: Recovery CLI).

### 2. Schema and migrations

Plain SQL files in `internal/db/migrations/0001_users.sql`, and so on, are embedded with `//go:embed` (a directive that compiles files into the binary). They are applied in order inside a transaction, and progress is tracked in SQLite's `PRAGMA user_version`. This needs no migration library. It can't roll back, but rollback means restoring a backup, which is the operational plan anyway.

```sql
users(id INTEGER PRIMARY KEY, email TEXT NOT NULL UNIQUE COLLATE NOCASE,
      is_admin INTEGER NOT NULL DEFAULT 0, disabled_at TEXT, created_at TEXT NOT NULL)
api_keys(id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id),
         name TEXT NOT NULL, hash BLOB NOT NULL UNIQUE, prefix TEXT NOT NULL,
         created_at TEXT NOT NULL, last_used_at TEXT, revoked_at TEXT)
```

- Emails are lowercased in Go before storing and comparing. `COLLATE NOCASE` is a second safety net for uniqueness.
- `prefix` holds the first 8 characters after `wm_`. It is shown in the key list so a user can tell keys apart, and it doesn't make guessing meaningfully easier.
- Pragmas: `foreign_keys=ON`, `journal_mode=WAL` (so the CLI and the server can use the file at the same time), and `busy_timeout`.

### 3. Request identity

A middleware puts the resolved user into the request's `context.Context`, which is Go's standard way to carry request-scoped values. Handlers read it with `auth.UserFrom(ctx)`. Store functions take `userID` as an explicit parameter and include `WHERE user_id = ?` in every query. That makes owner scoping visible in each query rather than implicit.

Routing uses the standard `http.ServeMux` patterns (method and wildcards):
- `/api/ext/` is wrapped by the API-key middleware only.
- Everything else is wrapped by the web-auth middleware (Access in production, the test user in dev).
- `/admin/` is additionally wrapped by `requireAdmin`.

### 4. Access JWT verification with the standard library

The JWT arrives in the `Cf-Access-Jwt-Assertion` header, which Cloudflare sets on every request it proxies through Access. The `CF_Authorization` cookie is ignored, which avoids a second input path.

Verification:
1. Split the token into its three parts and decode the header.
2. Find the key by `kid`. **The algorithm is taken from the key's `alg` in the key set** (`RS256` for Access), and the token must declare the same one.
3. Verify the signature with `crypto/rsa.VerifyPKCS1v15` over SHA-256.
4. Then check `iss == https://<team>.cloudflareaccess.com`, that `aud` contains the configured tag, `exp` and `nbf` (with 60 seconds of leeway), and that `email` is present.

- **Alternatives:**
  - `github.com/golang-jwt/jwt/v5` plus a key-set fetcher. These are well known, but they are two dependencies for about 150 lines covering a single algorithm.
  - Cloudflare's own SDK. It's too heavy for this.
- **Why hand-written is acceptable here:** no cryptography is implemented. Only parsing and claim checks are, and those are covered by table-driven tests. The tests include the known attacks: `alg: none`, an HS256 token "signed" with the public key, a stripped signature, and a wrong `kid`.
- **If Cloudflare adds another algorithm,** it is added by name next to RS256 in one place.

**Key cache.** Keys come from `https://<team>.cloudflareaccess.com/cdn-cgi/access/certs`.
- They are fetched at startup (failure is logged, not fatal) and refreshed every hour in the background.
- An unknown `kid` triggers an immediate refetch, but at most once every 30 seconds, guarded by a mutex.
- While keys are missing, web requests get 503 (spec: fail closed). The HTTP client has a 10-second timeout.
- The cache sits behind a small interface, so tests point it at an `httptest.Server` that serves generated keys.

### 5. Device API keys

- **Format:** `wm_` followed by 32 random bytes from `crypto/rand`, encoded with base64url without padding (43 characters).
- **Storage:** SHA-256 of the whole key string, saved in `hash` with a unique index.
- **Lookup:** hash the presented key and look it up by `hash`, joined to `users` to check `disabled_at` and `revoked_at`.
  - Looking up by hash means comparison timing reveals nothing usable. An attacker would need a preimage of the hash to exploit it.
  - A plain hash rather than bcrypt or argon2 is correct here, because the input has 256 bits of entropy (this was decided during exploration).
- **Format check first:** keys that are malformed, or don't start with `wm_`, are rejected before any database query.
- **Last used:** updated only if the stored value is more than a minute old. That's one cheap conditional `UPDATE`, which avoids a write on every request.
- **Revoking:** `UPDATE api_keys SET revoked_at=? WHERE id=? AND user_id=?`. Zero rows affected returns 404, so the owner check and the existence check look the same from outside.
- **Disabling a user** revokes all of their keys in the same transaction.

### 6. Cross-site request protection

The web view uses `net/http`'s `CrossOriginProtection` (added in Go 1.25). It rejects unsafe-method requests whose `Sec-Fetch-Site` or `Origin` show a different origin. This avoids CSRF tokens in every form and is standard library. `/api/ext/*` doesn't use cookies, so it doesn't need it.

### 7. Dev build and tripwire

`internal/auth/dev.go` starts with `//go:build dev`, and `internal/auth/nodev.go` with `//go:build !dev`. Both define `func DevMode() bool` and the web-auth constructor. Only one of the two files is compiled, depending on whether `-tags dev` is passed, so production binaries contain no test-user code at all.

In the dev build, `serve` checks before listening:
- the listen address must resolve to loopback;
- no `WAYMARK_ACCESS_*` setting may be present.

Otherwise it exits non-zero. The test user (`dev@localhost`, an admin) is created on startup if it doesn't exist.

A production-build test (`go test` without tags) checks that `DevMode()` is false and that a request without a JWT gets 401. A dev-tagged test (`go test -tags dev`) covers the tripwire.

### 8. Configuration

All settings come from environment variables, parsed once into a struct and validated. Errors name the variable.

| Variable | Required | Notes |
|---|---|---|
| `WAYMARK_ACCESS_TEAM_DOMAIN` | prod | e.g. `myteam.cloudflareaccess.com` |
| `WAYMARK_ACCESS_AUD` | prod | Access application audience tag |
| `WAYMARK_ADMIN_EMAIL` | if no admin exists | bootstrap |
| `WAYMARK_DB` | no | default `/data/waymark.db` |
| `WAYMARK_LISTEN` | no | default `:8080` in prod, `127.0.0.1:8080` in dev |

The `user` subcommands need only `WAYMARK_DB`. They don't check Access settings, so recovery works even when Access is broken.

### 9. Templates

`html/template` files are embedded with `//go:embed` and parsed once at startup. Pages:
- **Account / devices:** list, create, revoke, plus a shown-once panel after creating a key.
- **Admin users:** list, add, disable or enable, grant or remove admin.
- **Error pages:** 401, 403 for an unknown account, 503.

After creating a key, the handler renders the key directly in its response instead of redirecting, so the key never ends up in a URL or a session.

## Test levels

Unit = Go `testing` package with no HTTP. Handler = `httptest` plus a real temporary SQLite file. E2E = Playwright against a dev build. No extension code changes in this change, so there are no `node:test` or Firefox checks.

| Spec / scenario | Level | Why |
|---|---|---|
| user-accounts: email uniqueness ignores case | Unit (users store, temp SQLite) | Rule in the store; needs the real UNIQUE/NOCASE behaviour |
| user-accounts: bootstrap (all five scenarios) | Unit (users.Bootstrap, temp SQLite) | Startup logic, no HTTP involved |
| user-accounts: admin adds user, invalid email | Handler | Form handling, validation message and Access reminder are HTTP-visible |
| user-accounts: admin adds user | E2E | Key journey: admin manages users in the real UI |
| user-accounts: non-admin refused | Handler | Middleware ordering is only observable through HTTP |
| user-accounts: disable revokes keys, re-enable keeps them revoked | Unit (store) + Handler (key then 401) | Store guarantees the transaction; handler proves the effect at the API |
| user-accounts: admin grants admin | Handler | |
| user-accounts: last admin demote/disable | Unit (users rules) | Shared by CLI and web; test the rule once at its source |
| user-accounts: CLI recovery, CLI invalid input | Unit (run CLI `main` func with args, temp DB) | Exit code and output are the contract; no server needed |
| web-auth: config required | Unit (config.Load) | Pure validation |
| web-auth: valid / missing / tampered / issuer / audience / expired / alg | Unit (verifier, table-driven) + Handler (one valid, one invalid) | Verifier logic is pure; handler tests prove the middleware is wired in |
| web-auth: key rotation, refetch rate limit | Unit (cache with httptest key server) | Needs a controllable key endpoint |
| web-auth: fail closed, extension API unaffected | Handler | Status codes per route group |
| web-auth: email case, unknown email, disabled user | Handler | User lookup plus the 403 page |
| web-auth: forged cross-site post | Handler (set `Sec-Fetch-Site: cross-site`) | Browsers set the header; httptest can simulate it reliably |
| device-keys: shown once, name required | Handler | Page content |
| device-keys: create, then call `/api/ext/me` | E2E | Key journey: the copy/paste flow the extension will rely on |
| device-keys: database leak | Unit (store: scan all columns for the key) | Direct check of what is stored |
| device-keys: valid / missing / malformed / unknown / JWT-only / disabled owner | Handler | Bearer parsing and the 401 contract |
| device-keys: last-used | Unit (store, injected clock) | One-minute throttle needs a controllable clock |
| device-keys: revoke works immediately, others unaffected | Handler | |
| device-keys: owner scoping (revoke, list) | Handler | Proves the scoping reaches the HTTP surface |
| dev-auth: dev request as test user, API still needs a key | Handler with `-tags dev` | Only exists in dev builds |
| dev-auth: prod build on loopback still requires Access | Handler without tags | Must run against the production build |
| dev-auth: tripwire (listen address, Access set) | Unit with `-tags dev` (serve preflight) | Startup check, no network needed |

Playwright runs against a dev build, because Access cannot exist locally. The Access path is covered by handler tests with generated keys. That's the right level, since Playwright would only be testing Cloudflare.

## Risks / Trade-offs

- [Hand-written JWT checks miss a case] → Table-driven attack tests (decision 4), the algorithm pinned per key, and the code kept in one small file to review.
- [Access bypass for `/api/ext/*` configured too broadly in Cloudflare, e.g. `/api/*`] → The server never trusts the path. Web routes always need a valid JWT, and the deployment docs state the exact bypass path.
- [Origin reachable directly, skipping Cloudflare] → Every web request is verified against Access keys, so a direct request has no valid JWT. Deployment docs recommend a Cloudflare Tunnel and no public port.
- [The dev tripwire blocks running a dev build in a container, which needs `0.0.0.0`] → Intended. Dev builds run on the host. A containerised dev setup would need an explicit exception, decided later.
- [Startup refuses when there is no admin and no bootstrap email] → Prevents an unusable install. The error names `WAYMARK_ADMIN_EMAIL`, and the CLI can also create an admin.
- [Email is the only link between Access and a user] → If an email changes, the CLI or the admin page adds the new email. Changing an email in place stays out of scope, as decided.

## Migration Plan

This is the first deployment, so there is nothing to migrate.
1. Create the Access application for the WayMark hostname, with a bypass policy for `/api/ext/*`.
2. Set the environment variables, mount `/data`, and start the container.
3. Sign in as the bootstrap admin.

Rollback is stopping the container. The database is new.

## Open Questions

- The exact Cloudflare Tunnel versus published-port setup is left to `docs/deploy.md`. It doesn't change the code.
