# Spec Delta

## MODIFIED Requirements

### Requirement: When backups run
The extension SHALL attempt a push only when bookmarks are created, changed, moved or deleted by the user (waiting until about 3 seconds after the last change, or about 30 seconds if the browser suspends the extension first) and when the user chooses "Sync now". It SHALL NOT push on a timer or when the browser starts, and SHALL NOT attempt pushes until settings are saved, or while a conflict is waiting for the user's choice.

#### Scenario: Several quick edits
- **GIVEN** settings are saved
- **WHEN** the user makes five bookmark edits, each less than 3 seconds after the one before
- **THEN** one push is attempted about 3 seconds after the last edit

#### Scenario: Browser starts without changes
- **GIVEN** settings are saved and no bookmarks change
- **WHEN** the browser starts and stays open for an hour without gaining focus after start-up
- **THEN** no push is attempted

#### Scenario: Not configured
- **GIVEN** no settings are saved
- **WHEN** bookmarks change
- **THEN** no request is sent to any server

#### Scenario: A new bookmark reaches WayMark quickly
- **GIVEN** settings are saved
- **WHEN** the user bookmarks a page and changes nothing else
- **THEN** the bookmark is sent to WayMark about 3 seconds later, without "Sync now"
