# Proposal

## Why

There's no way to save a page to WayMark from an iPhone. The Inbox API (`POST /api/ext/inbox`) already does the saving, and an iOS Shortcut can call it, but a Shortcut stores its device key in plain text, synced through iCloud and included whenever the Shortcut is shared. Today every device key has full access: reading all bookmarks, notes and tags, and replacing the bookmark tree. A Shortcut needs only to save to the Inbox, so its key should be able to do nothing more.

## What Changes

- **Inbox-only device keys:**
  - when creating a key on Devices, the user chooses **Full (browser extension)** or **Inbox only (phone Shortcut)**;
  - existing keys stay Full;
  - an Inbox-only key can call `POST /api/ext/inbox` and nothing else; every other extension API route answers `403` with "This key can only save to the Inbox", including routes added later;
  - the Devices page shows each key's access;
  - a key's access can't be changed: create a new key and revoke the old one.
- **The extension explains an Inbox-only key.** Test connection and setup say "This key can only save to the Inbox (for a phone Shortcut). Create a Full key on the Devices page for this browser.", and syncing treats it like a key that wasn't accepted.
- **`docs/ios.md`:** step-by-step instructions for building the "Save to WayMark" Shortcut in the Shortcuts app. It appears in the share sheet for web pages and links, sends the address to the Inbox, and shows "Saved to WayMark", "Already in your Inbox" or the server's error. The doc covers keeping the key safe: one key per phone, remove it before sharing the Shortcut, revoke it when changing phones.

Out of scope:
- other key scopes (read-only, search-only);
- a signed `.shortcut` file or an iCloud link;
- changes to how the Inbox saves.

## Capabilities

### New Capabilities

(none: the Shortcut is documentation over the existing Inbox API)

### Modified Capabilities

- `device-api-keys`: keys get an access level chosen at creation (Full or Inbox only); Inbox-only keys are refused everywhere except saving to the Inbox; the Devices page shows each key's access.
- `extension-setup`: testing the connection with an Inbox-only key explains the problem and what to do.

## Impact

- **Database:** migration `0014_key_scope.sql` adds `api_keys.scope` (`full` or `inbox`, default `full`); `user_version` becomes 14.
- **Server:**
  - `apikeys`: `Create` takes a scope; `List` and `Authenticate` return it;
  - `auth.APIAuth` puts the key's scope in the request context;
  - `web.go`: an allow-list check in front of the extension API mux refuses Inbox-only keys with 403 for anything but `POST /api/ext/inbox`;
  - the Devices page: the access choice, an Access column, and Shortcut guidance after creating an Inbox-only key.
- **Extension:** `api.ts` maps the 403 to "unauthorized, Inbox-only key"; `options-logic.ts` shows the explanation.
- **Tests:** Go (migration, store, every API route with an Inbox-only key, Devices page), extension `node:test` (the message), Playwright (an Inbox-only key saves but can't read the tree), and a manual iPhone run.
- **Docs:** new `docs/ios.md`; `docs/devices.md`, `docs/inbox.md`, `docs/sync-api.md` (the 403) and the README.
