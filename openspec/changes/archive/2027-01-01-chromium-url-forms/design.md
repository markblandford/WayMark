# Design

## Context

- **Measured Chromium behaviour** (a throwaway profile, `chrome.bookmarks.create`, 15 sample addresses): rewritten were `https://Example.com` → `https://example.com/`, a bare domain gains `/`, `HTTPS://EXAMPLE.COM/Path` → `https://example.com/Path`, `:443` dropped, `bücher.example` → `xn--bcher-kva.example`, spaces → `%20` (also in `file:`), leading and trailing spaces trimmed, `about:config` → `chrome://config/`, `chrome://settings` → `chrome://settings/`. Unchanged: `javascript:`, `place:`, `#`/`?` endings, user info.
- **The flow:** `sync.ts` reads the browser (`mapTree`) into neutral roots, hashes them (`treeHash` of `canonical`) to detect local changes against `synced.hash`, and applies WayMark's tree with `applyTree`: `plan` (match existing nodes to targets by exact `url` and title; update when `url` or title differ) → `execute` → read back and compare `canonical(mapped) === canonical(target)`; unequal gives the "changed while WayMark was updating them" error.
- **With Chromium's rewriting,** the read-back differs, so the apply "fails"; at the next sync `plan` would also see every rewritten bookmark as needing an update, forever.
- **Tests** use `FakeBookmarks` (`chromium` or `firefox` flavour), which stores addresses as given.

## Goals / Non-Goals

**Goals:**
- Syncing works in Chromium whatever spelling WayMark has.
- WayMark's stored spelling only changes when the user changes an address.

**Non-Goals:**
- Making Firefox-only addresses (`about:`, `place:`) work in Chromium; they stay as Chromium stores them there, and as Firefox saved them in WayMark.
- Changing the server (it stores addresses as pushed).

## Decisions

### 1. The URL key

`src/urlkey.ts`:

```ts
/** The form a browser stores an address in, for comparing addresses. */
export function urlKey(url: string): string
```

- Trim; `about:x` → `chrome://x` (then parsed like other URLs, so a trailing `/` is added as Chromium does); parse with `new URL()` and return `.href`; if it doesn't parse, return the trimmed string.
- `new URL()` is the WHATWG parser that Chromium's bookmark store uses, in the service worker and in Node, so tests and browsers agree.
- **Why not normalise before sending to the browser:** the browser would store the same thing, but WayMark would still hold the original, and the local hash would still differ. The key is for comparing only.

### 2. Applying: match and check by key

- `plan.ts`: the three exact `url` comparisons (finding a matching existing bookmark, and deciding an update) compare `urlKey(a) === urlKey(b)`. A bookmark whose only difference is spelling is left alone, so later syncs don't update it again.
- `apply.ts`: the check compares `canonicalKeyed(mapped)` with `canonicalKeyed(target)`, the canonical form with every URL replaced by its key. When they still differ, it finds the first differing node in tree order and returns it as `differs: { path: 'Toolbar › Work', title: 'Go blog' }`.

### 3. Keeping WayMark's spelling

`State` gains `urlForms?: Record<string, string>`: for addresses whose browser spelling differs from WayMark's, key → WayMark's spelling.
- **Learned** after a successful apply (and after recording a version that's identical up to keys): for each bookmark in the target whose `url !== ` the browser's stored form, `urlForms[urlKey(url)] = url`. Entries no longer in WayMark's tree are dropped, so the map stays small.
- **Used** right after `mapTree` reads the browser, in `sync.ts` (and anywhere else that reads the local tree to push or hash): each bookmark's `url` whose key is in `urlForms` **and** whose spelling is the browser's own rewrite (its key equals the key of the stored original) becomes the original. A bookmark the user retyped to a different address has a different key, so it's sent as the browser has it.
- Hashes are computed after restoring, so `synced.hash`, the local hash and the server's tree agree.
- **Why a map and not the whole last-synced tree:** only rewritten addresses are kept, typically a handful of bytes per bookmark, and it needs no matching of bookmarks between trees.
- An install upgraded from an earlier version has no `urlForms`: its first Chromium apply learns them (the apply now succeeds), and nothing else changes.

### 4. The message

`sync.ts`'s apply failure becomes: "Sync didn't complete: 'Go blog' in Toolbar › Work isn't as WayMark has it. It will try again at the next check." (falling back to the old wording when no node is named). `status.ts` shows it as now.

### 5. The Chromium fake

`FakeBookmarks('chromium', { rewriteUrls: true })` stores `create`/`update` addresses through the same rewriting Chromium does (the measured cases above, implemented with `new URL()` plus the `about:` mapping and trimming), so unit tests reproduce the bug. It's on by default for the Chromium flavour.

### 6. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| The key | `urlkey.test.ts`: each measured case maps to Chromium's stored form; unchanged cases stay; unparseable strings pass through | Unit |
| First sync in Chromium of bookmarks from Firefox | `sync.test.ts` with the rewriting fake: a first sync choosing WayMark's bookmarks (un-normalised addresses) completes and records | Unit: reproduces the reported failure |
| Nothing changes at the next check | `sync.test.ts`: the next check makes no bookmark writes and no push; `plan` test: a rewritten spelling produces no update | Unit |
| A change in Chromium after syncing Firefox bookmarks | `sync.test.ts`: after syncing `about:config` and `https://Example.com`, a local addition is pushed with those two in WayMark's spelling; a bookmark the user retyped is pushed as retyped | Unit |
| A failed apply names the bookmark | `apply.test.ts`: a writer that renames a node during execute gives `differs` with the path and title; `sync.test.ts`: the message | Unit |
| End to end | Playwright `extension.spec.ts`: another device pushes `https://Example.com/Path` and `https://example.com/a b`; Sync now in Chromium completes ("Up to date"); after adding a bookmark in Chromium, the server's tree still has both addresses as pushed | Browser: real Chromium rewriting |

## Risks / Trade-offs

- **[Risk] A browser rewrites in a way the key doesn't model.** The apply would fail, but now names the bookmark, and the fake can be extended; Firefox's and Chromium's rewriting is covered by `new URL()` for web and file addresses.
- **[Trade-off] Firefox-only addresses in Chromium** open Chromium's version (`chrome://config/`), which doesn't exist there; they're still correct in Firefox and in WayMark.
- **[Risk] State growth.** `urlForms` holds only rewritten addresses still in WayMark's tree.

## Migration Plan

Release a new extension version (Firefox updates itself; reload Chromium). A Chromium browser whose first sync failed simply succeeds at its next check.
