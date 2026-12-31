# popup-notes Specification

## Purpose

Shows a page's note and tags in the browser extension's popup while the user is on the page, with links to edit them in WayMark, and gives device keys an API for a page's note and tags.

## Requirements

### Requirement: Bookmarks not synced yet
When a page is bookmarked in the browser but not yet known to WayMark, the popup SHALL say it is sending the bookmark, send the browser's bookmark changes, and then show the page's note and tags, instead of showing an error.

#### Scenario: Just bookmarked
- **GIVEN** the user bookmarked a page seconds ago and the change has not been sent yet
- **WHEN** the user opens the popup
- **THEN** it says "Sending this bookmark to WayMark…", and then shows "Add note" for that page

### Requirement: API for a page's note and tags
With a device key, `GET /api/ext/pages?url=` SHALL return the key owner's page for that address (id, address, title, note, tags and edit count) or 404; `PUT /api/ext/pages/{id}` SHALL save its note and tags given the edit count they started from, answering 409 with the current note, tags and edit count when the page changed since; and `GET /api/ext/tags` SHALL return the owner's tags. Another user's page SHALL be answered as 404.

#### Scenario: Save through the API
- **WHEN** a device sends the note "x" and tags "a, b" with the page's current edit count
- **THEN** the response is 200 with the new edit count, and the page has that note and tags

#### Scenario: Conflict through the API
- **WHEN** a device sends an edit with an older edit count
- **THEN** the response is 409 with the current note, tags and edit count, and nothing changes

#### Scenario: Another user's page
- **WHEN** a device asks for or saves a page id that belongs to another user
- **THEN** the response is 404

### Requirement: Note and tags shown in the popup
On a page bookmarked in the browser, the popup SHALL show the page's current note and tags from WayMark, read-only, with a long note shortened to its first lines and expandable in place. It SHALL offer "Edit note" ("Add note" when there is none) and "Edit tags", which open the page in WayMark in a new tab, ready to type in the note or tags. On a page that is not bookmarked, the popup SHALL show no note or tags.

#### Scenario: Note shown, edited on the web
- **GIVEN** a bookmarked page with the note "read chapter 3" and the tag "books"
- **WHEN** the user opens the popup and chooses "Edit note"
- **THEN** the popup shows the note and tag, and a new tab opens the page in WayMark with the cursor in the note

#### Scenario: Edit tags
- **WHEN** the user chooses "Edit tags"
- **THEN** the page opens in WayMark with its tags section open and the cursor in the tags field

#### Scenario: Long note
- **GIVEN** a note of twenty lines
- **WHEN** the user opens the popup
- **THEN** the first few lines are shown with "Show all", which shows the whole note

#### Scenario: Not bookmarked yet
- **GIVEN** a page that is not bookmarked
- **WHEN** the user opens the popup
- **THEN** it offers "Save page" and no note or tags, and after saving the page, "Add note" appears

#### Scenario: Markup in a note stays text
- **WHEN** the note contains `<b>bold</b>`
- **THEN** the popup shows the angle brackets as typed
