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

Handler and database tests use a real temporary SQLite file in place of mocks, so no setup is needed.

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

The key user journeys are tested with Playwright in `/e2e`. Playwright builds a dev build itself, starts it on `127.0.0.1:18090` with a fresh temporary database, and drives Chromium against it. Go must be on your `PATH`.

From the repository root:

```sh
cd e2e
npm ci
npx playwright install chromium
npx playwright test
```

`npx playwright install chromium` downloads the browser once into Playwright's cache. On Linux, add `--with-deps` the first time if the browser fails to start because of missing system libraries.

The Cloudflare Access path can't run locally, so it's covered by the Go handler tests instead, which use generated signing keys.
