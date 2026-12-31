# Spec Delta

## MODIFIED Requirements

### Requirement: Pages list and filters
The web view SHALL list the user's bookmarked pages by title, showing each page's domain, labels and tags; pages that are no longer bookmarked are listed under Removed instead. It SHALL filter by one label (including sub-folders), one tag (ignoring case), one domain and a search query, all of which can be combined so that a page must match every active filter, and SHALL show each active filter as a chip that removes it. The tag list SHALL only be shown once the user has used tags.

#### Scenario: Filter by tag
- **GIVEN** pages tagged "Go" and pages without that tag
- **WHEN** the user filters by tag `go`
- **THEN** only the pages tagged "Go" are listed

#### Scenario: Filter not bookmarked
- **GIVEN** a page kept for its note after its last bookmark was removed
- **WHEN** the user opens Pages
- **THEN** the page is not listed, and the sidebar links to Removed, where it is

#### Scenario: Combine label and domain
- **GIVEN** pages under "Work" on `go.dev` and on `example.com`, and a page on `go.dev` under "Personal"
- **WHEN** the user filters by label "Work" and domain `go.dev`
- **THEN** only the Work pages on go.dev are listed, and chips for "Work" and "go.dev" are shown

#### Scenario: Remove one filter
- **GIVEN** the list is filtered by label "Work" and domain `go.dev`
- **WHEN** the user removes the domain chip
- **THEN** the list is filtered by "Work" only

#### Scenario: No tags yet
- **GIVEN** the user has never tagged a page
- **WHEN** the user opens Pages
- **THEN** no tag list is shown

#### Scenario: Search combined with a label
- **GIVEN** pages mentioning "kubernetes" under "Work" and under "Personal"
- **WHEN** the user searches `kubernetes` and filters by label "Work"
- **THEN** only the Work pages mentioning kubernetes are listed, with chips for the search and for "Work"

#### Scenario: Remove the search chip
- **GIVEN** the list is filtered by search `kubernetes` and label "Work"
- **WHEN** the user removes the search chip
- **THEN** all Work pages are listed in title order
