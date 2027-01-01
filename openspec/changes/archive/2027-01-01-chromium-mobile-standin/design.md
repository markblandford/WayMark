# Design

## Context

- **Measured** (a fresh Chromium profile with the extension): the root's children are `1` Bookmarks bar (`folderType: bookmarks-bar`) and `2` Other bookmarks (`other`) only; `chrome.bookmarks.get('3')` fails ("Can't find bookmark for id"), and creating with `parentId: '3'` fails ("Can't find parent bookmark for id"). Chrome only adds the Mobile root when it syncs with a phone.
- **The menu stand-in today** (`map.ts`, `plan.ts`): Chromium has no menu root, so WayMark's menu lives in a "Bookmarks Menu" folder, the **last** child of Other bookmarks, found by its remembered ID (`State.menuFolderId`) or, failing that, by being the last child with that title. `plan` adds it (`isMenu`) to Other's targets when the menu has contents and removes it otherwise; `applyTree` returns its ID; `sync.ts` records it.
- **A missing root** is skipped by `plan` (`if (!rootId) continue`), so WayMark's Mobile bookmarks are never written in such a browser, and the check after applying fails on the first of them.
- **The fake** (`FakeBookmarks('chromium')`) and `seed.ts` always have root `3`.

## Goals / Non-Goals

**Goals:**
- Mobile bookmarks sync through Chromium browsers without a Mobile folder, losing nothing.
- Browsers with the real folder behave as now.

**Non-Goals:**
- Creating Chrome's real Mobile folder (extensions can't).
- Changing Firefox behaviour.

## Decisions

### 1. Finding the stand-ins

`map.ts` gains `MOBILE_TITLE = 'Mobile bookmarks'` and a generalised `findStandIns(children, known: { menu?: string; mobile?: string })` for Other bookmarks' children:
- **By remembered ID first,** anywhere among Other's children (so a stand-in the user moved within Other is kept).
- **Otherwise by position and title among the last two children:** a folder titled `Bookmarks Menu` and a folder titled `Mobile bookmarks`, in that order (either may be absent). A folder of the user's own with the same title elsewhere in Other stays an ordinary folder.
- The Mobile stand-in is only looked for when the browser has **no** Mobile root. If it has one, a stand-in found by its remembered ID is read as part of Mobile bookmarks (its contents after the real folder's), and the next apply moves them into the real folder and removes the stand-in.

`mapTree(tree, { menuFolderId, mobileFolderId })` returns `mobileFolderId` like `menuFolderId`, and `roots.mobile` from the stand-in when there's no Mobile root.

### 2. Applying

`plan(native, target, { menuFolderId, mobileFolderId })`:
- When the browser has no Mobile root and `target.mobile` has contents, Other's targets end with the menu stand-in (if the menu has contents) and then `{ kind: 'folder', title: MOBILE_TITLE, children: target.mobile, isMobile: true }`, matched to the existing stand-in like `isMenu`. With no contents, the stand-in isn't a target, so an existing one is removed like any unmatched folder.
- `Plan` gains `mobile?: Ref`; `applyTree` returns `mobileFolderId`; `sync.ts` and `State` carry `mobileFolderId` exactly as `menuFolderId` (passed to `mapTree`, `applyTree` and `record`).
- **Why not make the stand-in's position fixed by ID only:** the last-children fallback lets a new install (or lost state) find an existing stand-in instead of creating a second one.

### 3. The fake and seeds

- `FakeBookmarks('chromium', { mobileRoot?: boolean })`: no root `3` by default, matching desktop Chromium; `mobileRoot: true` adds it (folderType `mobile`) for the real-folder case.
- `seed.ts` places Mobile bookmarks in the stand-in for a Chromium fake without a Mobile root (as it does for the menu), returning `mobileFolderId`.
- Existing tests that relied on root `3` either get `mobileRoot: true` or the stand-in, whichever they mean.

### 4. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Syncing Mobile bookmarks into Chrome without a Mobile folder | `sync.test.ts`: a first sync choosing WayMark's with two Mobile bookmarks completes; Other ends with the stand-in holding them | Unit: reproduces the reported failure first |
| A change sent from Chrome keeps them in Mobile | `sync.test.ts`: a bookmark added to the stand-in is pushed in `mobile`, and `other` has no "Mobile bookmarks" folder | Unit |
| Menu and Mobile stand-ins together | `map.test.ts` (both found, in order, by title and by ID); `plan.test.ts` (both created in order; both map back) | Unit |
| Mobile bookmarks become empty | `plan.test.ts`: the stand-in is removed | Unit |
| A browser with the real folder | `plan.test.ts` with `mobileRoot: true`: no stand-in; a leftover stand-in's contents move into the real folder | Unit |
| Property tests | `plan.property.test.ts`: random trees with Mobile contents reach the target in Chromium without a Mobile root | Unit |
| End to end | Playwright `extension.spec.ts`: another device pushes Mobile bookmarks; Sync now in Chromium completes; Other ends with "Mobile bookmarks"; a bookmark added there is pushed to `mobile` | Browser: real desktop Chromium, which has no Mobile root |

## Risks / Trade-offs

- **[Risk] A user's own folder called "Mobile bookmarks" at the end of Other** would be taken as the stand-in on a fresh install. Same trade-off as the menu stand-in; the remembered ID avoids it afterwards.
- **[Trade-off] Chrome shows WayMark's Mobile bookmarks as an ordinary folder** in Other bookmarks, not as Chrome's Mobile bookmarks.
- **[Risk] Chrome later starts syncing with a phone** and gains the real folder: covered by Decision 1's move-and-remove.

## Migration Plan

Release a new extension version (0.1.2). A Chrome whose sync failed completes at its next sync; nothing was recorded before.
