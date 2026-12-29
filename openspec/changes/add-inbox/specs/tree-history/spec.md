# Spec Delta

## MODIFIED Requirements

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
