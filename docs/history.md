# Bookmark history

Every time a device syncs a **changed** bookmark tree, WayMark keeps it as a new numbered **version**. A version is never changed, so if a browser wipes or scrambles your bookmarks, you can bring back an earlier version.

A sync that changes nothing doesn't create a version.

## How long history is kept

WayMark keeps:
- **every version** from the last 5 days;
- **the last version of each day** for the 10 days before that;
- **the last version of each month** for the year before that;
- and always **at least your newest 10 versions**, however old, including your current bookmarks.

**Saved snapshots** are kept for a year, and always at least the newest 10.

Older versions and snapshots are **pruned**: their bookmarks are deleted and they disappear from History. Once anything has been pruned, History says so. Pruning runs when WayMark starts and then every hour, and can't be undone; anything older can only come back from a server backup (see [deploy.md](deploy.md#backups-and-restoring)). Days and months are counted in UTC.

WayMark keeps a small record of each pruned version (its number, when it was made and by which device), so a browser that was offline for weeks still recognises where it left off and syncs normally.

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

## Saved snapshots

When a browser is about to have its bookmarks **replaced** by WayMark's, it first saves its own bookmarks as a **snapshot**. That happens on its first sync if you choose "Use WayMark's bookmarks", or when a conflict is resolved in WayMark's favour. Nothing that existed only in that browser is lost.

Snapshots appear in their own **Saved snapshots** section below the versions, newest first, with when they were saved, the device, why, and how many bookmarks and folders they hold. The section only appears when there is at least one.

- They are **not** versions: they never become your current bookmarks by themselves, and they don't affect syncing.
- **View** shows a snapshot's full tree, read-only, like a version.
- **Restore** makes a copy of it the new current version, labelled "restored from a snapshot from <device>". The snapshot itself stays in the list, and everything else in History is unchanged. Restoring a snapshot that equals your current bookmarks does nothing.

A snapshot identical to your current version is never saved, because there would be nothing new in it.

## What a restore does to your browsers

A restore creates a new current version, and browsers that sync with WayMark pick it up:

- A browser with **no changes waiting to be sent** applies it at its next check: when you come back to the browser, or with **Sync now**. Only what differs is changed.
- A browser **with** waiting changes asks you to choose: **Use WayMark's bookmarks**, which saves the browser's bookmarks as a snapshot first, or **Keep this browser's**, which makes the browser's bookmarks current again and leaves the restore in History.

See [extension.md](extension.md#conflicts). For other API clients, a restore shows up as a 409 on their next push (see [sync-api.md](sync-api.md)).
