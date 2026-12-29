# Bookmark history

Every time a device syncs a **changed** bookmark tree, WayMark keeps it as a new numbered **version**. Nothing is ever overwritten, so if a browser wipes or scrambles your bookmarks, you can bring back an earlier version.

A sync that changes nothing doesn't create a version.

## The History page

Open **History** in the WayMark web view. Versions are listed newest first:

| Column | Meaning |
|---|---|
| Version | The version number; the newest is marked **(current)** |
| Saved | When it was stored (UTC) |
| From | The device key that synced it (still shown if the key was later revoked), or "restored from version N" |
| Bookmarks / Folders | How many the tree contains, a quick way to spot a wipe |

Select **View** to see a version's full tree, read-only: each root (Toolbar, Menu, Other bookmarks, Mobile) with its folders, bookmarks and separators in order. Ordinary web bookmarks are links. Bookmarklets and browser-internal URLs are shown as text only.

## Restoring a version

Select **Restore** next to a version, or **Restore this version** when viewing it. WayMark makes a **copy** of it as a new current version:

```
before:  1  2  3  4  5 (current, the bad sync)
restore version 4
after:   1  2  3  4  5  6 (current = copy of 4, "restored from version 4")
```

- Every earlier version stays as it was, including the bad one. If you restored the wrong version, restore another.
- Restoring the version that is already current does nothing, and the page says so.

## What a restore does to your browsers

**In this release, restoring changes only WayMark's copy. It does not change the bookmarks in any browser.** The extension only backs up for now (see [extension.md](extension.md)):

- On its next backup, a browser sees that WayMark's current version didn't come from it. It **pauses** (badge **II**) rather than overwrite your restore.
- If you select **Back up this browser anyway**, the browser's bookmarks become the current version again. The restored version stays in History.
- To get restored bookmarks back into a browser, open the version in History and copy what you need.

Bringing a restored version back into your browsers automatically comes with full sync. For other API clients, a restore shows up as a 409 on their next push (see [sync-api.md](sync-api.md)).
