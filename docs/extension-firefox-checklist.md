# Firefox checklist for the extension

Playwright can only load extensions in Chromium. Run this checklist in Firefox for every change to `/extension`, and note the result in the pull request.

## Setup

1. Start a dev build of the server (see [development.md](development.md)):

   ```sh
   WAYMARK_DB=./waymark.db go run -tags dev ./cmd/waymark serve
   ```

2. In another terminal, build the extension and start Firefox with it:

   ```sh
   cd extension
   npm ci
   npm run build
   npm run lint:firefox
   npm run run:firefox
   ```

   `run:firefox` opens a fresh, temporary Firefox profile with WayMark installed (checking a published release instead? Install its signed `.xpi` in a fresh profile; see [extension.md](extension.md#installing)). The lint must report **0 errors**. Five warnings are expected:
- three "UNSUPPORTED_API" (`onChildrenReordered`, `onImportBegan`, `onImportEnded`): Chromium-only events that the extension skips in Firefox;
- two "UNSAFE_VAR_ASSIGNMENT" in `vendor/Readability.js`: Mozilla's Readability rebuilds a *copy* of the page to find its main text, never the page itself.

3. Create two device keys. The dev server signs everyone in as `dev@localhost`, so both belong to the same account. `Other device` lets you push changes with `curl` as if from a second browser.
   1. In any browser, open <http://127.0.0.1:8080/devices>.
   2. Under **Add a device**, enter `Firefox checklist`, select **Create key**, and copy the key from the **"Copy this key now"** box. It's only shown once.
   3. Do the same with the name `Other device`.

   Then, in the terminal you'll use for the `curl` commands below:

   ```sh
   export WM=http://127.0.0.1:8080
   export KEY=wm_...      # the Firefox checklist key
   export OTHER=wm_...    # the Other device key
   ```

   Or create the `Other device` key from the terminal in one step. Keep the `export` lines separate: on a single line, `$WM` isn't set yet when `curl` runs.

   ```sh
   export WM=http://127.0.0.1:8080
   export OTHER=$(curl -s -d name='Other device' $WM/devices | grep -o 'wm_[A-Za-z0-9_-]\{43\}' | head -1)
   echo $OTHER
   ```

## Checks

| # | Do | Expect |
|---|---|---|
| 1 | Before setting anything up, type `wm test` in the address bar | The first line reads "WayMark isn’t set up – press Enter to open its options". **Enter** opens the extension's options |
| 2 | The options page opened by itself when Firefox started (the add-on was installed). Check that steps 2 to 5 are dimmed. Enter `http://waymark.example.com` as **Server address**, the key as **Device key**, and select **Save** | Refused: "Remote servers must use https://"; step 1 has no ✓ |
| 3 | Change the address to `http://127.0.0.1:8080` | Step 1 gets a ✓; step 2's **Open the Devices page** link opens WayMark's Devices page with "Firefox on this computer" filled in (close it: use the `Firefox checklist` key). Select **Save** and **decline** the permission prompt: "WayMark needs access to your server… Nothing was saved." |
| 4 | Select **Save** again and **allow** the prompt | "Connected as dev@localhost" without selecting **Test connection**; step 3 gets a ✓, and steps 4 and 5 become available |
| 5 | Tick **Done** in step 4 | Step 4 gets a ✓ |
| 6 | Add a bookmark to the **Bookmarks Menu**, then a separator after it (right-click → Add Separator). Reload the options page | Step 5 shows how many bookmarks WayMark has, when and from where they last changed, and how many this browser has (or says WayMark has none yet). Choose **Keep this browser's** if asked, and select **Start first sync**: "Done: this browser is in sync with WayMark", and the page folds into "Set up ✓ Connected to http://127.0.0.1:8080 as dev@localhost" |
| 7 | Open <http://127.0.0.1:8080/history> and **View** the current version | Under **Menu**: the bookmark, then a separator line; "From" is `Firefox checklist` |
| 8 | Push a change as the other device (command below), then switch to another application for **more than 5 minutes** and back to Firefox | Without selecting anything, the new bookmark "From other device" appears in Firefox's toolbar, and the popup shows the new version |
| 9 | In History, **Restore** the version before "From other device" was added. Select **Sync now** in the popup | "From other device" disappears from Firefox; the popup shows the restored version as current |
| 10 | Add a bookmark "Local edit" in Firefox, push another change as the other device (command below, again), and select **Sync now** | "Choose which bookmarks to keep" with a **?** badge; Firefox's bookmarks unchanged so far |
| 11 | Select **Use WayMark's bookmarks** | "Local edit" disappears and the other device's change appears. In History, **Saved snapshots** lists one from `Firefox checklist`, "before resolving a conflict in WayMark's favour", and **View** shows "Local edit" in it |
| 12 | Repeat check 10, and select **Keep this browser's** | Firefox's bookmarks unchanged; History shows a new current version from `Firefox checklist` |
| 13 | Push a large change as the other device (the 2,000-bookmark command below), then select **Sync now**, and keep scrolling a web page while it applies | Firefox stays responsive; afterwards the 2,000 bookmarks are in Other Bookmarks and the popup shows "Up to date" |
| 14 | Type `wm from other` in the address bar | Suggestions include "From other device – other-device.example/" as plain text (Firefox shows no highlighting). The first line reads "Search WayMark for “from other”" |
| 15 | Choose the "From other device" suggestion with the arrow keys and **Enter** | The current tab goes to `https://other-device.example/` (the site doesn't exist; the address is what counts) |
| 16 | Type `wm from other`, choose the same suggestion and press **Alt+Enter** | It opens in a **new tab** |
| 17 | Type `wm from other` and press **Enter** without choosing a suggestion | WayMark's Pages list opens with the search "from other" and a **Search** chip |
| 18 | Type `wm zzzz` | The first line reads "No WayMark pages match “zzzz” – press Enter to search in WayMark", with no page suggestions |
| 19 | Stop the server (Ctrl+C in its terminal), type `wm from` and wait two seconds. Then start the server again | The first line reads "WayMark couldn’t be reached – press Enter to search in WayMark"; typing stays responsive throughout. The popup's sync status is unchanged |
| 20 | Revoke the `Firefox checklist` key on the Devices page, then select **Sync now** in the popup | "Device key not accepted", with a **!** badge |
| 21 | Type `wm from` in the address bar | The first line reads "WayMark didn’t accept this browser’s device key – press Enter to open options". **Enter** opens the extension's options |
| 22 | Re-allow the `Firefox checklist` key: create a new key on the Devices page and save it in the options. Bookmark `https://en.wikipedia.org/wiki/Fermentation` in Firefox, open it, then open the WayMark popup | The popup shows **Update page** under "This page" |
| 23 | Select **Update page** | "Captured." and **Open in WayMark**, which shows a picture of the page with "Saved by you"; on **Pages** the page has a small thumbnail |
| 24 | Open `https://example.org/` (not bookmarked) and select **Save page** in the popup | "Saved to the WayMark Inbox and captured."; a moment later the WayMark Inbox folder in Firefox's toolbar has the page |
| 25 | In the options, under **Capture**, turn on **Capture bookmarked pages automatically**, and **decline** the prompt | The switch stays off: "WayMark needs access to all sites…" |
| 26 | Turn it on again and **allow** the prompt. Bookmark `https://en.wikipedia.org/wiki/Bread` and open it; wait 3 seconds | On WayMark's page for it: a picture with "Captured automatically" |
| 27 | Delete the Bread page's capture (`sqlite3 waymark.db "DELETE FROM page_captures WHERE kind = 'auto'"`), then open `https://en.wikipedia.org/wiki/Bread` in a **private window** | No capture appears for it |
| 28 | Ignore `wikipedia.org` on WayMark's Ignored sites page. Bookmark `https://en.wikipedia.org/wiki/Cheese` and open it in a normal window | No capture appears for it, and the Fermentation page keeps its "Saved by you" capture |
| 29 | Turn **Capture bookmarked pages automatically** off, then select **Sync now** in the popup | "Automatic capture is off…"; Sync now still reaches the server. If the options page shows **Allow access to your WayMark server again**, select it and allow, then Sync now works |
| 30 | Bookmark `https://www.gnu.org/gnu/gnu-history.html`, and straight away open the popup on it | "Sending this bookmark to WayMark…" briefly, then the page's title and address first, **Add note**, "No tags", and a one-line sync status at the bottom |
| 31 | Select **Add note** | A new tab opens the page in WayMark with the cursor in the note. Type twelve short lines, add the tag `history`, **Save** |
| 32 | Open the popup on the page again | The first lines of the note with **Show all**, "Tags: history", and **Edit note**. **Show all** shows all twelve lines, and the popup grows; **Show less** shrinks it |
| 33 | Select **Edit tags** | WayMark opens with **Tags (optional)** open and the cursor in the tags field |
| 34 | Select the sync line in the popup, then **Sync now**. Open the popup on an empty new tab | The line expands to the details and **Sync now**; on the new tab, "Pages like this can’t be captured." and no note section |
| 35 | Simulate a restore from a backup. Note the version the popup shows as current (N), and in the repository folder run `sqlite3 waymark.db "DELETE FROM tree_versions WHERE version > M"` with M = N − 2. Select **Sync now** in the popup, then **Use WayMark's bookmarks** | After **Sync now**: "Choose which bookmarks to keep" with a **?** badge, the text "WayMark's bookmarks were restored from a backup or reset since this browser last synced", and Firefox's bookmarks unchanged. After choosing: Firefox's bookmarks become version M's, and History's **Saved snapshots** lists a new one from `Firefox checklist` |
| 36 | After check 35, with Firefox's bookmarks matching WayMark again, open <http://127.0.0.1:8080/history>, select **Restore** on the version before the current one, then **Sync this browser now** | The button appears beside "Restored version …"; after selecting it, "This browser now has the restored bookmarks." and Firefox's bookmarks match the restored version. Then add a bookmark in Firefox, restore another version, and select the button again: "This browser has changes of its own…", and Firefox's bookmarks are unchanged |

**Push a change as the other device** (checks 8 and 10). This adds one bookmark to the toolbar on top of the server's current version:

```sh
curl -s -H "Authorization: Bearer $OTHER" $WM/api/ext/tree \
  | python3 -c 'import json,sys; t=json.load(sys.stdin); t["roots"]["toolbar"].append({"type":"bookmark","title":"From other device","url":"https://other-device.example/"}); print(json.dumps({"base":t["version"],"roots":t["roots"]}))' \
  | curl -s -X PUT -H "Authorization: Bearer $OTHER" -H 'Content-Type: application/json' --data-binary @- $WM/api/ext/tree
# {"changed":true,"version":N}
```

**Push 2,000 bookmarks as the other device** (check 13):

```sh
curl -s -H "Authorization: Bearer $OTHER" $WM/api/ext/tree \
  | python3 -c 'import json,sys; t=json.load(sys.stdin); t["roots"]["other"]+=[{"type":"bookmark","title":f"Bulk {i}","url":f"https://bulk{i}.example/"} for i in range(2000)]; print(json.dumps({"base":t["version"],"roots":t["roots"]}))' \
  | curl -s -X PUT -H "Authorization: Bearer $OTHER" -H 'Content-Type: application/json' --data-binary @- $WM/api/ext/tree
```
