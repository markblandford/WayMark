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

   `run:firefox` opens a fresh, temporary Firefox profile with WayMark installed. The lint must report **0 errors**. Three "UNSUPPORTED_API" warnings are expected (`onChildrenReordered`, `onImportBegan`, `onImportEnded`): those are Chromium-only events that the extension skips in Firefox.

3. In that Firefox window, open <http://127.0.0.1:8080/devices> and create a key named `Firefox checklist`. Copy it.

## Checks

| # | Do | Expect |
|---|---|---|
| 1 | Open the extension's options (Extensions menu → WayMark → ⋯ → Options). Enter `http://waymark.example.com` and the key, and select **Save** | Refused: "Remote servers must use https://" |
| 2 | Enter `http://127.0.0.1:8080` and the key, select **Save**, and **decline** the permission prompt | "WayMark needs access to your server… Nothing was saved." |
| 3 | Select **Save** again and **allow** the prompt | "Saved." |
| 4 | Select **Test connection** | "Connected as dev@localhost" |
| 5 | Add a bookmark to the **Bookmarks Menu**, then a separator after it (right-click → Add Separator). Wait about 30 seconds | The toolbar popup shows "Up to date" (or "Backup paused… already has bookmarks" if the dev server already had versions; then select **Back up this browser anyway**) |
| 6 | Open <http://127.0.0.1:8080/history> and **View** the current version | Under **Menu**: the bookmark, then a separator line; the version's "From" is `Firefox checklist` |
| 7 | In History, **Restore** an earlier version. Then add another bookmark in Firefox and wait about 30 seconds | The popup shows "Backup paused" with a **II** badge on the toolbar icon. Firefox's bookmarks are unchanged: in this release a restore only changes WayMark's copy, and the backup pauses so the restore isn't overwritten |
| 8 | Select **Back up this browser anyway** in the popup | "Up to date"; History shows a new current version from `Firefox checklist` |
| 9 | Revoke the key on the Devices page, then select **Back up now** in the popup | "Device key not accepted", with a **!** badge |
