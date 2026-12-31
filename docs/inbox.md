# WayMark Inbox

The **WayMark Inbox** is a bookmark folder that WayMark itself adds to. Use it to save a page from somewhere that can't edit your browser's bookmarks, such as your phone or another computer, and file it properly later in your browser.

Every save becomes a new version in History (see [history.md](history.md)), and your browsers with the WayMark extension pick it up at their next check (see [extension.md](extension.md)).

## Saving from the web view

1. Open **Add bookmark** in WayMark.
2. Enter the **URL**. `https://` is added if you leave out the scheme, so `example.com/page` works. Optionally, enter a **Title**. Without one, WayMark fetches the page's own title, waiting up to 5 seconds (see [fetching.md](fetching.md)), and falls back to the URL. Pages on [ignored sites](ignored-sites.md) aren't fetched: their URL is the title.
3. Select **Save to Inbox**.

The page confirms "Saved to your Inbox as version N". If you already have that page bookmarked elsewhere, it also tells you where, for example "Also bookmarked in: Toolbar › Work". The page is still added to the Inbox.

### Pre-filled links

The form can be filled in from its address:

```
https://waymark.example.com/add?url=https://example.com/&title=Example
```

Opening such a link **only fills in the form**: nothing is saved until you select **Save to Inbox**. That makes it safe to use from shortcuts and bookmarklets. For example, this bookmarklet opens the form for the page you're on (replace the address with your WayMark's):

```
javascript:location.href='https://waymark.example.com/add?url='+encodeURIComponent(location.href)+'&title='+encodeURIComponent(document.title)
```

## Saving from an Android phone

Install WayMark from Chrome's menu, and it appears in Android's share sheet: share a page from any app, check the filled-in form, and select **Save to Inbox**. See [android.md](android.md).

## Saving from an iPhone or iPad

Build the **Save to WayMark** Shortcut once, with an Inbox-only device key, and it appears in the share sheet. See [ios.md](ios.md).

## Saving through the API

Clients with a device key can save directly with `POST /api/ext/inbox` (see [sync-api.md](sync-api.md#save-to-the-inbox-post-apiextinbox)).

## Where the folder lives

The first save creates a folder called **WayMark Inbox** at the **start of the Toolbar** (the bookmarks bar). New items go to the top of it, newest first.

You can move the folder to another top-level location: the Toolbar, the Bookmarks Menu, Other bookmarks or Mobile. In Chromium, the Bookmarks Menu is WayMark's "Bookmarks Menu" folder (see [extension.md](extension.md#what-is-synced)). Saves follow the folder there. WayMark only looks for it **directly** in those places. Inside another folder it isn't recognised, and the next save creates a new Inbox in the Toolbar. Don't rename it either, for the same reason.

## Duplicates

- **Already in the Inbox:** nothing is added, and you're told "already in your Inbox". This checks the whole Inbox, including any sub-folders.
- **Bookmarked elsewhere:** it's still added to the Inbox, so it's there for you to triage, and WayMark tells you where else it is.

For now, addresses must match exactly to count as the same: `https://go.dev` and `https://go.dev/` are different.

## How browsers pick it up

An Inbox save is a new version, like a change from another browser:
- A browser with **no unsynced changes** applies it at its next check: when you come back to the browser, or with **Sync now**.
- A browser with **unsynced changes of its own** (edits from the last few seconds, before the extension sends them) asks you to choose, as for any conflict:
  - **Use WayMark's bookmarks** keeps the Inbox item. The browser's own changes are saved as a snapshot in History.
  - **Keep this browser's** keeps the browser's changes. The Inbox item stays in History, and you can save it again.

**Before any browser has synced:** if you save to the Inbox before setting up the extension anywhere, WayMark's first version holds only the Inbox. Your first browser then asks which bookmarks to keep. Set up the extension in your main browser first to avoid that.
