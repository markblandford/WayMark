# Design

## Context

- **Add bookmark** (`internal/web/add.go`, `templates/add.html`):
  - `GET /add` fills the form from `url` and `title` and never saves;
  - `POST /add` saves to the Inbox and redirects to `/add?saved=N`, `already=1` and `also=…`;
  - the address input has no `type`, so `waymark.css` (which styles `input[type=text|url|…]`) leaves it unstyled.
- **Auth:**
  - every web route is wrapped by `auth.WebAuth`, which verifies the Cloudflare Access token itself, and by `CrossOriginProtection`;
  - only `/api/ext/*` is outside it, and `docs/deploy.md` tells operators to bypass Access for that path alone;
  - so an Access bypass on any other path would still be refused by WayMark with 401.
- **Headers:** `securityHeaders` sets `default-src 'self'` (which covers `manifest-src`) and `Cache-Control: no-store`; `serveStatic` serves embedded files from `internal/web/static/` with a type and a `max-age`.
- **Icons:** `e2e/scripts/render-icons.mjs` renders `waymark.svg` with Playwright's Chromium into `extension/icons/icon-{16,32,48,128}.png`.
- **Chrome on Android:** installing from the menu hasn't needed a service worker since Chrome 108; Chrome builds a WebAPK from the manifest, and a GET share target is declared in the manifest alone.

## Goals / Non-Goals

**Goals:**
- Install from Chrome's menu, appear in the share sheet, land on a filled-in form.
- Nothing about WayMark becomes reachable without Access.

**Non-Goals:**
- A service worker, offline pages or an install prompt.
- Sharing files or images (the share target takes text only).
- A POST share target that saves directly.

## Decisions

### 1. The manifest and how it gets past Access

`internal/web/static/manifest.webmanifest`, served at `GET /manifest.webmanifest` with `application/manifest+json`, through `serveStatic`:

```json
{
  "name": "WayMark", "short_name": "WayMark",
  "id": "/", "start_url": "/pages", "scope": "/",
  "display": "standalone",
  "background_color": "#f8f9fa", "theme_color": "#074652",
  "icons": [
    { "src": "/static/icon-192.png", "sizes": "192x192", "type": "image/png" },
    { "src": "/static/icon-512.png", "sizes": "512x512", "type": "image/png" },
    { "src": "/static/icon-maskable-512.png", "sizes": "512x512", "type": "image/png", "purpose": "maskable" }
  ],
  "share_target": { "action": "/add", "method": "GET", "params": { "title": "title", "text": "text", "url": "url" } }
}
```

`layout.html` adds `<link rel="manifest" href="/manifest.webmanifest" crossorigin="use-credentials">` and `<meta name="theme-color" content="#074652">`.

- **Why `use-credentials`:** browsers fetch manifests without cookies by default, so Access would answer with its login page. With the attribute, the user's own Access cookie goes to their own host, and the route stays behind `WebAuth` like everything else.
- **Alternative: an Access bypass for the manifest and icons.** It's rejected as the default: it would need WayMark to serve those paths without a token (a new unauthenticated route), and it reveals that the host runs WayMark. The docs mention it only as a last resort, noting that it needs a WayMark change, made as a separate change if ever needed.
- **`id` and `scope` are `/`,** so the whole site opens inside the installed app, including `/add`.

### 2. Finding the address and title in a share

A pure function in `internal/web/add.go`:

```go
// sharedLink picks the address and title from what a share target sends.
func sharedLink(url, title, text string) (string, string)
```

- **Address:** `url` if it isn't empty, otherwise the first match of `https?://\S+` in `text`, with trailing `.,;:!?)]}'"` and closing quotes trimmed (links often end a sentence).
- **Title:** `title` if it isn't empty; otherwise `text` with the address removed, whitespace collapsed, and leading or trailing separators (`-`, `|`, `:`, `–`, `—`) and spaces trimmed. It's cut to 1000 characters, the form's `maxlength`.
- `addPage` calls it only when the request has `text`, so existing `/add?url=…&title=…` links behave exactly as before.
- **Why GET and a form, not POST:** the user chose to see the form first; a GET share target keeps saving as a deliberate POST that `CrossOriginProtection` already guards.

### 3. Icons

`render-icons.mjs` also writes into `internal/web/static/`:
- `icon-192.png` and `icon-512.png`: the mark on a transparent background, as now;
- `icon-maskable-512.png`: the mark scaled to fit inside the central 80 % circle (Android's safe zone) on a solid `gray-0` square, so cropping to any icon shape keeps the whole post.

The server serves them with `image/png`. The outputs are committed; the script is re-run only when the mark changes.

### 4. Phone layout

In `waymark.css`, under `@media (max-width: 40rem)`:
- **The nav** wraps onto lines; the search form takes the full width, and the user's email is hidden (it's on the Devices page).
- **Forms:** text inputs, including the address input (styled through `input:not([type])` as well), are the full width; buttons and inputs have a `min-height` of 44 px.
- `overflow-wrap: anywhere` on notices, so a long "also bookmarked in" path or address can't widen the page.

The `<meta name="viewport">` is already in the layout.

### 5. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Install from Chrome's menu | `TestManifest` (served with its type and caching; valid JSON with name, `start_url`, standalone, the three icons, each icon served as a PNG of the stated size); `TestLayout_LinksManifest` (the link has `crossorigin="use-credentials"`); manual install on a phone | Web: what we control is the file and the link; only a phone can confirm Chrome accepts them |
| The manifest is behind sign-in | `TestManifest_RequiresAccess`: no token, 401 | Web |
| Share a link from another app | `TestManifest` checks `share_target` (action `/add`, GET, the three params); manual share from two apps | Web plus manual: the share sheet exists only on Android |
| Address only in the text; separate; none | `TestSharedLink` (table: text only, trailing punctuation, title and text, no address, separators, very long text); `TestAddPage_FromShare` (the form shows the values and no version is created) | Unit for the parsing, web for the form |
| Save, then see it; shared twice | Playwright `share.spec.ts`: open `/add?text=…` at 360 × 740, tap Save to Inbox, see the confirmation; share again, see "already in your Inbox". The browser side is covered by the existing Inbox journeys | Browser: a real tap at phone size |
| Works at phone size | Playwright in `share.spec.ts`: no sideways scroll (`scrollWidth <= clientWidth`), fields span the width, Save to Inbox is at least 44 px tall, on the form and the confirmation | Browser: layout only exists in a browser |

## Risks / Trade-offs

- **[Risk] Chrome doesn't offer WayMark in the share sheet without a service worker.** The manual check catches it. The fallback is a minimal service worker that passes every request to the network, added with its own test, as a follow-up task in this change.
- **[Risk] Access session expired when sharing.** Android opens WayMark on `/add?…`, Access shows its login, then returns to the original address. The manual check confirms the form is still filled in afterwards; if Access drops the query, the docs say to share again after signing in.
- **[Trade-off] Chrome's background manifest-update checks may fail once the Access session has expired.** The installed app then keeps its current name and icon, and sharing still works. Accepted, to keep everything behind Access.
- **[Risk] Apps that share odd text** (several links, a link wrapped in text). Taking the first address and showing the form lets the user fix it before saving.

## Migration Plan

No data changes. Deploy the server; users install WayMark from Chrome's menu on their phone. Rollback is the previous build; an installed app then just opens WayMark without the share target working.
