# Browser extension

The WayMark extension **backs up** a browser's bookmarks to your WayMark server. Every time you change your bookmarks, the whole bookmark tree is sent to WayMark and kept as a version you can view and restore (see [history.md](history.md)).

In this release the extension **only reads** your bookmarks. It never creates, changes, moves or deletes them, so it can't damage your browser's bookmarks. Bringing bookmarks back into a browser comes in a later release.

Use it in **one browser**. If two browsers back up to the same account, the second one pauses (see [Statuses](#statuses)).

## Installing

The extension isn't in the browser stores yet. Build it first (see [development.md](development.md#browser-extension)):

```sh
cd extension
npm ci
npm run build
```

**Chromium (Chrome, Edge, Brave, Vivaldi):** open `chrome://extensions`, turn on **Developer mode**, select **Load unpacked**, and choose `extension/dist/chromium`. It stays installed across restarts.

**Firefox:** release versions of Firefox only accept unsigned extensions as **temporary** add-ons, which are removed when Firefox restarts. Open `about:debugging#/runtime/this-firefox`, select **Load Temporary Add-on…**, and choose `extension/dist/firefox/manifest.json`. For permanent use, back up from a Chromium browser for now, or use Firefox Developer Edition or Nightly with `xpinstall.signatures.required` set to `false`.

## Setting up

1. In WayMark, open **Devices** and create a key for this browser, for example `Laptop Chrome` (see [devices.md](devices.md)). Copy it.
2. Open the extension's **Options**. In Chromium, right-click the WayMark toolbar icon and select **Options**. Enter:
   - **Server address:** your WayMark address, such as `https://waymark.example.com`. Remote servers must use `https://`; `http://` is only accepted for `localhost` and `127.0.0.1`.
   - **Device key:** the key you copied. It's stored only in this browser.
3. Select **Save**. The browser asks you to allow access to your WayMark server: allow it. The extension asks for that one site only. If you decline, nothing is saved.
4. Select **Test connection**. It should say **Connected as** followed by your email.
5. Select **Back up now** for the first backup.

## What is backed up

The whole bookmark tree: folders, bookmarks, separators (Firefox), their order, titles, URLs and "added" dates. The browser's top-level bookmark folders map onto WayMark's four roots:

| WayMark | Chromium | Firefox |
|---|---|---|
| Toolbar | Bookmarks bar | Bookmarks Toolbar |
| Menu | (none) | Bookmarks Menu |
| Other bookmarks | Other bookmarks | Other Bookmarks |
| Mobile | Mobile bookmarks | Mobile Bookmarks |

Any other top-level folder, such as Chrome's company-managed bookmarks, is skipped, and the status says so.

## When backups happen

- About **30 seconds after you stop changing bookmarks**: adding, editing, moving or deleting. Several quick edits result in one backup.
- When you select **Back up now** in the popup or the options page.

There are **no** timed backups and no backup when the browser starts. If bookmarks changed while the extension wasn't running, for example through the browser's own sync, they're included in the next backup, because each backup sends the whole tree. The popup shows when the last backup happened.

A backup that changes nothing creates no new version.

## Restoring a version

Restoring a version in WayMark's History **doesn't change your browser's bookmarks** in this release, because the extension only reads them. After a restore, the next backup pauses (see below), so the restore isn't overwritten by accident. To get restored bookmarks back into the browser, open the version in History and copy what you need. Restoring into the browser automatically comes with full sync.

## Statuses

The toolbar popup, and the options page, show the current status. The toolbar icon has a badge only when something needs your attention.

| Status | Badge | Meaning and what to do |
|---|---|---|
| **Not set up** | | Open the options and connect to your server |
| **Ready** | | Connected but no backup yet: change a bookmark or select **Back up now** |
| **Backing up…** | | A backup is in progress |
| **Up to date** | | The last backup succeeded; the time, version and counts are shown |
| **Backup paused**: bookmarks were changed elsewhere | **II** | WayMark's current version didn't come from this browser: you restored a version in History, or another browser backed up. Backups stop so that nothing is overwritten silently. Select **Back up this browser anyway** to make this browser's bookmarks the current version; earlier versions stay in History |
| **Backup paused**: WayMark already has bookmarks for this account | **II** | This browser is new to an account that already has versions. Same choice: **Back up this browser anyway**, or leave it paused |
| **Device key not accepted** | **!** | The key was revoked or is wrong. Create a new key on the Devices page and save it in the options |
| **Backup failed** | **!** | The server couldn't be reached, didn't answer within 15 seconds, or refused the tree (its message is shown). There's no automatic retry: the next bookmark change or **Back up now** tries again |
