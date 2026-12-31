# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Bookmarks not synced yet
When a page is bookmarked in the browser but not yet known to WayMark, the popup SHALL say it is sending the bookmark, send the browser's bookmark changes, and then show the page's note and tags, instead of showing an error.

#### Scenario: Just bookmarked
- **GIVEN** the user bookmarked a page seconds ago and the change has not been sent yet
- **WHEN** the user opens the popup
- **THEN** it says "Sending this bookmark to WayMark…", and then shows "Add note" for that page

## REMOVED Requirements

### Requirement: Saving does not capture
**Reason**: The popup no longer saves notes or tags, so there is no save to keep apart from capturing.
**Migration**: Edit notes and tags on the page in WayMark ("Edit note" in the popup opens it). Capturing still never changes them.

### Requirement: Unsaved text is kept as a draft
**Reason**: There is nothing to type in the popup any more; long notes are edited in WayMark, where a page doesn't close on an outside click.
**Migration**: Drafts left in browser storage are deleted when the extension updates. Unsaved text in an old draft should be copied out before updating.

### Requirement: Note and tags in the popup
**Reason**: The popup shows the note and tags read-only instead of editing them; replaced by "Note and tags shown in the popup".
**Migration**: Choose "Edit note" or "Edit tags" in the popup to edit them on the page in WayMark, with the same rules as before.

