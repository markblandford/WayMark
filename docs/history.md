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

## Downloading and restoring from a file

You can keep your own copy of any version or snapshot, and restore it later, even after WayMark has pruned it.

**Download:** on **History**, select **Download** next to a version or a saved snapshot. Your browser saves a WayMark file, such as `waymark-version-42-2027-03-03.json`. It's a readable JSON file holding:
- the bookmarks: every folder, bookmark and separator in the toolbar, menu, other and mobile folders, in order;
- what it is: version or snapshot, its number, when it was saved, and from which device.

It doesn't hold notes, tags or page captures; those belong to pages, and come back when the bookmarks do (a removed page keeps its note). Pruned versions can't be downloaded: their bookmarks are gone.

**Restore from a file:**
1. On **History**, under **Restore from a file**, choose the file and select **Check file**.
2. WayMark checks it and shows what it holds, for example "Version 42 from Laptop Chrome, 3 Mar 2027" with "1,204 bookmarks in 30 folders", next to your current bookmarks. Nothing has changed yet.
3. Select **Restore this file** to make its bookmarks a new version, or **Cancel**. An upload you don't confirm is discarded after an hour.

History lists the new version as "restored from a file (version 42 from Laptop Chrome, 3 Mar 2027)". It's a restore like any other: your previous bookmarks stay in History, and your browsers follow it as described below. A file identical to your current bookmarks changes nothing.

**Files WayMark refuses,** changing nothing:

| Message | Why |
|---|---|
| This isn't a WayMark file… | It isn't a file downloaded from History. A browser's bookmarks file (`.html`) can be imported straight into a browser instead; WayMark then syncs it from there |
| This file is from a newer version of WayMark. | Update WayMark first |
| The file is larger than 10 MB. | The same limit as a sync |
| A message naming a bookmark, such as `toolbar[0]: bookmark has no url` | The file was edited or damaged, and its bookmarks break the rules a sync must follow |

## What a restore does to your browsers

A restore creates a new current version, and browsers that sync with WayMark pick it up:

- A browser with **no changes waiting to be sent** applies it at its next check: when you come back to the browser, or with **Sync now**. Only what differs is changed.
- A browser **with** waiting changes asks you to choose: **Use WayMark's bookmarks**, which saves the browser's bookmarks as a snapshot first, or **Keep this browser's**, which makes the browser's bookmarks current again and leaves the restore in History.

### Sync this browser now

After a restore (of a version, a snapshot or a file), History shows **Sync this browser now** beside the confirmation, if the browser you're using has the WayMark extension set up for this server. Selecting it syncs this browser straight away, without opening the extension, and says what happened:

| Message | Meaning |
|---|---|
| This browser now has the restored bookmarks. | Done |
| This browser has changes of its own. Open the WayMark extension to choose which bookmarks to keep. | Nothing changed yet: choose in the extension, as above |
| The extension's device key wasn't accepted… | Fix the key in the extension's options (see [devices.md](devices.md)) |
| The extension didn't answer… | Use **Sync now** in the extension instead |

It only syncs the browser you're using. Your other browsers pick up the restore at their next check. In a browser without the extension, or on a phone, the button doesn't appear.

See [extension.md](extension.md#conflicts). For other API clients, a restore shows up as a 409 on their next push (see [sync-api.md](sync-api.md)).
