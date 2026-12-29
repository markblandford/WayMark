# Spec Delta

## MODIFIED Requirements

### Requirement: Map browser bookmarks to neutral roots
The extension SHALL map the browser's bookmark roots onto WayMark's roots as follows. Chromium: bookmarks bar to `toolbar`, other bookmarks to `other`, mobile bookmarks to `mobile`, and `menu` from WayMark's stand-in folder only. Firefox: bookmarks toolbar to `toolbar`, bookmarks menu to `menu`, other bookmarks to `other`, mobile bookmarks to `mobile`. Folder and bookmark order, titles and URLs SHALL be kept, separators SHALL be kept, and each item's added date SHALL become its added time.

#### Scenario: Chromium tree
- **GIVEN** a Chromium browser with a folder "Work" containing a bookmark on the bookmarks bar, and one bookmark in other bookmarks
- **WHEN** the tree is mapped
- **THEN** `toolbar` holds "Work" with its bookmark, `other` holds the bookmark, and `menu` and `mobile` are empty

#### Scenario: Firefox tree with separators
- **GIVEN** a Firefox browser with a bookmark, a separator and a folder in the bookmarks menu
- **WHEN** the tree is mapped
- **THEN** `menu` holds the bookmark, the separator and the folder, in that order

#### Scenario: Unknown extra root
- **GIVEN** a browser with an additional top-level bookmark folder that is not one of the known roots
- **WHEN** the tree is mapped
- **THEN** that folder is left out and the status warns that it was not backed up

### Requirement: When backups run
The extension SHALL attempt a push only when bookmarks are created, changed, moved or deleted by the user (waiting until about 30 seconds after the last change) and when the user chooses "Sync now". It SHALL NOT push on a timer or when the browser starts, and SHALL NOT attempt pushes until settings are saved, or while a conflict is waiting for the user's choice.

#### Scenario: Several quick edits
- **GIVEN** settings are saved
- **WHEN** the user makes five bookmark edits within ten seconds
- **THEN** one push is attempted about 30 seconds after the last edit

#### Scenario: Browser starts without changes
- **GIVEN** settings are saved and no bookmarks change
- **WHEN** the browser starts and stays open for an hour without gaining focus after start-up
- **THEN** no push is attempted

#### Scenario: Not configured
- **GIVEN** no settings are saved
- **WHEN** bookmarks change
- **THEN** no request is sent to any server

### Requirement: Push with the last known version
Each push SHALL send the mapped tree with the version this install last synced as its base, and SHALL remember the version the server answers with. An install that has never synced SHALL follow first sync (see bookmark-sync) instead of pushing without a base.

#### Scenario: First backup to an empty server
- **GIVEN** a new install and a server with no versions for this user
- **WHEN** the first sync runs
- **THEN** it creates version 1 and the extension remembers version 1

#### Scenario: Later backup
- **GIVEN** the extension last synced version 4
- **WHEN** the user adds a bookmark and a push runs
- **THEN** it pushes with base 4 and remembers version 5

#### Scenario: Nothing changed
- **GIVEN** the browser's tree equals version 5 on the server
- **WHEN** the user chooses "Sync now"
- **THEN** nothing is pushed or applied and the extension still remembers version 5

### Requirement: Report failures
The extension SHALL show sync failures without retrying in a tight loop. A rejected key (401) SHALL stop syncing until settings are saved again. A refused tree (400 or 413) SHALL show the server's message. A network or server error, including a request with no answer within 15 seconds, SHALL be shown, and sync SHALL be tried again on the next bookmark change, focus check or "Sync now", not on a timer.

#### Scenario: Key revoked
- **GIVEN** the device key was revoked on the Devices page
- **WHEN** a sync runs
- **THEN** the status says the key was not accepted, the badge shows an error, and no further syncs are attempted until settings are saved

#### Scenario: Server down
- **WHEN** a sync cannot reach the server
- **THEN** the status shows the error, no retry is scheduled, and the next bookmark change, focus check or "Sync now" tries again

#### Scenario: Server hangs
- **GIVEN** the server accepts the connection but does not answer
- **WHEN** a sync runs
- **THEN** the request is abandoned after 15 seconds, the status shows the server did not respond, and the browser stays responsive throughout

### Requirement: Backup status
The extension's popup and options page SHALL show the current state (not configured, syncing, up to date, waiting for your choice, or error), the time of the last successful sync, the version, and the number of bookmarks and folders. The toolbar icon SHALL show a badge only when a choice is needed or sync is failing.

#### Scenario: Healthy status
- **GIVEN** the last sync was version 5 with 120 bookmarks in 8 folders
- **WHEN** the user opens the popup
- **THEN** it shows "Up to date", the sync time, version 5, 120 bookmarks and 8 folders, and the icon has no badge

## ADDED Requirements

### Requirement: Stand-ins map back to the menu root and separators
When mapping, a bookmark whose URL is `about:blank#waymark-separator` SHALL become a separator in either browser. In Chromium, WayMark's "Bookmarks Menu" stand-in folder (the one it created, or else the last folder in other bookmarks with that exact title) SHALL become the `menu` root and SHALL NOT appear in `other`.

#### Scenario: Chromium stand-ins map back
- **GIVEN** a Chromium browser whose other bookmarks end with WayMark's "Bookmarks Menu" folder, holding a bookmark and a separator stand-in
- **WHEN** the tree is mapped
- **THEN** `menu` holds the bookmark and a separator, and `other` does not contain the "Bookmarks Menu" folder

#### Scenario: A user folder with the same title elsewhere
- **GIVEN** a Chromium browser with a user folder titled "Bookmarks Menu" that is not the last folder in other bookmarks and was not created by WayMark
- **WHEN** the tree is mapped
- **THEN** it stays an ordinary folder in `other`

## REMOVED Requirements

### Requirement: Never change the browser's bookmarks
**Reason**: Full sync applies WayMark's bookmarks to the browser. Its protections replace this guarantee: a safety snapshot before any replacement, automatic apply only when nothing local would be lost, and minimal, verified changes (see bookmark-sync).
**Migration**: None for users. Existing installs keep their last synced version and start applying newer versions on the next focus check or "Sync now".

### Requirement: Pause on conflict
**Reason**: Replaced by bookmark-sync's conflict choice ("Use WayMark's bookmarks" / "Keep this browser's") and first sync.
**Migration**: An install paused by the backup-only release shows the conflict choice instead the next time it syncs.
