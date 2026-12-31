# removed-pages Specification

## Purpose

Keeps pages whose bookmarks were removed, but which have a note, out of the user's bookmarks and in one place where they can be found, bookmarked again or deleted.

## Requirements

### Requirement: The Removed area
The web view SHALL list the user's pages that are no longer bookmarked in a Removed area, most recently removed first, each with its title, address, a preview of its note and when its bookmark was removed. The Pages sidebar SHALL link to it with the number of removed pages. Removed pages SHALL never be deleted automatically.

#### Scenario: A bookmark with a note is removed
- **GIVEN** a bookmarked page with the note "salary review"
- **WHEN** its last bookmark is removed in a browser and synced
- **THEN** the page appears first in Removed with "salary review" and the time it was removed, and the sidebar shows "Removed (1)"

#### Scenario: Nothing removed
- **WHEN** the user has no removed pages
- **THEN** the sidebar shows "Removed (0)" and the Removed area says there is nothing in it

### Requirement: Searching removed pages
The Removed area SHALL have a search, with the same syntax and highlighting as the search box, that searches only removed pages.

#### Scenario: Search in Removed
- **GIVEN** removed pages with the notes "salary review" and "holiday plans"
- **WHEN** the user searches `salary` in Removed
- **THEN** only the "salary review" page is listed

### Requirement: Bookmark a removed page again
The user SHALL be able to bookmark a removed page again from Removed or from the page's view, which SHALL save its address to the WayMark Inbox with its title, after which the page SHALL be bookmarked, leave Removed, and keep its note and tags.

#### Scenario: Bookmark again
- **GIVEN** a removed page with a note
- **WHEN** the user chooses "Bookmark again"
- **THEN** the address is in the WayMark Inbox folder, the page is back in the Pages list with its note, and Removed no longer lists it

### Requirement: Delete a removed page
The user SHALL be able to delete a removed page, with its note and tags, after confirming on a page that names it. Bookmarked pages SHALL NOT be deletable this way.

#### Scenario: Delete after confirming
- **GIVEN** a removed page
- **WHEN** the user chooses "Delete" and confirms
- **THEN** the page, its note and its tags no longer exist

#### Scenario: Cancelled
- **WHEN** the user chooses "Delete" and then cancels
- **THEN** nothing changes

#### Scenario: A bookmarked page
- **WHEN** a delete is requested for a page that is bookmarked
- **THEN** it is refused and the page is unchanged

### Requirement: A removed page's view
A removed page's own view SHALL say that its bookmark was removed, and when, and SHALL offer "Bookmark again" and "Delete". Its note and tags SHALL still be editable there.

#### Scenario: Opening a removed page
- **GIVEN** a page whose bookmark was removed yesterday
- **WHEN** the user opens its view
- **THEN** it says "This page's bookmark was removed" with the date, and offers both actions above the note
