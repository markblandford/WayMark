## ADDED Requirements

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
