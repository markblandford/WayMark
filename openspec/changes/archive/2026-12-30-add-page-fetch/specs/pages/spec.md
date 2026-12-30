# Spec Delta

## MODIFIED Requirements

### Requirement: Pages without bookmarks keep only content
When a page's URL is no longer in the current tree, the page SHALL be kept and marked not bookmarked if it has content the user added (notes or tags), and SHALL be deleted otherwise. Fetched details (title, description, favicon) SHALL NOT count as content and SHALL be deleted with the page. When the URL is bookmarked again, the kept page SHALL be marked bookmarked again with its content unchanged.

#### Scenario: Annotated page survives removal and return
- **GIVEN** a page with a note
- **WHEN** its bookmark is removed, and a later version (for example a restore) bookmarks it again
- **THEN** the page was kept as not bookmarked in between, and afterwards is bookmarked with the same note

#### Scenario: Empty page is removed
- **GIVEN** a page with no notes or tags
- **WHEN** its bookmark is removed
- **THEN** the page no longer exists

#### Scenario: Fetched details do not keep a page
- **GIVEN** a page with a fetched title and description but no notes or tags
- **WHEN** its bookmark is removed
- **THEN** the page and its fetched details no longer exist
