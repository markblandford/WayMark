# Device keys

The browser extension, and other clients such as an iOS Shortcut, talk to WayMark's extension API (`/api/ext/*`). That path bypasses Cloudflare Access, so each client authenticates with its own **device key**.

- **One key per install:** each browser profile on each machine gets its own key. Two Chrome profiles on one laptop are two installs and need two keys.
- **Shown once:** WayMark stores only a hash of the key. If you lose it, revoke it and create a new one.

## Create a key

1. Open **Devices** in the WayMark web view.
2. Enter a name you'll recognise later, such as `Laptop Firefox`, and select **Create key**. (When you come from the browser extension's setup, the name is already filled in.)
3. Copy the key now (it starts with `wm_`) and paste it into the extension's options (see [extension.md](extension.md#setting-up)). It will not be shown again; the list afterwards shows only its first few characters.

## Check a key

The extension API answers `GET /api/ext/me` with the key's owner. Use it to check a key works:

```sh
curl -H "Authorization: Bearer wm_..." https://waymark.example.com/api/ext/me
# {"email":"you@example.com","id":1}
```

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
