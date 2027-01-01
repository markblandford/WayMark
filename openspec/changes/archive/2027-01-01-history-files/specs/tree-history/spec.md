## ADDED Requirements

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
