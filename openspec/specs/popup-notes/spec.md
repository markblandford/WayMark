# popup-notes Specification

## Purpose

Lets the user read and edit a page's note and tags from the browser extension's popup while on the page, without losing unsaved text when the popup closes.

## Requirements

### Requirement: Note and tags in the popup
On a page bookmarked in the browser, the popup SHALL show the page's current note and tags from WayMark and SHALL save edits to both with one action, under the same rules as the web view: a plain-text note of at most 100,000 characters and comma-separated tags. While typing tags it SHALL suggest the user's existing tags. On a page that is not bookmarked, the popup SHALL show no note or tags until the page is saved.

#### Scenario: Edit a note from the popup
- **GIVEN** a bookmarked page with the note "read later"
- **WHEN** the user opens the popup, changes the note to "read chapter 3" and adds the tag `books`, then saves
- **THEN** WayMark's view of the page shows the note "read chapter 3" and the tag "books"

#### Scenario: Not bookmarked yet
- **GIVEN** a page that is not bookmarked
- **WHEN** the user opens the popup
- **THEN** it offers "Save page" and no note or tags, and after saving the page they appear

#### Scenario: Tag suggestions
- **GIVEN** the user has used the tags "Go" and "Reading"
- **WHEN** the user types `re` in the popup's tags field
- **THEN** "Reading" is suggested

#### Scenario: Note too long
- **WHEN** the user saves a note longer than 100,000 characters from the popup
- **THEN** it is refused with the same message as in the web view, the text stays in the popup, and WayMark's note is unchanged

### Requirement: Saving does not capture
Saving a note or tags from the popup SHALL NOT capture the page, and capturing SHALL NOT change the note or tags.

#### Scenario: Save a note only
- **GIVEN** a bookmarked page without a capture
- **WHEN** the user saves a note from the popup
- **THEN** the page has the note and still no capture

### Requirement: Unsaved text is kept as a draft
Text typed in the popup's note or tags and not yet saved SHALL be kept in this browser only, per page, and SHALL be restored and marked "Unsaved draft", with Save and Discard, the next time the popup opens on that page. A draft SHALL be removed when saved or discarded, and drafts older than 30 days SHALL be removed. A draft SHALL be saved under the same conflict check as when it was started.

#### Scenario: Popup closed while typing
- **GIVEN** the user typed "half a thought" in the popup's note
- **WHEN** the popup closes without saving and is opened again on the same page
- **THEN** the note field shows "half a thought" marked as an unsaved draft

#### Scenario: Discard
- **GIVEN** an unsaved draft is shown
- **WHEN** the user chooses Discard
- **THEN** the fields show WayMark's current note and tags and the draft is gone

#### Scenario: Old draft
- **GIVEN** a draft last changed 31 days ago
- **WHEN** the popup opens
- **THEN** the draft is gone

#### Scenario: Draft of a page changed since
- **GIVEN** a draft started when the page's note was "A", and the note was since changed to "B" in the web view
- **WHEN** the user saves the draft
- **THEN** the save is refused as changed elsewhere, showing "B", and the draft text is kept

### Requirement: Bookmarks not synced yet
When a page is bookmarked in the browser but not yet known to WayMark, the popup SHALL send the browser's bookmark changes first and then load the page's note and tags, instead of showing an error.

#### Scenario: Just bookmarked
- **GIVEN** the user bookmarked a page seconds ago and the change has not been sent yet
- **WHEN** the user opens the popup
- **THEN** after a short wait the note and tags fields appear for that page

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
