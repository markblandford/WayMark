# WayMark on iPhone and iPad

A **Save to WayMark** Shortcut puts WayMark in the share sheet on your iPhone or iPad. Share a page from Safari, or a link from any app, and it's saved to your [WayMark Inbox](inbox.md). Your browsers with the WayMark extension pick it up at their next sync.

You build the Shortcut once in Apple's **Shortcuts** app; it takes about five minutes. It uses an **Inbox-only device key**, which can save to your Inbox and do nothing else.

## 1. Create an Inbox-only key

1. In WayMark, open **Devices**.
2. Enter a name you'll recognise, such as `iPhone Shortcut`.
3. Under **Access**, choose **Inbox only**.
4. Select **Create key**, and copy the key (it starts with `wm_`). It's shown only once. Keep this page open, or paste the key somewhere temporary, until the Shortcut is built.

An Inbox-only key can't read your bookmarks, notes or tags, search, or sync. Every other request with it is refused with "This key can only save to the Inbox". See [Keeping the key safe](#keeping-the-key-safe) for why that matters.

## 2. Build the Shortcut

In the **Shortcuts** app, select **+** to make a new Shortcut, name it **Save to WayMark**, and add these actions in order. Action names are as iOS 18 shows them; search for them with **Search Actions** at the bottom.

1. **Turn on the share sheet.** Select the **ⓘ** (Shortcut details) button and turn on **Show in Share Sheet**. Back in the editor, the first line says "Receive **Any** input from **Share Sheet**". Select **Any** and leave only **URLs** and **Safari web pages** selected. Select **If there's no input** and choose **Get Clipboard**, so you can also run it after copying a link.
2. **Get URLs from Input.** Add **Get URLs from Input**; its input is **Shortcut Input**.
3. **Get Item from List.** Add **Get Item from List**, set to **First Item** from **URLs**.
4. **Get Contents of URL.** Add **Get Contents of URL**:
   - **URL:** `https://waymark.example.com/api/ext/inbox`, with your WayMark's address;
   - select **Show More**, then **Method: POST**;
   - **Headers:** add one, key `Authorization`, value `Bearer ` followed by your key (`Bearer wm_…`, with a space after `Bearer`);
   - **Request Body: JSON**, with one field: type **Text**, key `url`, value the **Item from List** variable (tap the value and pick it from the variables above the keyboard).
5. **Get Dictionary Value.** Add **Get Dictionary Value**: get **Value** for key `added` in **Contents of URL**.
6. **If.** Add **If**: **Dictionary Value** **is** `1`. (WayMark answers `true`, which Shortcuts reads as 1.)
   - Inside **If**, add **Show Notification** with the text `Saved to WayMark`.
   - Inside **Otherwise**, add **Get Dictionary Value** for key `reason` in **Contents of URL**, then another **If**: that value **is** `already-in-inbox`:
     - inside it, **Show Notification** `Already in your Inbox`;
     - inside its **Otherwise**, **Get Dictionary Value** for key `error` in **Contents of URL**, then **Show Notification** `WayMark: ` followed by that **Dictionary Value**.

Select **Done**. The Shortcut sends only the address: WayMark fetches the page's title itself, as for any save without one (see [fetching.md](fetching.md)). Pages on your [ignored sites](ignored-sites.md) aren't fetched, so their address becomes the title.

## 3. Use it

1. In Safari, or any app with a **Share** button, share a page or link.
2. Pick **Save to WayMark**. The first time, iOS asks whether the Shortcut may connect to your WayMark: choose **Always Allow**.
3. A notification says what happened:

| Notification | Meaning |
|---|---|
| Saved to WayMark | Added to the top of your WayMark Inbox as a new version |
| Already in your Inbox | It was already there; nothing changed |
| WayMark: unauthorized | The key is wrong, revoked, or its owner is disabled. Create a new Inbox-only key and put it in the header |
| WayMark: This key can only save to the Inbox | The Shortcut is calling something other than `/api/ext/inbox`. Check the URL in **Get Contents of URL** |
| WayMark: *another message* | WayMark refused the address, for example because it's too long |

If you see no notification, check that notifications are allowed for **Shortcuts** in the iPhone's **Settings**.

## Keeping the key safe

The key is stored **in plain text inside the Shortcut**: iOS Shortcuts can't use the Keychain. iCloud syncs it to your other Apple devices, and anyone you share the Shortcut with gets the key too. Because it's an Inbox-only key, the worst someone holding it can do is add bookmarks to your Inbox: they'd show up in your browsers and in History, and you can revoke the key at any time.

- **One key per phone or tablet,** each with its own name, so you can revoke one without the others.
- **Before sharing the Shortcut** (an iCloud link, AirDrop, a file), remove the key from the **Authorization** header, or the recipient can save to your Inbox.
- **When you replace or lose the phone,** revoke its key on **Devices**. The **Last used** column shows whether a key is still in use.
- **Never use a Full key in a Shortcut.** A Full key can read all your bookmarks and notes and replace your bookmark tree.

## Troubleshooting

- **Save to WayMark isn't in the share sheet.** Check **Show in Share Sheet** is on, and that the Shortcut receives **URLs** and **Safari web pages**. In the share sheet, scroll to the end of the action list and select **Edit Actions** to add it to your favourites.
- **"Could not connect to the server".** Check the address in **Get Contents of URL** starts with `https://` and ends with `/api/ext/inbox`. The extension API isn't behind Cloudflare Access, so no sign-in is needed; if it fails in Safari too, see [deploy.md](deploy.md#2-set-up-cloudflare-access) for the `api/ext/*` bypass.
- **Test the key** from a computer:

```sh
curl -s -X POST -H "Authorization: Bearer wm_..." -H 'Content-Type: application/json' \
  -d '{"url":"https://go.dev/blog"}' https://waymark.example.com/api/ext/inbox
# {"added":true,"alsoIn":[],"version":12}
```
