# Spec Delta

## MODIFIED Requirements

### Requirement: What search covers
A search SHALL match a page by its bookmark title, fetched and captured titles, URL, domain and host, notes, tags, labels, fetched description, captured excerpt and captured page text. The search box SHALL search bookmarked pages; removed pages (see the Removed area) SHALL be left out of its results, which SHALL end with a link to "Also N matches in Removed" when removed pages match too. A search SHALL only ever return the searching user's pages.

#### Scenario: Found by a note
- **GIVEN** a page titled "Release notes" whose note says "the migration took four hours"
- **WHEN** the user searches `migration`
- **THEN** that page is listed

#### Scenario: Found by label and fetched description
- **GIVEN** a page bookmarked in folder "Work › Infra" whose fetched description mentions "Terraform"
- **WHEN** the user searches `infra terraform`
- **THEN** that page is listed

#### Scenario: Kept page without bookmarks
- **GIVEN** a page that is no longer bookmarked but has the note "salary review"
- **WHEN** the user searches `salary`
- **THEN** the page is not among the results, and a final line "Also 1 match in Removed" links to it in Removed

#### Scenario: Another user's pages never match
- **GIVEN** another user has a page whose title contains "kubernetes"
- **WHEN** the user searches `kubernetes` and has no such page
- **THEN** no pages are listed

#### Scenario: Found by captured page text
- **GIVEN** a captured article whose main text mentions "write-ahead log" but whose title and description do not
- **WHEN** the user searches `"write-ahead log"`
- **THEN** that page is listed
