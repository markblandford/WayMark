# tree-history Specification

## Purpose

Lets a user see every version of their bookmark tree in the web view and bring an old version back, so a bad sync (for example a browser that wiped its bookmarks) can be undone.

## Requirements

### Requirement: History list
A signed-in user SHALL be able to list their tree versions, newest first. Each entry SHALL show the version number, creation time, origin (device name, or "restored from version N"), and the number of bookmarks and folders, with the current version marked.

#### Scenario: Versions are listed newest first
- **GIVEN** the user has versions 1 to 3, where version 3 was pushed by "Laptop Chrome"
- **WHEN** they open History
- **THEN** they see versions 3, 2, 1 in that order
- **AND** version 3 is marked current and shows "Laptop Chrome" and its bookmark and folder counts

#### Scenario: No versions yet
- **GIVEN** a user with no versions
- **WHEN** they open History
- **THEN** the page says nothing has been synced yet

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
