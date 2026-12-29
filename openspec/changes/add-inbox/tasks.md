# Tasks

Test names below are Go test functions or Playwright titles. Write each test before or with the code it covers.

Docs updated by this change (each written in the group that introduces what it describes; every command added to a doc is run as written):
- `docs/sync-api.md`: the Inbox endpoint
- `docs/inbox.md` (new): saving to the Inbox from the web view or the API, where the folder lives, duplicates, and the conflict note
- `docs/extension.md`: the Inbox folder appears at the start of the Toolbar
- `README.md`: link to `docs/inbox.md`

No extension code changes and no Firefox checklist: the extension already applies new versions.

## 1. Schema

- [x] 1.1 Add migration `0005_inbox_origin.sql` (rebuild `tree_versions` with `inbox_via` and the new origin CHECK) with `TestMigrate_FreshDB` and `TestMigrate_Idempotent` updated (user_version 5), and `TestMigrate_0005KeepsVersions` (versions of every existing origin identical after migrating; web save with a key, API save without a key, and two origins all refused)

## 2. Tree edit and store

- [x] 2.1 Add `NormalizeInboxInput` with table-driven `TestNormalizeInboxInput`: scheme added, existing schemes kept (`http:`, `javascript:`), blank title becomes the URL, empty URL refused, long URL and title refused
- [x] 2.2 Add pure `AddToInbox` with `TestAddToInbox_CreatesFolderAtToolbarStart`, `TestAddToInbox_NewestFirst`, `TestAddToInbox_FollowsMovedInbox` (other and menu roots, with toolbar checked first), `TestAddToInbox_NestedSameNameIsNotInbox`, `TestAddToInbox_AlreadyInInbox` (including in a subfolder), and `TestAddToInbox_AlsoInPaths`
- [x] 2.3 Implement `Store.SaveToInbox` (transaction, validate, origin) and the `InboxVia` field on `Version`, with `TestSaveToInbox_CreatesVersion`, `TestSaveToInbox_NoVersionsYet`, `TestSaveToInbox_AlreadyInInboxNoVersion`, `TestSaveToInbox_TreeLimitRefused`, `TestSaveToInbox_RecordsOrigin` (API with device, web without), and `TestSaveToInbox_ConcurrentWithPush` (goroutines: exactly one outcome order, no lost write)

## 3. API

- [x] 3.1 Add `POST /api/ext/inbox` with `TestInboxAPI_Created201`, `TestInboxAPI_AlreadyInInbox200`, `TestInboxAPI_AlsoIn`, `TestInboxAPI_Invalid400`, `TestInboxAPI_WrongContentType415`, `TestInboxAPI_NeedsKey401`, and `TestInboxAPI_ThenPushWithOldBase409`
- [x] 3.2 Add the Inbox endpoint to `docs/sync-api.md`; verify by running each documented `curl` against a dev build, checking that 201, already-in-inbox, also-in, and 400 match the doc

## 4. Web view

- [x] 4.1 Add `GET`/`POST /add`, the **Add bookmark** nav link, and the History origin text, with `TestAddPage_Prefilled` (escaped, nothing saved on GET), `TestAddPage_Saves`, `TestAddPage_AlreadyInInbox`, `TestAddPage_AlsoIn`, `TestAddPage_MissingURL400`, `TestAddPage_CrossSiteRejected`, and `TestHistoryPage_InboxOrigins`
- [x] 4.2 Write `docs/inbox.md` (saving from the web view and the API, pre-filled links, where the folder lives and moving it, duplicates, how browsers pick it up, the conflict note, and saving before any browser has synced), update `docs/extension.md` (the Inbox folder in the Toolbar), and link it from `README.md`. Verify by following the web-view steps in a dev build, running the documented pre-fill link, and checking every link resolves

## 5. End-to-end and integration

- [x] 5.1 Add Playwright tests "save to the Inbox from the web view" (web project: pre-filled `/add`, save, confirmation, the tree has the bookmark at the top of the Inbox) and "an Inbox save reaches the browser" (extension project: save via the API with another key, then Sync now, and the bookmark is in the browser's WayMark Inbox folder at the start of the Bookmarks bar). Verify both pass, using the user script outside the sandbox
- [x] 5.2 Integration check:
  - run `gofmt` and `go vet` (both builds), all Go tests (both builds), the extension tests, and the full Playwright suite (via the user script);
  - re-run every command added to `docs/sync-api.md` and `docs/inbox.md`.

  Verify everything passes.

## Workflow follow-up

- Archive the change, which creates `openspec/specs/tree-inbox` and updates `tree-sync` and `tree-history`.
- Then change the Inbox bullet in `openspec/config.yaml` (Sync model) from "Not built yet" to point at `specs/tree-inbox`.
