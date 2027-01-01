# Browser extension

The WayMark extension keeps a browser's bookmarks **in sync** with your WayMark server, and through it with your other browsers. It works with the browser's own bookmarks: you keep using the bookmarks bar, menu and manager as usual.

- **Your changes go up.** About 3 seconds after you stop editing bookmarks, the whole bookmark tree is sent to WayMark and kept as a version in History (see [history.md](history.md)).
- **Other changes come down.** When you come back to the browser, WayMark checks for a newer version, from another browser or a restore in History, and applies it.
- **Nothing unique is thrown away.** If both sides changed, WayMark asks which to keep. Before it ever replaces this browser's bookmarks, it saves them as a snapshot in History.

## Installing

WayMark's extension isn't listed in the browser stores. Each release is published on the project's [GitHub releases page](https://github.com/markblandford/WayMark/releases) instead.

**Firefox (version 142 or later, including Developer Edition):**
1. On the releases page, open the newest **WayMark extension** release and select `waymark-firefox-X.Y.Z.xpi`.
2. Firefox asks whether to add WayMark: select **Add**.

The add-on is signed by Mozilla but not listed on Mozilla's add-ons site. It stays installed across restarts, and **updates itself**: Firefox checks for a new release about once a day. To check straight away, open **Add-ons and themes**, select the gear icon, then **Check for Updates**.

**Chrome, Edge, Brave, Vivaldi:**
1. Download `waymark-chromium-X.Y.Z.zip` from the newest release and unzip it into a folder you'll keep.
2. Open `chrome://extensions`, turn on **Developer mode**, select **Load unpacked**, and choose that folder.

It stays installed across restarts. Chromium doesn't update it: for a new release, unzip it over the same folder and select the reload icon on WayMark's card.

**Building it yourself** (for changes that aren't released yet; see [development.md](development.md#browser-extension)):

```sh
cd extension
npm ci
npm run build
```

Then load `extension/dist/chromium` in Chromium as above, or in Firefox open `about:debugging#/runtime/this-firefox`, select **Load Temporary Add-on…**, and choose `extension/dist/firefox/manifest.json`. A temporary add-on is removed when Firefox restarts.

### Moving from a temporary add-on to a release

The signed add-on has its own permanent ID, so Firefox treats it as a different add-on from a temporary one you loaded before, with empty settings. On each machine:
1. Install the signed add-on from a release, as above.
2. Set it up in its options (see below): your server address, and a new device key from the **Devices** page. Its first sync finds that this browser's bookmarks already match WayMark.
3. Remove the old temporary add-on in `about:debugging` (it's removed at the next restart anyway), and revoke its device key on **Devices**.

## Setting up

The extension's **Options** page opens by itself when you install it. To open it later, select the cog in the WayMark popup, or right-click the WayMark toolbar icon and select **Options**.

Until this browser is set up, the page shows five numbered steps. Each step becomes available when the one before it is done, and gets a ✓ when it is.

1. **Your WayMark server.** Enter its address, such as `https://waymark.example.com`. Remote servers must use `https://`; `http://` is only accepted for `localhost` and `127.0.0.1`.
2. **Create a device key.** Select **Open the Devices page**: WayMark opens with a name for this browser already filled in, such as "Firefox on this computer" (see [devices.md](devices.md)). Select **Create key**, copy the key, and paste it into **Device key**. It's stored only in this browser.
3. **Save and connect.** Select **Save**, and allow the browser's prompt to access your WayMark server. The extension asks for that one site only, and if you decline, nothing is saved. The connection is then tested by itself, and should say **Connected as** followed by your email. **Test connection** runs the test again at any time.
4. **Turn off your browser's own bookmark sync** for this profile, in Chrome Sync or Firefox Sync settings: only the bookmarks part; passwords and other data are unaffected. Running both causes unnecessary prompts. WayMark can't check this setting, so tick **Done** once you have. This step doesn't hold up the next one.
5. **First sync** (see below).

Once the first sync is done, the steps fold away under **Setup**, and the page starts with **Set up ✓**, "Connected to … as …". Saving a different server address shows the steps again from step 2, since a new server needs its own key and first sync.

## First sync

Before anything changes, the first-sync step shows both sides:

- **WayMark has no bookmarks yet** (your first browser): this browser's bookmarks will become version 1. Select **Start first sync**.
- **WayMark already has this browser's bookmarks:** nothing needs to change. **Start first sync** just marks the browser as in sync.
- **They differ:** the step shows how many bookmarks WayMark has, when they last changed and from where (a device's name, an Inbox save or a restore), and how many this browser has. Choose:
  - **Use WayMark's bookmarks** replaces this browser's bookmarks with WayMark's. This browser's bookmarks are first saved as a snapshot in History ("before using WayMark's bookmarks on first sync"), so you can restore them. It's marked **(suggested)** when this browser has fewer than half as many bookmarks: most likely a browser joining.
  - **Keep this browser's** makes this browser's bookmarks the current version. WayMark's previous version stays in History.

  Then select **Start first sync**.

If WayMark can't be reached, the step says so and offers **Try again**; nothing changes.

## When it syncs

| When | What happens |
|---|---|
| About **3 seconds after you stop changing bookmarks** (up to 30 seconds if the browser has put the extension to sleep) | Checks for a newer version, then sends your changes |
| A browser window **gains focus**, at most once every 5 minutes | Checks for a newer version and applies it. It never sends your changes; that waits for an edit or Sync now |
| **Sync now** in the popup or options | Checks, applies and sends, as needed |

There are **no** timed syncs, and nothing happens just because the browser started. A check that finds nothing new costs almost nothing: the server answers "not modified" without sending the tree.

When a newer version arrives and this browser has **no changes waiting to be sent**, it's applied automatically. Edits made while the extension wasn't running count as waiting changes too. If this browser's bookmarks already equal the newer version, for example because the browser's own sync copied them, WayMark just notes that it's in sync.

### How bookmarks are changed

WayMark changes **only what differs**:
- Bookmarks that didn't change aren't touched.
- A moved bookmark is moved, not deleted and recreated, so the browser keeps its favicon, and in Firefox its tags and keyword.
- Changes are made in small batches in the background, so the browser stays responsive.
- Afterwards WayMark checks the result. If you edited bookmarks at the same moment and the result doesn't match, it doesn't count the sync as done and tries again at the next check.

Bookmarks WayMark *creates* in a browser carry the time they were created there, because browsers don't let extensions set a bookmark's "added" date.

## Conflicts

If **both** this browser and WayMark changed since the last sync, for example you edited a bookmark here while another browser synced, or you restored a version in History, the extension changes nothing and asks you to choose. The toolbar icon shows a **?** badge.

- **Use WayMark's bookmarks** first saves this browser's bookmarks as a snapshot in History ("before resolving a conflict in WayMark's favour"), and only then replaces them. If the snapshot can't be saved, for example because the server is unreachable, nothing changes and you're asked again.
- **Keep this browser's** sends this browser's bookmarks as the new current version. Other browsers pick them up at their next check.

Restoring a version in History is a deliberate change. A browser with no waiting changes applies it at its next check, and a browser with waiting changes asks.

## What is synced

The whole bookmark tree: folders, bookmarks, separators, their order, titles and URLs. The browsers' top-level folders map onto WayMark's four roots:

| WayMark | Chromium | Firefox |
|---|---|---|
| Toolbar | Bookmarks bar | Bookmarks Toolbar |
| Menu | a **"Bookmarks Menu"** folder at the end of Other bookmarks | Bookmarks Menu |
| Other bookmarks | Other bookmarks | Other Bookmarks |
| Mobile | Mobile bookmarks if Chrome has it; otherwise a **"Mobile bookmarks"** folder at the end of Other bookmarks | Mobile Bookmarks |

Chromium has no bookmarks menu and no separators, and desktop Chrome has no Mobile bookmarks folder unless it syncs with a phone through a Google account. So WayMark uses stand-ins there:
- **Menu:** a folder called **Bookmarks Menu** at the end of Other bookmarks. It's only there while the menu has contents.
- **Mobile bookmarks** (when Chrome doesn't have the real folder): a folder called **Mobile bookmarks** at the very end of Other bookmarks, after Bookmarks Menu. It's only there while Mobile bookmarks has contents. If Chrome later gets the real folder, WayMark moves the bookmarks into it and removes the stand-in.
- **Separators:** bookmarks titled `────────` pointing to `about:blank#waymark-separator`.

They all turn back into the real menu, Mobile bookmarks and separators when synced, so nothing is lost when bookmarks pass through Chromium. A folder of your own called "Bookmarks Menu" or "Mobile bookmarks" elsewhere stays an ordinary folder.

Any other top-level folder, such as Chrome's company-managed bookmarks, isn't synced, and the status says so.

### How addresses are spelled

Browsers tidy a bookmark's address when they save it. Chromium does more of this than Firefox:
- it lowercases the host, and adds `/` to a bare domain (`https://Example.com` becomes `https://example.com/`);
- it drops default ports (`:443`) and percent-encodes spaces (`a b` becomes `a%20b`);
- it converts non-ASCII host names to their ASCII form (`bücher.example` becomes `xn--bcher-kva.example`);
- it stores `about:` pages as `chrome://` pages (`about:config` becomes `chrome://config/`). `about:blank` is kept.

WayMark treats these as the **same address**, so they never count as a change, and it **keeps its own spelling**: the one the address was first saved with, for example in Firefox. When you change something in Chromium, the other addresses go back to WayMark as they were, so Firefox never receives Chromium's rewrites. An address you actually change is sent as you typed it.

Firefox-only addresses such as `about:config` don't open in Chromium (Chromium shows them as `chrome://config/`), but they stay correct in WayMark and in Firefox.

### The WayMark Inbox folder

Bookmarks saved from WayMark's **Add bookmark** page, or from a phone through the API, arrive in a **WayMark Inbox** folder at the start of the Toolbar. It's an ordinary folder: file its items wherever you like, or move the whole folder to another top-level location. See [inbox.md](inbox.md).

## The popup

Select the WayMark button in the toolbar. The popup is about the page you're on:

```
+--------------------------------------+
| WayMark                        [cog] |
| [thumb] Kubernetes networking        |
|         k8s.example/net              |
| [Update page]   Open in WayMark      |
|                                      |
| Note                     Edit note   |
|   Read the section on network...     |
|   Show all                           |
| Tags: infra, k8s         Edit tags   |
|                                      |
| > Up to date · 10:42                 |
+--------------------------------------+
```

- **This page** comes first: its picture (if it's been captured), title and address, **Save page** or **Update page** (see [capture.md](capture.md)), and **Open in WayMark**.
- **Note and tags** are shown, not edited. A long note shows its first lines; **Show all** shows the rest. **Edit note** (**Add note** if there's none) and **Edit tags** open the page in WayMark in a new tab, ready to type in. **Edit tags** also opens the **Tags (optional)** section.
  - On a page that isn't bookmarked, only **Save page** is offered; after saving, **Add note** appears.
  - A page bookmarked moments ago may not have reached WayMark yet (bookmarks are sent about 3 seconds after your last change). The popup then sends it itself, showing "Sending this bookmark to WayMark…".
- **Sync** is one line: the status and when it last synced. Select it to see **Sync now** and the details. It opens by itself when you need to act: a choice between bookmarks is waiting, or the device key wasn't accepted.
- **The cog** opens the options.

The popup grows and shrinks with what it shows.

**Updating from an earlier version:** the popup used to edit notes, keeping unsaved text as drafts in the browser. Those drafts are removed when you update. Edit notes on the page in WayMark instead.

## Capturing pages

The popup's **Save page** and **Update page** keep a small picture and the main text of the page you're on, and an option captures bookmarked pages automatically when you visit them. See [capture.md](capture.md).

**Permissions.** Capturing uses `activeTab` (access to the current tab when you click the toolbar button) and `scripting` (to read the page's main text). Neither shows a warning. Automatic capture asks for access to all sites only when you turn it on in the options.

## Search from the address bar

Type **`wm`** and a space in the browser's address bar, then what you're looking for. Only bookmarked pages are suggested; pages in **Removed** aren't. As you type, WayMark suggests up to 6 of your pages, using the same search as WayMark's search box (see [search.md](search.md)): titles, addresses, notes, tags, labels and fetched descriptions all count.

```
  wm kube net
  +-----------------------------------------------------------+
  | Search WayMark for "kube net"                             |
  | Kubernetes networking - k8s.example/net                   |
  | Kubernetes NetworkPolicy - kubernetes.io/docs/...         |
  +-----------------------------------------------------------+
```

- **Choosing a suggestion opens that site**, not its WayMark page. As usual in the address bar, **Enter** opens it in the current tab, and **Alt+Enter** (**Option+Enter** on a Mac) in a new one.
- **Pressing Enter without choosing a suggestion** opens WayMark's Pages list with your search, where you can filter further and open pages' notes. With nothing typed after `wm`, Enter opens Pages.
- **In Chromium, matching words are highlighted.** Firefox shows suggestions as plain text.

When WayMark can't answer, the first line says why, and Enter does what it says:

| First line | Why | Enter |
|---|---|---|
| WayMark isn't set up – press Enter to open its options | No server or key saved yet | Opens the extension's options |
| WayMark didn't accept this browser's device key – press Enter to open options | The key was revoked or is wrong | Opens the options; create a new key on the Devices page |
| WayMark couldn't be reached – press Enter to search in WayMark | The server didn't answer within 2 seconds, or returned an error | Opens WayMark's search for what you typed |
| No WayMark pages match "…" – press Enter to search in WayMark | Nothing matched | Opens WayMark's search |

**It never slows the browser.** Requests wait until you pause typing, give up after 2 seconds, and answers for text you've already changed are never shown. Address-bar searches don't affect syncing, its status or the badge.

**What you type is sent to your WayMark server**, and nowhere else, to find matches. That's why Firefox lists "search terms", next to bookmarks, in the data the add-on sends.

**Another `wm` keyword:** if another extension or a custom search engine also uses `wm`, the browser picks one of them. Remove or rename the other keyword to use WayMark's. Extensions can't offer a different keyword.

## WayMark's pages and the extension

The extension lets **your WayMark server's own pages**, and no other site, see that it's installed and ask it to sync. History uses this for **Sync this browser now** after a restore (see [history.md](history.md#sync-this-browser-now)).

- It works through a small script the extension adds only to pages at the server address in its options. When you change the address, the script follows it.
- The extension checks the exact address, including the port, before it answers.
- A page can ask for nothing but a sync, the same as **Sync now** in the popup, with the same safeguards. It gets back only whether the sync finished, is waiting for your choice, or failed; never your bookmarks, settings or device key.
- It needs no extra permission: it uses the access to your server you granted during setup.

## Statuses

The popup and options page show the current status. The toolbar icon has a badge only when something needs your attention.

| Status | Badge | Meaning and what to do |
|---|---|---|
| **Not set up** | | Open the options and connect to your server |
| **Ready** | | Connected, not synced yet: select **Sync now** |
| **Syncing…** | | A sync is in progress |
| **Up to date** | | The last sync succeeded; the time, version and counts are shown |
| **Choose which bookmarks to keep** | **?** | First sync or a conflict: see above |
| **Device key not accepted** | **!** | The key was revoked or is wrong. Create a new key on the Devices page and save it in the options |
| **Sync failed** | **!** | The server couldn't be reached, didn't answer within 15 seconds, refused the tree (its message is shown), or bookmarks changed during an update. It's tried again at the next bookmark change, when you come back to the browser, or with **Sync now** |
