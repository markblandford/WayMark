# Spec Delta

## MODIFIED Requirements

### Requirement: History list
A signed-in user SHALL be able to list their tree versions, newest first. Each entry SHALL show the version number, creation time, origin (device name, "restored from version N", or "restored from a snapshot from <device>"), and the number of bookmarks and folders, with the current version marked.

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

## ADDED Requirements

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
