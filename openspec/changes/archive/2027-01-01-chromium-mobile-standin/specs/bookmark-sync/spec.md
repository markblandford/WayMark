## ADDED Requirements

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
