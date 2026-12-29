# Proposal

## Why

Saving a bookmark should be possible from anywhere, not only from a desktop browser with the extension: from a phone, or from the web view on any computer. The sync model fixes how: the server's only change of its own to the tree is adding to a fixed **"WayMark Inbox"** folder, and browsers then pick that up through the existing sync. This change builds that server side. The Android share target and an iOS Shortcut recipe come later and will use the same API.

## What Changes

- **`POST /api/ext/inbox`** (device key) saves a URL, with an optional title, to the Inbox.
- **The web view gains an "Add bookmark" page** that does the same. It can be pre-filled through its URL (`/add?url=…&title=…`), which later entry points can reuse.
- **Every save creates a new version:** the current tree with the bookmark at the top of the Inbox. It runs in one transaction, like every other tree write, so it can't race a push. Browsers apply it at their next check.
- **Finding the Inbox.** The server looks for a folder titled exactly "WayMark Inbox" directly in any root. If there isn't one, it creates it at the start of the Toolbar. Users can move it to another root, and saves follow it there.
- **Duplicates:**
  - a URL already in the Inbox isn't added again;
  - a URL found elsewhere in the bookmarks *is* added, and the response says where it already is.
- **Input:**
  - the URL is required, and gets `https://` if it has no scheme;
  - a missing title becomes the URL;
  - the same length and tree limits apply as for pushes.
- **Version origin:** History shows "added to Inbox from <device>" or "added to Inbox from the web view".
- Out of scope:
  - the Android share target (PWA), and iOS Shortcut documentation;
  - fetching page titles;
  - extension changes (none are needed).

## Capabilities

### New Capabilities

- `tree-inbox`: saving bookmarks to the WayMark Inbox through the API and the web view, including how the folder is found or created, duplicate handling and input rules.

### Modified Capabilities

- `tree-sync`: "Versions record their origin" gains Inbox saves.
- `tree-history`: "History list" shows the Inbox origin.

## Impact

- **Code:**
  - a `0005_inbox_origin.sql` migration, rebuilding `tree_versions` with an `inbox_via` origin;
  - `internal/tree/inbox.go`: a pure tree edit plus a store method;
  - `POST /api/ext/inbox`;
  - `GET` and `POST /add` web pages, and an **Add bookmark** link in the navigation.
- **Dependencies:** none new.
- **Docs:**
  - `docs/sync-api.md`: the endpoint;
  - new `docs/inbox.md`: using the Inbox;
  - `docs/extension.md`: the Inbox folder appears in the Toolbar;
  - a link from `README.md`.
- **Behaviour to note:** a browser that has unpushed edits when an Inbox save lands gets the usual conflict choice. That's inherent to last-writer-wins, and rare given the 30-second push window.
