# Proposal

## Why

Chromium rewrites a bookmark's address when it saves it: it lowercases the host, adds `/` to a bare domain (`https://example.com` becomes `https://example.com/`), drops default ports, percent-encodes spaces, converts non-ASCII host names to punycode, and turns `about:` addresses into `chrome://`. Firefox keeps many addresses as they were saved. So when a Chromium browser applies bookmarks that came from Firefox, the check after applying finds differences and reports "Sync didn't complete: bookmarks changed while WayMark was updating them" on every sync. The first sync in Chrome fails for anyone whose bookmarks came from Firefox. Measured on Chromium: 10 of 15 sample addresses were rewritten.

## What Changes

- **The same address in another spelling is the same address.** The extension compares addresses by a **URL key**: the form a browser stores (WHATWG URL parsing, as Chromium does), with `about:x` and `chrome://x/` treated as one. It's used when applying (matching existing bookmarks, deciding whether one needs changing, and checking the result) and when deciding whether this browser's bookmarks differ from what it last synced.
- **WayMark keeps its own spelling.** After reading the browser's bookmarks, an address that is only the browser's rewrite of the address WayMark sent is replaced by WayMark's original. So a push from Chrome never rewrites every address in WayMark, and Firefox never receives `chrome://config/` in place of `about:config`. The extension remembers the originals of addresses it saw rewritten (a small map from URL key to original spelling) in its sync state.
- **A failed apply names the bookmark.** If the result still differs after allowing for rewrites, the message names the first bookmark that differs and where it is, for example "Sync didn't complete: 'Go blog' in Toolbar › Work isn't as WayMark has it. It will try again at the next check."
- **Tests reproduce Chromium:** the fake browser's Chromium flavour rewrites addresses the way Chromium does, and a Playwright journey syncs addresses Chromium rewrites.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `bookmark-sync`: addresses a browser rewrites when saving count as the same address; WayMark keeps its own spelling; a failed apply names the bookmark.

## Impact

- **Extension:** new `src/urlkey.ts`; `plan.ts` (matching and updating by URL key); `apply.ts` (the check, and the differing bookmark); `sync.ts` (restoring original spellings after reading the browser's tree, and remembering them after applying); `State` gains `urlForms`.
- **Tests:** `urlkey.test.ts`, `plan`/`apply`/`sync` tests with the Chromium-flavoured fake, and a Playwright journey in the extension project.
- **Docs:** `docs/extension.md` ("What is synced": addresses and Chromium's rewriting), the Firefox checklist only if Firefox behaviour changes (it doesn't).
- **Server:** unchanged.
