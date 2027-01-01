# bookmark-sync Specification

## Purpose

Brings WayMark's current bookmarks into the browser: checks for newer versions at natural moments, applies them automatically when nothing local would be lost, asks the user when it would, and changes only what differs without slowing the browser down.

## Requirements

### Requirement: When to check for a newer version
The extension SHALL check whether the server has a newer version than this install last synced when a browser window gains focus (at most once every 5 minutes), before every push, and when the user chooses "Sync now". It SHALL NOT check on a timer or because the browser started. A check for an unchanged tree SHALL transfer no tree.

#### Scenario: Coming back to the browser
- **GIVEN** the last check was 10 minutes ago and another device has pushed version 8
- **WHEN** a browser window gains focus
- **THEN** the extension checks, finds version 8, and handles it as described below

#### Scenario: Switching windows quickly
- **GIVEN** a check ran 2 minutes ago
- **WHEN** a browser window gains focus
- **THEN** no check is made

#### Scenario: Nothing new
- **GIVEN** this install last synced version 7 and version 7 is still current
- **WHEN** a check runs
- **THEN** the server answers "not modified" without sending a tree, and nothing changes

### Requirement: Changes waiting to be pushed
This browser SHALL be considered to have changes waiting to be pushed exactly when its mapped tree differs from the tree of the version it last synced, however the difference arose, including edits made while the extension was not running.

#### Scenario: Edit while the extension was not running
- **GIVEN** this install last synced version 7, and a bookmark was renamed while the extension was disabled
- **WHEN** the extension next checks
- **THEN** it treats the browser as having changes waiting to be pushed

### Requirement: Apply newer versions automatically when nothing would be lost
When the server has a newer version and this browser has no changes waiting to be pushed, the extension SHALL apply the newer version to the browser's bookmarks without asking, and SHALL then record it as synced.

#### Scenario: Another device added a bookmark
- **GIVEN** this install synced version 7 and has no local changes, and another device pushed version 8 with one more bookmark
- **WHEN** a focus check runs
- **THEN** that bookmark appears in this browser, nothing else changes, and the extension records version 8

#### Scenario: Restore in History reaches the browser
- **GIVEN** this install synced version 5 with no local changes, and the user restored version 3 as version 6
- **WHEN** the user chooses "Sync now"
- **THEN** the browser's bookmarks become version 3's tree and the extension records version 6

### Requirement: Identical trees are not a conflict
When the server has a newer version and this browser's tree is identical to it, the extension SHALL record that version as synced without asking, pushing or changing any bookmark.

#### Scenario: Browser sync already copied the change
- **GIVEN** this install synced version 7, and the browser's own sync already copied another device's change, so the browser's tree equals version 8
- **WHEN** a check runs
- **THEN** the extension records version 8 and shows no conflict

### Requirement: Ask on conflict
When the server has a newer version and this browser has different changes waiting to be pushed, the extension SHALL change nothing, stop syncing, and ask the user to choose "Use WayMark's bookmarks" (the default) or "Keep this browser's", with a badge on the toolbar icon until they choose.

#### Scenario: Both sides changed
- **GIVEN** this install synced version 7 and the user added a bookmark here, while another device pushed version 8
- **WHEN** the next check runs
- **THEN** the extension changes nothing, shows the choice in the popup, and the toolbar icon shows a badge

### Requirement: Use WayMark's bookmarks saves a snapshot first
Choosing "Use WayMark's bookmarks" SHALL first save this browser's tree as a safety snapshot, and SHALL replace the browser's bookmarks with the server's current version only once the server has stored the snapshot or reported it as not needed. Otherwise nothing SHALL change and the choice SHALL be offered again.

#### Scenario: Use WayMark's bookmarks
- **GIVEN** the choice is waiting after a conflict
- **WHEN** the user chooses "Use WayMark's bookmarks"
- **THEN** this browser's tree is saved as a snapshot with reason `conflict`, then version 8 is applied to the browser, and syncing resumes

#### Scenario: Snapshot cannot be saved
- **GIVEN** the choice is waiting and the server is unreachable
- **WHEN** the user chooses "Use WayMark's bookmarks"
- **THEN** no bookmark is changed, the status shows the error, and the choice is offered again

### Requirement: Keep this browser's pushes on top
Choosing "Keep this browser's" SHALL push this browser's tree with the server's current version as the base and leave the browser's bookmarks unchanged. If yet another version arrived meanwhile, the choice SHALL be offered again.

#### Scenario: Keep this browser's
- **GIVEN** the choice is waiting and the server's current version is 8
- **WHEN** the user chooses "Keep this browser's"
- **THEN** this browser's tree is pushed as version 9 and the browser's bookmarks are unchanged

### Requirement: First sync
An install that has never synced SHALL upload this browser's tree when the server has no versions for the user. Otherwise it SHALL treat the browser's tree as having changes waiting to be pushed and ask the same choice as for a conflict, with "Use WayMark's bookmarks" as the default and the snapshot reason `first-sync`.

#### Scenario: First browser
- **GIVEN** the server has no versions for this user
- **WHEN** a new install syncs for the first time
- **THEN** it uploads the browser's tree as version 1

#### Scenario: Second browser
- **GIVEN** the server has versions and this browser's tree differs from the current one
- **WHEN** a new install syncs for the first time
- **THEN** it asks "Use WayMark's bookmarks" or "Keep this browser's", and choosing WayMark's saves a `first-sync` snapshot before replacing the bookmarks

#### Scenario: Second browser already identical
- **GIVEN** the server's current version equals this browser's tree
- **WHEN** a new install syncs for the first time
- **THEN** it records the current version without asking

### Requirement: Change only what differs
Applying a version SHALL make the smallest practical set of changes to the browser's bookmarks: items that are unchanged SHALL keep their identity and not be touched, an item that moved SHALL be moved rather than deleted and recreated, a renamed item SHALL be updated in place, and only items absent from the version SHALL be removed. After applying, the browser's mapped tree SHALL equal the applied version.

#### Scenario: One bookmark moved
- **GIVEN** the browser has 500 bookmarks, and the new version differs only by one bookmark moved to another folder
- **WHEN** the version is applied
- **THEN** exactly that bookmark is moved, keeping its identity, and no other bookmark is created, changed or removed

#### Scenario: Result is verified
- **WHEN** an apply finishes but the browser's tree does not equal the version (for example the user edited a bookmark during the apply)
- **THEN** the extension does not record the version as synced, shows that the sync did not complete, and tries again at the next check

### Requirement: Applying keeps the browser responsive
Applying SHALL run in the background in small batches, yielding between batches, and SHALL NOT treat the bookmark events caused by its own changes as user edits.

#### Scenario: Large apply
- **GIVEN** a new version that adds 2,000 bookmarks
- **WHEN** it is applied
- **THEN** the changes are made in batches, the browser stays usable throughout, and no push is triggered by the extension's own changes

### Requirement: Chromium stand-ins for menu and separators
In Chromium browsers, applying a version SHALL place the `menu` root's contents in a folder titled "Bookmarks Menu" at the end of other bookmarks, and each separator as a bookmark titled "────────" with the URL `about:blank#waymark-separator`. Both SHALL map back to the `menu` root and separators when the tree is pushed, so a tree passing through a Chromium browser loses nothing. The "Bookmarks Menu" folder SHALL only exist while `menu` has contents.

#### Scenario: Firefox menu survives a Chromium round trip
- **GIVEN** a version whose `menu` holds a bookmark and a separator, pushed from Firefox
- **WHEN** it is applied in Chromium and Chromium then pushes after an unrelated edit
- **THEN** the pushed `menu` still holds the bookmark and the separator

### Requirement: Recommend turning off the browser's bookmark sync
The options page SHALL recommend turning off the browser's own bookmark sync for profiles that use WayMark, as a setup step with a "Done" checkbox, explaining that both syncing the same bookmarks can cause unnecessary prompts. The recommendation SHALL remain readable on the options page after setup.

#### Scenario: Tip shown
- **WHEN** the user opens the options page
- **THEN** it shows the recommendation to turn off the browser's own bookmark sync

#### Scenario: Marked done
- **WHEN** the user ticks "Done" in that step
- **THEN** the step shows as done, and stays so when the page is opened again

### Requirement: First sync shows both sides first
Before a browser's first sync, the options page SHALL show how many bookmarks WayMark's current version has, when it was made and from where (a device's name, an Inbox save, or a restore), and how many bookmarks this browser has, and SHALL explain what each choice does. Nothing SHALL change until the user starts the sync. When WayMark has no versions, or its current version equals this browser's bookmarks, it SHALL say so and offer to start without a choice.

#### Scenario: Joining with a nearly empty browser
- **GIVEN** WayMark's current version has 1,204 bookmarks, made today from "Laptop Chrome", and this browser has 37
- **WHEN** the user reaches the first-sync step
- **THEN** it shows both counts and "from Laptop Chrome", and nothing changes until the user starts the sync

#### Scenario: WayMark empty
- **GIVEN** WayMark has no versions for the user
- **WHEN** the user reaches the first-sync step
- **THEN** it says this browser's bookmarks will become WayMark's first version, and starting uploads them

#### Scenario: Server unreachable
- **WHEN** WayMark cannot be reached while preparing the step
- **THEN** the step says so and offers to try again, and nothing is synced

### Requirement: First sync suggests a choice when one is clear
The first-sync step SHALL suggest "Use WayMark's bookmarks" when this browser has fewer than half as many bookmarks as WayMark's current version, and SHALL suggest neither choice otherwise.

#### Scenario: Browser with few bookmarks
- **GIVEN** WayMark has 1,204 bookmarks and this browser has 37
- **WHEN** the user reaches the first-sync step
- **THEN** "Use WayMark's bookmarks" is marked as suggested

#### Scenario: Similar sizes
- **GIVEN** WayMark has 300 bookmarks and this browser has 280 different ones
- **WHEN** the user reaches the first-sync step
- **THEN** both choices are offered with none suggested

### Requirement: Ask when WayMark's bookmarks were restored or reset
When WayMark's history no longer contains the version this browser last synced, or WayMark's version number is lower than it, and WayMark's bookmarks differ from this browser's, the extension SHALL NOT apply them automatically, even when this browser has no unsynced changes. It SHALL ask which bookmarks to keep, as for a first sync, explaining that WayMark's bookmarks were restored from a backup or reset since this browser last synced.

#### Scenario: A backup was restored
- **GIVEN** this browser synced version 10 and has no unsynced changes, and WayMark was restored to a backup at version 7
- **WHEN** a check runs
- **THEN** no bookmark changes, and the extension asks which bookmarks to keep, saying WayMark's were restored or reset

#### Scenario: The server was rebuilt empty
- **GIVEN** this browser synced version 10, and WayMark now has no versions
- **WHEN** a check runs
- **THEN** no bookmark is removed, and the extension asks which bookmarks to keep

#### Scenario: Other browsers have saved since the restore
- **GIVEN** this browser synced version 10 before a restore, and other browsers have since brought WayMark to a new version 12
- **WHEN** a check runs
- **THEN** the extension asks, rather than applying version 12

#### Scenario: Restoring a version in History is not a reset
- **GIVEN** this browser synced version 5 with no unsynced changes, and the user restored version 3 in History as version 6
- **WHEN** a check runs
- **THEN** the browser's bookmarks become version 3's tree without asking, as before

### Requirement: Choosing after a restore
After a restore or reset, choosing WayMark's bookmarks SHALL save a snapshot of this browser's bookmarks first, then apply WayMark's; keeping this browser's SHALL push them as a new version. When WayMark's bookmarks are identical to this browser's, the extension SHALL record WayMark's version without asking.

#### Scenario: Use WayMark's after a restore
- **GIVEN** the extension is asking after a restore
- **WHEN** the user chooses Use WayMark's bookmarks
- **THEN** this browser's bookmarks are saved as a snapshot in History, then replaced by WayMark's

#### Scenario: Keep this browser's after a restore
- **GIVEN** the extension is asking after a restore to version 7
- **WHEN** the user chooses Keep this browser's
- **THEN** this browser's bookmarks become version 8, and the restored version 7 stays in History

#### Scenario: Restored bookmarks are identical
- **GIVEN** this browser synced version 10, and WayMark was restored to version 7 with the same bookmarks as this browser
- **WHEN** a check runs
- **THEN** the extension records version 7 without asking

### Requirement: Installs that stored only a number
An install that last synced before versions had tags SHALL behave as before until its next successful sync records the tag, except that a WayMark version number lower than the one it last synced SHALL always make it ask.

#### Scenario: Upgraded extension, normal history
- **GIVEN** an install that stored only version 7, and WayMark is at version 8
- **WHEN** a check runs with no unsynced changes
- **THEN** version 8 is applied as before, and its tag is recorded

#### Scenario: Upgraded extension after a restore
- **GIVEN** an install that stored only version 10, and WayMark was restored to version 7
- **WHEN** a check runs
- **THEN** the extension asks which bookmarks to keep

### Requirement: WayMark's pages can ask for a sync
The extension SHALL let pages of the configured WayMark server, and no other site, know that it is present and ask it to sync now. A request from a web page SHALL run the same sync as Sync now in the popup, and SHALL answer with the resulting status. The extension SHALL refuse every other kind of request from a web page.

#### Scenario: A sync requested by History
- **GIVEN** the extension is set up for `https://waymark.example.com`
- **WHEN** a page on that server asks it to sync
- **THEN** it syncs as Sync now would, and answers with the status

#### Scenario: Another site
- **WHEN** a page on any other site tries to detect the extension or ask it to sync
- **THEN** it finds nothing, and nothing syncs

#### Scenario: Anything but a sync
- **WHEN** a WayMark page's script sends the extension any request other than a sync (for example, to change its settings)
- **THEN** the extension refuses it and changes nothing

#### Scenario: The server address changes
- **GIVEN** the extension was set up for one WayMark server
- **WHEN** the user saves a different server address in the options
- **THEN** only the new server's pages can detect the extension and ask it to sync

### Requirement: A browser's rewriting of an address is the same address
When a browser stores a bookmark's address in another spelling than WayMark's (a different case in the host, a trailing slash on a bare domain, a default port, percent-encoding, a punycode host, or `chrome://` for `about:`), the extension SHALL treat it as the same address: applying SHALL succeed, SHALL NOT update the bookmark again at later syncs, and SHALL NOT count it as a change of this browser's.

#### Scenario: First sync in Chromium of bookmarks from Firefox
- **GIVEN** WayMark's bookmarks, pushed from Firefox, include `https://Example.com` and `https://example.com/a b`
- **WHEN** a Chromium browser uses WayMark's bookmarks
- **THEN** the sync completes, and the browser's bookmarks hold Chromium's spellings of those addresses

#### Scenario: Nothing changes at the next check
- **GIVEN** that Chromium browser synced those bookmarks
- **WHEN** the next check runs with no changes anywhere
- **THEN** no bookmark is updated and nothing is pushed

### Requirement: WayMark keeps its own spelling of an address
When this browser's bookmarks are sent to WayMark, an address that is only the browser's rewrite of the address WayMark sent SHALL be sent in WayMark's original spelling. An address the user changed SHALL be sent as the browser has it.

#### Scenario: A change in Chromium after syncing Firefox bookmarks
- **GIVEN** a Chromium browser synced bookmarks including `about:config` and `https://Example.com` from Firefox
- **WHEN** the user adds a bookmark in that browser and it is pushed
- **THEN** WayMark's new version has the new bookmark, and still has `about:config` and `https://Example.com` as Firefox saved them

### Requirement: A failed apply names the bookmark
When the browser's bookmarks still differ from WayMark's after applying, allowing for rewritten addresses, the extension SHALL say which bookmark differs and where, and SHALL try again at the next check.

#### Scenario: A bookmark changed while applying
- **GIVEN** WayMark is applying bookmarks, and another extension renames "Go blog" in Toolbar › Work meanwhile
- **WHEN** the check after applying runs
- **THEN** the status says the sync didn't complete, naming "Go blog" in Toolbar › Work, and the next check tries again

### Requirement: A stand-in for Mobile bookmarks in Chromium
When a Chromium browser has no Mobile bookmarks folder, the extension SHALL keep WayMark's Mobile bookmarks in a folder titled "Mobile bookmarks" at the end of Other bookmarks, after the Bookmarks Menu stand-in if there is one, and only while WayMark's Mobile bookmarks have contents. Reading the browser SHALL map the stand-in's contents back to Mobile bookmarks. When the browser has a real Mobile bookmarks folder, the extension SHALL use it instead.

#### Scenario: Syncing Mobile bookmarks into Chrome without a Mobile folder
- **GIVEN** WayMark's Mobile bookmarks hold two bookmarks, and this Chromium browser has no Mobile bookmarks folder
- **WHEN** it uses WayMark's bookmarks
- **THEN** the sync completes, with the two bookmarks in a "Mobile bookmarks" folder at the end of Other bookmarks

#### Scenario: A change sent from Chrome keeps them in Mobile bookmarks
- **GIVEN** that browser has synced, with the stand-in
- **WHEN** the user adds a bookmark to the stand-in folder and it is sent
- **THEN** WayMark's new version has it in Mobile bookmarks, and Other bookmarks has no "Mobile bookmarks" folder

#### Scenario: Menu and Mobile stand-ins together
- **GIVEN** WayMark has bookmarks in both the menu and Mobile bookmarks
- **WHEN** a Chromium browser without a Mobile folder applies them
- **THEN** Other bookmarks ends with "Bookmarks Menu", then "Mobile bookmarks", and both map back

#### Scenario: Mobile bookmarks become empty
- **GIVEN** a Chromium browser with the Mobile stand-in
- **WHEN** WayMark's Mobile bookmarks become empty and the browser applies that
- **THEN** the stand-in folder is removed

#### Scenario: A browser with the real folder
- **GIVEN** a Chromium browser that has a Mobile bookmarks folder
- **WHEN** it applies WayMark's Mobile bookmarks
- **THEN** they go into that folder, and no stand-in is created
