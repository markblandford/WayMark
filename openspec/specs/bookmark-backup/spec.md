# bookmark-backup Specification

## Purpose

Backs up one browser's native bookmarks to WayMark as tree versions, without ever changing the browser's bookmarks, and tells the user when a backup could not be made.

## Requirements

### Requirement: Map browser bookmarks to neutral roots
The extension SHALL map the browser's bookmark roots onto WayMark's roots as follows. Chromium: bookmarks bar to `toolbar`, other bookmarks to `other`, mobile bookmarks to `mobile`, with `menu` empty. Firefox: bookmarks toolbar to `toolbar`, bookmarks menu to `menu`, other bookmarks to `other`, mobile bookmarks to `mobile`. Folder and bookmark order, titles and URLs SHALL be kept, separators SHALL be kept, and each item's added date SHALL become its added time.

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

### Requirement: Never change the browser's bookmarks
The extension SHALL only read the browser's bookmarks. No backup, pause, error or setting change SHALL create, change, move or delete a native bookmark or folder.

#### Scenario: Local bookmarks unchanged after a conflict
- **GIVEN** the server has a newer version than this browser last backed up
- **WHEN** a backup runs and is paused
- **THEN** the browser's bookmarks are exactly as they were before

### Requirement: When backups run
The extension SHALL attempt a backup only when bookmarks are created, changed, moved or deleted (waiting until about 30 seconds after the last change) and when the user chooses "Back up now". It SHALL NOT back up on a timer or when the browser starts, and SHALL NOT attempt backups until settings are saved, or while paused.

#### Scenario: Several quick edits
- **GIVEN** settings are saved
- **WHEN** the user makes five bookmark edits within ten seconds
- **THEN** one backup is attempted about 30 seconds after the last edit

#### Scenario: Browser starts without changes
- **GIVEN** settings are saved and no bookmarks change
- **WHEN** the browser starts and stays open for an hour
- **THEN** no backup is attempted

#### Scenario: Not configured
- **GIVEN** no settings are saved
- **WHEN** bookmarks change
- **THEN** no request is sent to any server

### Requirement: Push with the last known version
Each backup SHALL push the mapped tree with the version this install last pushed or confirmed as its base, and SHALL remember the version the server answers with. An install that has never backed up SHALL push without a base.

#### Scenario: First backup to an empty server
- **GIVEN** a new install and a server with no versions for this user
- **WHEN** the first backup runs
- **THEN** it creates version 1 and the extension remembers version 1

#### Scenario: Later backup
- **GIVEN** the extension last backed up version 4
- **WHEN** the user adds a bookmark and a backup runs
- **THEN** it pushes with base 4 and remembers version 5

#### Scenario: Nothing changed
- **GIVEN** the browser's tree equals version 5 on the server
- **WHEN** the user chooses "Back up now"
- **THEN** the server reports no change and the extension still remembers version 5

### Requirement: Pause on conflict
When the server answers that the base is stale (409), the extension SHALL stop backing up, show why, and offer "Back up this browser anyway". That action SHALL read the server's current version and push this browser's tree on top of it, then resume. A new install whose first backup meets existing versions SHALL pause the same way.

#### Scenario: Version restored in the web view
- **GIVEN** the extension last backed up version 5, and the user restored version 3 as version 6 in History
- **WHEN** the next backup runs
- **THEN** backup pauses, the toolbar icon shows a paused badge, and the status says bookmarks were changed elsewhere

#### Scenario: Back up anyway
- **GIVEN** backup is paused and the server's current version is 6
- **WHEN** the user chooses "Back up this browser anyway"
- **THEN** the browser's tree is pushed with base 6, becomes version 7, and backups resume

#### Scenario: New install meets existing bookmarks
- **GIVEN** the server already has versions for this user
- **WHEN** a new install runs its first backup
- **THEN** backup pauses and the status says WayMark already has bookmarks for this account

### Requirement: Report failures
The extension SHALL show backup failures without retrying in a tight loop. A rejected key (401) SHALL stop backups until settings are saved again. A refused tree (400 or 413) SHALL show the server's message. A network or server error, including a request with no answer within 15 seconds, SHALL be shown, and the backup SHALL be tried again on the next bookmark change or "Back up now", not automatically.

#### Scenario: Key revoked
- **GIVEN** the device key was revoked on the Devices page
- **WHEN** a backup runs
- **THEN** the status says the key was not accepted, the badge shows an error, and no further backups are attempted until settings are saved

#### Scenario: Server down
- **WHEN** a backup cannot reach the server
- **THEN** the status shows the error, no retry is scheduled, and the next bookmark change or "Back up now" tries again

#### Scenario: Server hangs
- **GIVEN** the server accepts the connection but does not answer
- **WHEN** a backup runs
- **THEN** the request is abandoned after 15 seconds, the status shows the server did not respond, and the browser stays responsive throughout

### Requirement: Backup status
The extension's popup and options page SHALL show the current state (not configured, backing up, up to date, paused or error), the time of the last successful backup, the version, and the number of bookmarks and folders backed up. The toolbar icon SHALL show a badge only when backup is paused or failing.

#### Scenario: Healthy status
- **GIVEN** the last backup created version 5 with 120 bookmarks in 8 folders
- **WHEN** the user opens the popup
- **THEN** it shows "Up to date", the backup time, version 5, 120 bookmarks and 8 folders, and the icon has no badge
