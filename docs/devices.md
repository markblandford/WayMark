# Device keys

The browser extension, and other clients such as an iOS Shortcut, talk to WayMark's extension API (`/api/ext/*`). That path bypasses Cloudflare Access, so each client authenticates with its own **device key**.

- **One key per install:** each browser profile on each machine gets its own key. Two Chrome profiles on one laptop are two installs and need two keys.
- **Shown once:** WayMark stores only a hash of the key. If you lose it, revoke it and create a new one.
- **Full or Inbox only:** each key has an access level, chosen when it's created and never changed.

## Key access

| Access | For | Can |
|---|---|---|
| **Full** (the default) | The browser extension | Everything in the extension API: sync, snapshots, search, captures, notes and tags |
| **Inbox only** | A phone Shortcut (see [ios.md](ios.md)) | Only save to the Inbox (`POST /api/ext/inbox`). Every other request is refused with `403 {"error":"This key can only save to the Inbox","reason":"inbox-only-key"}` |

Use **Inbox only** for any client that stores its key somewhere you don't fully control, such as a Shortcut synced through iCloud. If such a key leaks, the worst anyone can do with it is add bookmarks to your Inbox. Keys created before access levels existed are **Full**.

To change a key's access, create a new key with the access you want and revoke the old one.

## Create a key

1. Open **Devices** in the WayMark web view.
2. Enter a name you'll recognise later, such as `Laptop Firefox`. (When you come from the browser extension's setup, the name is already filled in.)
3. Under **Access**, keep **Full** for a browser extension, or choose **Inbox only** for a phone Shortcut. Then select **Create key**.
4. Copy the key now (it starts with `wm_`) and paste it into the extension's options (see [extension.md](extension.md#setting-up)). It will not be shown again; the list afterwards shows only its first few characters.

## Check a key

The extension API answers `GET /api/ext/me` with the key's owner. Use it to check a key works:

```sh
curl -H "Authorization: Bearer wm_..." https://waymark.example.com/api/ext/me
# {"email":"you@example.com","id":1}
```

An Inbox-only key gets `403 {"error":"This key can only save to the Inbox","reason":"inbox-only-key"}` here; check it by saving to the Inbox instead (see [ios.md](ios.md#troubleshooting)). If you paste one into the browser extension, its Test connection says so.

Any problem with the key gives the same answer, so the response never reveals which check failed: the key is missing, malformed, unknown or revoked, or its owner is disabled.

```
{"error":"unauthorized"}
```

## Revoke a key

On **Devices**, select **Revoke** next to the key. The next request using that key is refused, and every other key keeps working.

Revoking a key does **not**:
- remove bookmarks already in that browser. They are the browser's own bookmarks; revoking only stops that install from syncing.
- delete anything stored in WayMark.

The **Last used** column (accurate to about a minute) helps you spot keys that are no longer in use.

If an admin disables your account, all of your keys are revoked. They stay revoked if the account is enabled again, so create new keys.
