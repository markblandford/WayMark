## ADDED Requirements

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
