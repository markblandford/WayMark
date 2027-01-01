# Sync API

The browser extension, and any other client, reads and replaces the user's bookmark tree through `/api/ext/tree`. Each accepted upload becomes a numbered **version**. All versions are kept, and you can restore any of them from the web view (see [history.md](history.md)).

Every request needs a device key (see [devices.md](devices.md)):

```
Authorization: Bearer wm_...
```

A key is **Full** or **Inbox only** (see [devices.md](devices.md#key-access)). An Inbox-only key may only call `POST /api/ext/inbox`; every other request with it gets:

```
HTTP/1.1 403 Forbidden
{"error":"This key can only save to the Inbox","reason":"inbox-only-key"}
```

The examples below use a local dev build (see [development.md](development.md)) and a key in `$KEY`:

```sh
export WM=http://127.0.0.1:8080
export KEY=wm_...   # from the Devices page
```

## The tree format

A tree has exactly four roots, always present, each an ordered list of nodes:

| Root | Chromium | Firefox |
|---|---|---|
| `toolbar` | Bookmarks bar | Bookmarks Toolbar |
| `menu` | (none) | Bookmarks Menu |
| `other` | Other bookmarks | Other Bookmarks |
| `mobile` | Mobile bookmarks | Mobile Bookmarks |

A node is one of:

| `type` | Fields |
|---|---|
| `folder` | `title`, `children` (ordered nodes), optional `added` |
| `bookmark` | `title`, `url`, optional `added` |
| `separator` | none |

`added` is the time the browser says the item was added, in RFC 3339 (`2025-03-01T10:00:00Z`). Order is kept exactly. Any URL scheme is accepted, so bookmarklets (`javascript:`) and browser-internal URLs survive.

```json
{
  "toolbar": [
    {"type": "folder", "title": "Work", "added": "2025-03-01T10:00:00Z", "children": [
      {"type": "bookmark", "title": "Go", "url": "https://go.dev/"},
      {"type": "separator"}
    ]}
  ],
  "menu": [],
  "other": [],
  "mobile": []
}
```

Unknown roots, node types or fields are rejected, so mistakes surface instead of being silently dropped.

**Limits:**
- 10 MiB per request
- 100,000 nodes
- folders nested at most 25 deep
- titles up to 1,000 characters
- URLs up to 65,536 characters

## Pull: `GET /api/ext/tree`

```sh
curl -i -H "Authorization: Bearer $KEY" $WM/api/ext/tree
# HTTP/1.1 200 OK
# Etag: "0"
# {"version":0,"tag":"","roots":{"toolbar":[],"menu":[],"other":[],"mobile":[]},"current":null}
```

`current` summarises the current version: `null` when there's none yet, otherwise its bookmark and folder counts, when it was made, and where it came from, in the same words as History. The extension's first-sync step shows it:

```json
"current": {"bookmarks": 1204, "folders": 30, "createdAt": "2026-12-31T09:00:00Z", "from": "Laptop Chrome"}
```

`from` is a device's name, `"WayMark (Inbox)"` or a device name with `" (Inbox)"` for Inbox saves, or `"a restore"`.

A user who has never synced gets version 0 and four empty roots.

### Version identity

Every version has a number and a random **tag**, set when it's created. Together they identify it, written `N.tag`, such as `7.3fa9c2d1e07b` (version 0, no versions yet, is `0` with an empty tag).

The tag matters after a database is restored from a backup (see [deploy.md](deploy.md#backups-and-restoring)): the history goes back to an older version, and later numbers are created again. The new version 10 has a different tag from the version 10 a device synced before the restore, so the device can tell them apart.

The `ETag` header is the identity. To check cheaply whether anything changed, send the identity you already have in `If-None-Match`. If it's still current, the answer is `304 Not Modified` with no body:

```sh
curl -i -H "Authorization: Bearer $KEY" -H 'If-None-Match: "7.3fa9c2d1e07b"' $WM/api/ext/tree
# HTTP/1.1 304 Not Modified
# Etag: "7.3fa9c2d1e07b"
```

A number alone (`"7"`), or the same number with another tag, never matches: you get the full tree.

### Is my version still known?

Add `?synced=N.tag`, naming the version you last synced, and the response says whether the user's history still has that version with that tag:

```sh
curl -s -H "Authorization: Bearer $KEY" "$WM/api/ext/tree?synced=10.c3e05b7a9f12"
# {"version":12,"tag":"8b1d04e6a2c9","roots":{...},"current":{...},"syncedKnown":false}
```

`syncedKnown` is `false` when that version isn't in the history: the database was restored from a backup, or rebuilt. Don't apply the tree automatically then; the extension asks the user which bookmarks to keep. Without `?synced`, the field is left out.

## Push: `PUT /api/ext/tree`

Send the whole tree and the version it was based on, as `base` (its number) and `baseTag` (its tag), with `Content-Type: application/json`:

```sh
curl -i -X PUT -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"base":0,"roots":{"toolbar":[{"type":"bookmark","title":"Go","url":"https://go.dev/"}],"menu":[],"other":[],"mobile":[]}}' \
  $WM/api/ext/tree
# HTTP/1.1 200 OK
# Etag: "1.3fa9c2d1e07b"
# {"changed":true,"tag":"3fa9c2d1e07b","version":1}
```

| Response | Meaning | What to do |
|---|---|---|
| `200 {"version":N,"tag":T,"changed":true}` | Stored as version N with tag T | Remember N and T as your base |
| `200 {"version":N,"tag":T,"changed":false}` | Identical to the current version; nothing stored | Nothing |
| `409 {"error":"stale","current":N,"currentTag":T}` | Someone else pushed (or restored) since your base, or your base's tag isn't the current version's (a restore from a backup) | Pull, then push again on top of N if you still need to |
| `400 {"error":"..."}` | The tree is invalid; the message names the node, e.g. `toolbar[0].children[3]: bookmark has no url` | Fix the client |
| `413` | Body over 10 MiB | |
| `415` | Content-Type is not `application/json` | |
| `401 {"error":"unauthorized"}` | Missing, unknown or revoked key | Create a new key |

With `baseTag`, the push is accepted only if both the number and the tag are the current version's. Without it, only the number is checked, as older extensions expect; send it whenever you have it.

For a user with no versions yet, `base` can be `0` or left out. Once versions exist, a push without a base is refused with 409. This stops a new device from silently replacing the tree.

A stale push looks like this:

```sh
curl -i -X PUT -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"base":0,"roots":{"toolbar":[],"menu":[],"other":[],"mobile":[]}}' \
  $WM/api/ext/tree
# HTTP/1.1 409 Conflict
# {"current":1,"currentTag":"3fa9c2d1e07b","error":"stale"}
```

If two devices push on the same base at the same moment, exactly one wins and the other gets 409.

## Safety snapshots: `POST /api/ext/snapshots`

Before a client **replaces** a browser's bookmarks with WayMark's, it saves the browser's tree as a **snapshot**. That happens when a user chooses "Use WayMark's bookmarks" on first sync, or resolves a conflict in WayMark's favour. A snapshot never becomes the current version, has no version number and needs no `base`, so it never causes or answers a 409. Snapshots are listed in History, where they can be viewed and restored (see [history.md](history.md#saved-snapshots)).

Send the browser's whole tree, in the same format as a push, with a `reason`:

| `reason` | Use it… |
|---|---|
| `first-sync` | before using WayMark's bookmarks on a device's first sync |
| `conflict` | before resolving a conflict in WayMark's favour |

```sh
curl -i -X POST -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"reason":"first-sync","roots":{"toolbar":[{"type":"bookmark","title":"Only in this browser","url":"https://example.com/"}],"menu":[],"other":[],"mobile":[]}}' \
  $WM/api/ext/snapshots
# HTTP/1.1 201 Created
# {"id":1,"saved":true}
```

| Response | Meaning |
|---|---|
| `201 {"id":N,"saved":true}` | Stored as snapshot N |
| `200 {"saved":false,"current":V}` | Identical to current version V, so there's nothing unique to keep and nothing was stored. It's safe to replace the browser's bookmarks |
| `400 {"error":"..."}` | Invalid tree, a `reason` other than the two above, or a `base` field |
| `413`, `415`, `401` | As for a push |

Only replace the browser's bookmarks after a `201` or a `200` with `"saved":false`. On any other answer, keep the browser's bookmarks.

A snapshot with an unknown reason is refused:

```sh
curl -s -X POST -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"reason":"backup","roots":{"toolbar":[],"menu":[],"other":[],"mobile":[]}}' \
  $WM/api/ext/snapshots
# {"error":"\"reason\" must be \"first-sync\" or \"conflict\""}
```

## Save to the Inbox: `POST /api/ext/inbox`

Saves one bookmark to the user's **WayMark Inbox** folder as a new version. Use it from clients that can't edit a browser's bookmarks, such as a phone Shortcut. Browsers pick the new version up at their next check (see [inbox.md](inbox.md)). No `base` is needed: the server adds to its current version in one transaction.

```sh
curl -i -X POST -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"url":"https://go.dev/blog","title":"Go blog"}' \
  $WM/api/ext/inbox
# HTTP/1.1 201 Created
# {"added":true,"alsoIn":[],"version":2}
```

- **`url`** is required. Without a scheme it gets `https://` (`go.dev` becomes `https://go.dev`).
- **`title`** is optional; without it, the server fetches the page's title (waiting up to 5 seconds) and falls back to the URL (see [fetching.md](fetching.md)).
- The same length and tree limits apply as for a push.

| Response | Meaning |
|---|---|
| `201 {"added":true,"version":N,"alsoIn":[...]}` | Saved as version N. `alsoIn` lists folder paths where the URL was already bookmarked, such as `"Toolbar › Work"` |
| `200 {"added":false,"reason":"already-in-inbox","version":V}` | The URL is already in the Inbox; nothing changed |
| `400 {"error":"..."}` | Missing URL, too long, unknown fields, or the tree would exceed its limits |
| `413`, `415`, `401` | Request over 256 KiB, Content-Type not JSON, or the key isn't accepted |

Saving the same URL again:

```sh
curl -s -X POST -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"url":"https://go.dev/blog"}' $WM/api/ext/inbox
# {"added":false,"reason":"already-in-inbox","version":2}
```

## Search: `GET /api/ext/search`

Returns the key owner's pages that match a search, most relevant first. It uses the same syntax and ranking as the search box (see [search.md](search.md)).

```sh
curl -s -H "Authorization: Bearer $KEY" "$WM/api/ext/search?q=go+blog&limit=5"
# {"results":[{"id":2,"url":"https://go.dev/blog","title":"Go blog","domain":"go.dev","description":"","bookmarked":true}]}
```

- **`q`** is the search, URL-encoded. An empty search, or one with no words, returns `{"results":[]}`.
- **`limit`** is optional: from 1 to 100, 20 by default.
- **`title`** is the title WayMark shows for the page: the bookmark's, or the fetched title when the bookmark has none (see [fetching.md](fetching.md)). Results have no highlighting.
- **`id`** is the page's id: its WayMark view is at `/pages/{id}`.

| Response | Meaning |
|---|---|
| `200 {"results":[...]}` | The matches, possibly none |
| `400 {"error":"limit must be a whole number from 1 to 100"}` | Bad `limit` |
| `401` | The key isn't accepted |

## Captures: `POST /api/ext/captures`

Stores a capture of one of the key owner's pages: two small pictures and its text, as the browser extension makes them (see [capture.md](capture.md)). The page must exist, so its address must be bookmarked. The request is `multipart/form-data`, at most 1 MiB:

| Field | Required | Meaning |
|---|---|---|
| `url` | yes | The page's address (normalised as for pages, so tracking parameters don't matter) |
| `kind` | yes | `click` (the user asked: always replaces) or `auto` (refused if the page has a capture or its site is ignored) |
| `title`, `excerpt` | no | Up to 1,000 and 2,000 characters |
| `text` | no | The page's main text, plain UTF-8, up to 200 KB |
| `image`, `thumb` (files) | yes | WebP or JPEG (detected from the bytes; both the same type), at most 200 KB and 50 KB |

```sh
curl -s -H "Authorization: Bearer $KEY" \
  -F url=https://go.dev/blog -F kind=click -F title='The Go Blog' -F text='Posts about Go.' \
  -F image=@image.webp -F thumb=@thumb.webp \
  $WM/api/ext/captures
# {"kind":"click","pageId":2}
```

| Response | Meaning |
|---|---|
| `201 {"pageId":N,"kind":"..."}` | Stored |
| `400 {"error":"..."}` | A missing or invalid field, or an image that isn't WebP or JPEG |
| `404 {"error":"no page for this address: bookmark it first"}` | No such page |
| `409 {"error":"..."}` | An automatic capture that isn't needed |
| `413`, `401` | Over 1 MiB, or the key isn't accepted |

## Capture needed: `GET /api/ext/captures/needed`

Whether a bookmarked address should get an automatic capture: `true` only for an existing page with no capture, whose site isn't ignored. Otherwise `reason` says why: `no-page` (no such page, for example a bookmark that hasn't synced yet), `captured` or `ignored`.

```sh
curl -s -H "Authorization: Bearer $KEY" "$WM/api/ext/captures/needed?url=https://go.dev/blog"
# {"needed":false,"reason":"captured"}
```

## A page's note and tags: `GET` and `PUT /api/ext/pages`

`GET /api/ext/pages?url=` returns the key owner's page for an address (normalised as for pages), or 404:

```sh
curl -s -H "Authorization: Bearer $KEY" "$WM/api/ext/pages?url=https://go.dev/blog"
# {"id":2,"url":"https://go.dev/blog","title":"Go blog","notes":"","tags":[],"edits":0,"bookmarked":true,"capture":null}
```

`capture` is `null`, or the page's capture: `{"kind":"click","at":"2026-12-31T10:42:00Z"}` (see [capture.md](capture.md)). Its thumbnail is at `GET /api/ext/pages/{id}/thumb`, the same 160 px image the web view shows, or 404 without a capture:

```sh
curl -s -o thumb.webp -w '%{http_code} %{content_type}\n' -H "Authorization: Bearer $KEY" $WM/api/ext/pages/2/thumb
# 200 image/webp
```

`edits` counts how often the note or tags have been saved. `PUT /api/ext/pages/{id}` saves both, given the `edits` value they started from. Tags are sent as typed, comma-separated, and the same rules as in the web view apply. The request is JSON, at most 512 KiB.

```sh
curl -s -X PUT -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"notes":"Read the generics posts.","tags":"go, reading","edits":0}' $WM/api/ext/pages/2
# {"deleted":false,"edits":1}
```

If the page was saved elsewhere since (its `edits` moved on), nothing changes, and the answer is 409 with the current values. Merge, then send again with the new `edits`:

```sh
curl -s -X PUT -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"notes":"An older edit","tags":"","edits":0}' $WM/api/ext/pages/2
# {"edits":1,"error":"changed","notes":"Read the generics posts.","tags":["go","reading"]}
```

| Response | Meaning |
|---|---|
| `200 {"edits":N,"deleted":false}` | Saved; `edits` is the new count |
| `400 {"error":"..."}` | A note over 100,000 characters, a tag over 100, or missing `notes` or `edits` |
| `404` | No such page for this key's owner |
| `409 {"error":"changed","notes","tags","edits"}` | Changed elsewhere since; nothing saved |
| `413`, `401` | Over 512 KiB, or the key isn't accepted |

`GET /api/ext/tags` lists the owner's tags, for suggestions:

```sh
curl -s -H "Authorization: Bearer $KEY" $WM/api/ext/tags
# {"tags":["go","reading"]}
```

