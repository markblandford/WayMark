# extension-popup Specification

## Purpose

Defines what the browser extension's popup shows and in what order, so it centres on the page the user is on and keeps sync status out of the way until it needs attention.

## Requirements

### Requirement: The page comes first
The popup SHALL show, from the top: a section for the current page (its capture thumbnail when it has one, its title and address, and its capture and open actions), then the page's note and tags, then the sync status. The extension's options SHALL be reachable from a small control in the popup's header.

#### Scenario: Bookmarked page with a capture
- **GIVEN** a bookmarked, captured page with a note
- **WHEN** the user opens the popup on it
- **THEN** the page's thumbnail, title and address come first, then its note and tags, then a one-line sync status

#### Scenario: A browser page
- **WHEN** the user opens the popup on a browser settings page
- **THEN** the page section says pages like this can't be captured, and no note or tags are shown

### Requirement: Sync status is one line until needed
The sync section SHALL show one line: the status and when the last sync was. It SHALL expand on request to show "Sync now" and the details (version, counts, messages). It SHALL be expanded when the popup opens if the user must act: a choice between bookmarks is waiting, or the device key was not accepted.

#### Scenario: Up to date
- **GIVEN** the last sync succeeded
- **WHEN** the user opens the popup
- **THEN** the sync section is one line, "Up to date" with the time, and expands when selected

#### Scenario: A choice is waiting
- **GIVEN** WayMark is waiting for the user to choose which bookmarks to keep
- **WHEN** the user opens the popup
- **THEN** the sync section is already expanded, showing the two choices

### Requirement: Sized to its content
The popup SHALL have a fixed width and a height that follows its content, growing and shrinking as sections expand and collapse, without scroll bars for content that fits on screen.

#### Scenario: Expanding a long note
- **GIVEN** a page with a long note shown as a preview
- **WHEN** the user chooses "Show all"
- **THEN** the popup grows to show the whole note, and shrinks again when collapsed
