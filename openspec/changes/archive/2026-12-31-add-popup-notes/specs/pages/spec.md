# Spec Delta

## ADDED Requirements

### Requirement: Edits never silently overwrite each other
Every page SHALL have an edit count that increases each time its note or tags are saved. A save from the web view or the extension SHALL carry the edit count it started from, and SHALL be refused, changing nothing, when the page's count has moved since. The refusal SHALL show the page's current note and tags and keep the user's unsaved text so it can be merged by hand and saved again.

#### Scenario: Two edits of the same page
- **GIVEN** the user opens a page's view in two tabs
- **WHEN** they save a note in the first tab and then a different note in the second
- **THEN** the second save is refused with "changed elsewhere", showing the first tab's note, and the second tab's text is still in its form

#### Scenario: Save again after merging
- **GIVEN** a refused save showing the current note
- **WHEN** the user edits the text and saves again from that form
- **THEN** the save succeeds

#### Scenario: A sync doesn't count as an edit
- **GIVEN** a page's view is open
- **WHEN** a device pushes a tree that renames the page's bookmark, and the user then saves a note
- **THEN** the save succeeds
