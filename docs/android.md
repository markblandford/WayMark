# WayMark on Android

Install WayMark as an app from Chrome, and it appears in Android's **share sheet**. Then you can save any page from any app to your [WayMark Inbox](inbox.md): select **Share**, pick **WayMark**, check the address and title, and select **Save to Inbox**. Your browsers with the WayMark extension pick it up at their next sync.

The installed app also opens WayMark's Pages from your home screen, without the browser's address bar.

## Install

You need Chrome on Android (version 108 or later) and access to your WayMark through Cloudflare Access.

1. Open your WayMark in Chrome, for example `https://waymark.example.com/`, and sign in through Access.
2. Open Chrome's menu (⋮) and select **Install app**. On some phones it's called **Add to Home screen**; if you're offered a choice, pick **Install**.
3. Confirm. WayMark appears on your home screen and in your app list, with its mark: a cyan bookmark ribbon carrying an orange and white sync loop.

The first time you share to WayMark, Android may take a minute to list it in the share sheet after installing.

## Share a page

1. In any app (Chrome, a news app, YouTube), select **Share**.
2. Pick **WayMark**. If it isn't in the first row, look under **More** or scroll the list.
3. WayMark opens **Add bookmark** with the address and title filled in. Many apps send the address inside a message, such as "Great read https://…"; WayMark finds the first web address in it and uses the rest as the title. If there's no address at all, the text becomes the title and the address field is empty.
4. Fix the title if you like, then select **Save to Inbox**. **Nothing is saved until you do**, so a share by mistake costs nothing: go back.

The confirmation is the same as anywhere else: "Saved to your Inbox as version N", "already in your Inbox", or "Also bookmarked in: …". Use Android's **Back** to return to the app you shared from.

## When your Access session has expired

Access sessions last as long as your Access application's session duration (24 hours by default). If yours has expired when you share, Android opens WayMark on the Access sign-in page first. After you sign in, Access returns you to the filled-in form. If the form comes back empty, share the page again.

## Troubleshooting

- **No "Install app" in Chrome's menu.** Check that you're signed in and that WayMark itself loads, then reload the page. Chrome needs WayMark's manifest, which it fetches with your Access session: WayMark links it with `crossorigin="use-credentials"`. You can check it at `https://waymark.example.com/manifest.webmanifest`: it should show JSON naming WayMark, not the Access sign-in page.
- **Installed, but WayMark isn't in the share sheet.** Uninstall WayMark, update Chrome, and install it again from Chrome's menu (not a bookmark on the home screen). If it still doesn't appear, report it: the fix is a small offline script (service worker) in WayMark.
- **The app's name or icon doesn't update after a WayMark update.** Chrome checks the manifest in the background, and that check fails if your Access session has expired. Open the installed app once while signed in.

### A last resort: an Access bypass for the manifest

If Chrome on your phone can't fetch the manifest with your Access session, an Access **Bypass** for these paths would let it through without one:
- `manifest.webmanifest`
- `static/icon-192.png`, `static/icon-512.png` and `static/icon-maskable-512.png`

Bypass those exact paths only, never `static/*` or `/` (see [deploy.md](deploy.md#2-set-up-cloudflare-access)). **This isn't enough on its own today:** WayMark checks the Access token itself on every web request, so it would still refuse these paths without one. Serving them without a token would need a change to WayMark, and it would let anyone who knows your host name see that it runs WayMark. Report the problem first.

## Updating the icons

The app icons are drawn from WayMark's full mark (`internal/web/static/waymark.svg`) with the same script as the extension's toolbar icons (see [development.md](development.md#the-mark-and-its-icons)). It writes `internal/web/static/icon-192.png`, `icon-512.png` and `icon-maskable-512.png`, the last with the mark inside the circle Android keeps when it crops icons:

```sh
cd e2e && npm ci && npx playwright install chromium && node scripts/render-icons.mjs
```

An installed WayMark keeps its old icon until Chrome next checks the manifest, which can take a day or more; opening the installed app while signed in helps.
