# Proposal

## Why

Desktop Chromium has no **Mobile bookmarks** folder unless it syncs with a phone through a Google account. Measured in a fresh profile: `getTree()` offers only the Bookmarks bar and Other bookmarks, `get('3')` fails, and creating a bookmark in it fails with "Can't find parent bookmark". WayMark's planning skips a root the browser doesn't have (written for the menu, which has a stand-in), so WayMark's Mobile bookmarks are never written in Chrome, and every sync fails with "Sync didn't complete: '…' in Mobile bookmarks isn't as WayMark has it". The test fake always had a Mobile bookmarks folder, so no test saw it.

## What Changes

- **A stand-in for Mobile bookmarks in Chromium,** like the one for the menu: when the browser has no Mobile bookmarks folder, WayMark's Mobile bookmarks live in a folder called **Mobile bookmarks** at the end of Other bookmarks (after the Bookmarks Menu stand-in, if there is one). It's only there while WayMark's Mobile bookmarks have contents, and it maps back to the real Mobile bookmarks whenever the browser is read, so WayMark and Firefox see no difference.
- **When the browser has the real folder** (Chrome syncing with a phone), WayMark uses it as now. If a stand-in exists from before, its contents are read as Mobile bookmarks and it's removed at the next apply.
- **The extension remembers the stand-in's ID,** as it does the menu's, so renaming or moving it doesn't lose it.
- **The Chromium test fake** has no Mobile bookmarks folder unless a test asks for one, matching desktop Chromium.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `bookmark-sync`: Chromium without a Mobile bookmarks folder keeps WayMark's Mobile bookmarks in a stand-in folder.

## Impact

- **Extension:** `map.ts` (finding both stand-ins at the end of Other bookmarks; `MOBILE_TITLE`; `Mapped.mobileFolderId`), `plan.ts` (creating, filling and removing the Mobile stand-in; keeping both stand-ins last, menu then mobile), `apply.ts` and `sync.ts` (carrying `mobileFolderId` like `menuFolderId`; `State.mobileFolderId`), `triggers.ts`/`background` wiring where `menuFolderId` is passed.
- **Tests:** the fake (`FakeBookmarks('chromium')` without root `3`; an option to have it), `seed.ts`, map/plan/sync tests, and a Playwright journey syncing Mobile bookmarks into Chromium.
- **Docs:** `docs/extension.md` ("What is synced": the table and the stand-ins list).
- **Release:** a new extension version (0.1.2).
