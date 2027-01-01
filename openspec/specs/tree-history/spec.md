# tree-history Specification

## Purpose

Lets a user see every version of their bookmark tree in the web view and bring an old version back, so a bad sync (for example a browser that wiped its bookmarks) can be undone.

## Requirements

### Requirement: History list
A signed-in user SHALL be able to list their tree versions, newest first. Each entry SHALL show the version number, creation time, origin (device name, "restored from version N", "restored from a snapshot from <device>", or "added to Inbox from <device>" / "added to Inbox from the web view"), and the number of bookmarks and folders, with the current version marked.

#### Scenario: Versions are listed newest first
- **GIVEN** the user has versions 1 to 3, where version 3 was pushed by "Laptop Chrome"
- **WHEN** they open History
- **THEN** they see versions 3, 2, 1 in that order
- **AND** version 3 is marked current and shows "Laptop Chrome" and its bookmark and folder counts

#### Scenario: No versions yet
- **GIVEN** a user with no versions
- **WHEN** they open History
- **THEN** the page says nothing has been synced yet

#### Scenario: Version restored from a snapshot
- **GIVEN** version 9 was restored from a snapshot saved by "Laptop Chrome"
- **WHEN** the user opens History
- **THEN** version 9's origin reads "restored from a snapshot from Laptop Chrome"

#### Scenario: Versions from Inbox saves
- **GIVEN** version 10 was an Inbox save from "Phone" and version 11 one from the web view
- **WHEN** the user opens History
- **THEN** their origins read "added to Inbox from Phone" and "added to Inbox from the web view"

### Requirement: View a version
A signed-in user SHALL be able to view the tree of any of their versions, read-only, showing each root with its folders, bookmarks and separators in order.

#### Scenario: Inspect an old version
- **GIVEN** version 2 has a folder "Work" containing a bookmark "Go" to `https://go.dev/`
- **WHEN** the user views version 2
- **THEN** the page shows the "Work" folder with the "Go" bookmark and its URL

#### Scenario: Version that does not exist
- **WHEN** the user requests version 99 and they have no version 99
- **THEN** the system responds 404

### Requirement: Restore a version
A signed-in user SHALL be able to restore one of their versions. Restoring SHALL create a new current version with the same tree, recorded as restored from that version, and leave every existing version unchanged. Restoring a tree identical to the current version SHALL create no version.

#### Scenario: Undo a bad sync
- **GIVEN** the current version is 5, and version 4 is the last good tree
- **WHEN** the user restores version 4
- **THEN** version 6 is created with version 4's tree, is current, and shows "restored from version 4"
- **AND** versions 1 to 5 are unchanged

#### Scenario: Devices pick up the restore
- **GIVEN** a device last synced version 5, and the user restored version 4 as version 6
- **WHEN** that device pushes with base 5
- **THEN** it gets 409 with current version 6, and a pull returns version 4's tree as version 6

#### Scenario: Restoring the current tree
- **GIVEN** version 5 is current
- **WHEN** the user restores version 5
- **THEN** no version is created and the page says it is already current

### Requirement: History is scoped to its owner
Users SHALL only list, view and restore their own versions. Version numbers SHALL be per user.

#### Scenario: Another user's version
- **GIVEN** user A has version 3 and user B has no versions
- **WHEN** B requests to view or restore version 3
- **THEN** the system responds 404 and A's tree is unchanged

### Requirement: Saved snapshots list
History SHALL show the user's saved snapshots in their own section, newest first. Each SHALL show when it was saved, the device, the reason in plain words ("before using WayMark's bookmarks on first sync" or "before resolving a conflict in WayMark's favour"), and its bookmark and folder counts. The section SHALL be omitted when there are none.

#### Scenario: Snapshots listed
- **GIVEN** the user has two snapshots, the newer one from "Laptop Chrome" with reason `conflict`
- **WHEN** they open History
- **THEN** the Saved snapshots section lists both, newest first, and the first shows "Laptop Chrome" and "before resolving a conflict in WayMark's favour"

#### Scenario: No snapshots
- **GIVEN** a user with versions but no snapshots
- **WHEN** they open History
- **THEN** no Saved snapshots section is shown

### Requirement: View a snapshot
A signed-in user SHALL be able to view the tree of any of their snapshots, read-only, in the same form as viewing a version.

#### Scenario: Inspect a snapshot
- **GIVEN** a snapshot whose toolbar has a folder "Only here" with a bookmark
- **WHEN** the user views that snapshot
- **THEN** the page shows the "Only here" folder and its bookmark, and says it is a snapshot from its device

#### Scenario: Snapshot that does not exist
- **WHEN** the user requests a snapshot that does not exist or is not theirs
- **THEN** the system responds 404

### Requirement: Restore a snapshot
A signed-in user SHALL be able to restore one of their snapshots. Restoring SHALL create a new current version with the snapshot's tree, recorded as restored from that snapshot, and SHALL leave the snapshot and every existing version unchanged. Restoring a snapshot identical to the current version SHALL create no version.

#### Scenario: Bring back a browser's replaced bookmarks
- **GIVEN** the current version is 8, and a snapshot holds a browser's bookmarks from before they were replaced
- **WHEN** the user restores that snapshot
- **THEN** version 9 is created with the snapshot's tree, is current, and shows "restored from a snapshot from <device>"
- **AND** the snapshot is still listed

#### Scenario: Restoring a snapshot equal to the current tree
- **GIVEN** a snapshot whose tree equals the current version
- **WHEN** the user restores it
- **THEN** no version is created and the page says it is already current

### Requirement: Old versions are pruned on a schedule
WayMark SHALL keep every version created in the last 5 days, the last version of each UTC day for the 10 days before that, and the last version of each UTC month for the year before that, and SHALL prune the others. It SHALL always keep at least the newest 10 versions and the current version, whatever their age.

#### Scenario: A busy fortnight
- **GIVEN** a user made 10 versions a day for the last 20 days
- **WHEN** pruning runs
- **THEN** every version from the last 5 days is kept, plus the last version of each of the 10 days before, and the older versions are pruned

#### Scenario: Older history thins to months
- **GIVEN** a user has versions every day for the last two years
- **WHEN** pruning runs
- **THEN** beyond the first 15 days only the last version of each month is kept, and nothing older than a year remains, except to make up the newest 10

#### Scenario: A quiet account keeps its last 10
- **GIVEN** a user's newest 12 versions are all more than a year old
- **WHEN** pruning runs
- **THEN** the newest 10 are kept and the other 2 are pruned

### Requirement: Old snapshots are pruned
WayMark SHALL keep saved snapshots for a year, and SHALL always keep at least the newest 10, whatever their age.

#### Scenario: Snapshots over a year old
- **GIVEN** a user has 15 snapshots, 3 of them more than a year old
- **WHEN** pruning runs
- **THEN** the 3 older snapshots are pruned

#### Scenario: Few snapshots
- **GIVEN** a user has 4 snapshots, all more than a year old
- **WHEN** pruning runs
- **THEN** all 4 are kept

### Requirement: History shows what can still be restored
History SHALL list only versions and snapshots that have not been pruned, and SHALL say that older ones are pruned when any have been. Viewing or restoring a pruned version or snapshot SHALL be refused with a page saying it was pruned.

#### Scenario: After pruning
- **GIVEN** some of a user's versions have been pruned
- **WHEN** they open History
- **THEN** only kept versions are listed, with a note that older versions are pruned

#### Scenario: Opening a pruned version
- **GIVEN** version 40 was pruned
- **WHEN** the user opens version 40's view, or tries to restore it
- **THEN** the page says the version was pruned, and nothing is restored

### Requirement: Pruned versions stay known to syncing
Pruning SHALL keep each version's number, tag, time, origin and counts, and drop only its bookmarks, so a device asking whether its last-synced version is still known SHALL get the same answer as before the version was pruned.

#### Scenario: A browser offline for a month
- **GIVEN** a browser last synced version 40, which has since been pruned
- **WHEN** it checks for changes, naming version 40 and its tag
- **THEN** WayMark says that version is known, and the browser applies the current version as usual instead of asking about a restore

### Requirement: Download a version or snapshot
A signed-in user SHALL be able to download any of their versions or saved snapshots that hasn't been pruned as a WayMark file: JSON holding the bookmark tree in the sync format, and what it is (version or snapshot, number, time, device, bookmark and folder counts). The file name SHALL say what it is and when it was made.

#### Scenario: Download a version
- **GIVEN** the user's version 42 was saved on 3 March 2027 from "Laptop Chrome"
- **WHEN** they select Download for version 42
- **THEN** they get `waymark-version-42-2027-03-03.json`, containing version 42's bookmarks and its details

#### Scenario: Another user's version
- **WHEN** a user requests the download of a version number that only another user has
- **THEN** the system responds as if the version does not exist

### Requirement: Restore from a file
A signed-in user SHALL be able to upload a WayMark file on History and see what it contains, next to their current bookmark and folder counts, before anything changes. Confirming SHALL create a new current version with the file's bookmarks, recorded as restored from that file; cancelling SHALL discard the upload. An upload not confirmed or cancelled within an hour SHALL be discarded.

#### Scenario: Preview, then restore
- **GIVEN** a file downloaded from version 42, with 1,204 bookmarks in 30 folders
- **WHEN** the user uploads it
- **THEN** the page shows "Version 42, saved 3 March 2027 from Laptop Chrome: 1,204 bookmarks in 30 folders" next to the current counts, and no version is created
- **WHEN** they select Restore this file
- **THEN** a new current version has the file's bookmarks, and History shows its origin as restored from a file, naming version 42 and Laptop Chrome

#### Scenario: Cancel
- **GIVEN** the user uploaded a file and sees its preview
- **WHEN** they select Cancel
- **THEN** no version is created, and the upload is discarded

#### Scenario: The same bookmarks
- **GIVEN** a file whose bookmarks are identical to the current version
- **WHEN** the user restores it
- **THEN** no version is created, and the page says these are already the current bookmarks

### Requirement: Only WayMark files are restored
An upload SHALL be refused, with a message saying why, when it isn't a WayMark file, is larger than 10 MiB, or breaks the limits a sync must respect. A refused upload SHALL change nothing.

#### Scenario: A browser's bookmarks file
- **WHEN** the user uploads an HTML bookmarks file exported from a browser
- **THEN** the page says it isn't a WayMark file and suggests importing it into a browser instead, and nothing changes

#### Scenario: A damaged file
- **WHEN** the user uploads a WayMark file whose tree has a bookmark with no address
- **THEN** the page names the problem, as a refused sync would, and nothing changes

#### Scenario: Someone else's upload
- **GIVEN** another user has an upload waiting for confirmation
- **WHEN** a user opens or confirms it by its address
- **THEN** the system responds as if it does not exist

### Requirement: Sync this browser after a restore
After a restore of a version, a snapshot or a file, History SHALL offer "Sync this browser now" beside the confirmation when the browser has the WayMark extension set up for this server, and SHALL NOT show it otherwise. Selecting it SHALL ask the extension to sync and SHALL show the outcome in the page: that the browser now has the restored bookmarks, that it has changes of its own and the extension is asking which bookmarks to keep, or the extension's error.

#### Scenario: Sync after restoring
- **GIVEN** this browser has the extension, with no unsynced changes
- **WHEN** the user restores version 3 in History and selects Sync this browser now
- **THEN** the browser's bookmarks become version 3's, and the page says this browser now has the restored bookmarks

#### Scenario: The browser has changes of its own
- **GIVEN** this browser has the extension and unsynced changes
- **WHEN** the user restores a version and selects Sync this browser now
- **THEN** the browser's bookmarks are unchanged, and the page says to open the extension to choose which bookmarks to keep

#### Scenario: No extension
- **GIVEN** a browser without the WayMark extension
- **WHEN** the user restores a version
- **THEN** no sync button is shown, and the message says browsers pick up the restore at their next check
