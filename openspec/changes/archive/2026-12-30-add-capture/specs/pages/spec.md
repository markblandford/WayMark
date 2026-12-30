# Spec Delta

## MODIFIED Requirements

### Requirement: Pages without bookmarks keep only content
When a page's URL is no longer in the current tree, the page SHALL be kept and marked not bookmarked if it has a note, and SHALL be deleted otherwise. Tags, captures and fetched details (title, description, favicon) SHALL NOT keep a page and SHALL be deleted with it. When the URL is bookmarked again, the kept page SHALL be marked bookmarked again with its content unchanged.

#### Scenario: Annotated page survives removal and return
- **GIVEN** a page with a note
- **WHEN** its bookmark is removed, and a later version (for example a restore) bookmarks it again
- **THEN** the page was kept as not bookmarked in between, and afterwards is bookmarked with the same note

#### Scenario: Empty page is removed
- **GIVEN** a page with no note
- **WHEN** its bookmark is removed
- **THEN** the page no longer exists

#### Scenario: Fetched details do not keep a page
- **GIVEN** a page with a fetched title and description but no note
- **WHEN** its bookmark is removed
- **THEN** the page and its fetched details no longer exist

#### Scenario: Tags and captures do not keep a page
- **GIVEN** a page with tags and a capture the user saved, but no note
- **WHEN** its bookmark is removed
- **THEN** the page, its tags and its capture no longer exist

#### Scenario: Pages kept only for tags are removed on upgrade
- **GIVEN** a page that is no longer bookmarked and was kept only for its tags
- **WHEN** the server is upgraded to this version
- **THEN** the page and its tags no longer exist
