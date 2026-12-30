# Spec Delta

## MODIFIED Requirements

### Requirement: What search covers
A search SHALL match a page by its bookmark title, fetched and captured titles, URL, domain and host, notes, tags, labels, fetched description, captured excerpt and captured page text. Pages with and without bookmarks SHALL be searched. A search SHALL only ever return the searching user's pages.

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
- **THEN** the page is listed, marked as not bookmarked

#### Scenario: Another user's pages never match
- **GIVEN** another user has a page whose title contains "kubernetes"
- **WHEN** the user searches `kubernetes` and has no such page
- **THEN** no pages are listed

#### Scenario: Found by captured page text
- **GIVEN** a captured article whose main text mentions "write-ahead log" but whose title and description do not
- **WHEN** the user searches `"write-ahead log"`
- **THEN** that page is listed

### Requirement: Results ordered by relevance
While a search is active, results SHALL be ordered by relevance, weighing a match in the title or tags most, then labels and domain, then the description and captured excerpt, then notes, captured page text and the URL. Pages that match equally SHALL be ordered by title.

#### Scenario: Title match ranks above note match
- **GIVEN** a page titled "Terraform modules" and a page titled "Weekly notes" whose note mentions "terraform" once
- **WHEN** the user searches `terraform`
- **THEN** "Terraform modules" is listed first

#### Scenario: Title match ranks above page text
- **GIVEN** a page titled "Postgres vacuum" and a captured article that mentions "vacuum" once in its text
- **WHEN** the user searches `vacuum`
- **THEN** "Postgres vacuum" is listed first

### Requirement: Results show why they matched
In search results, matching words SHALL be highlighted in each page's title and description. When the query also matches other fields, the result SHALL show one short snippet from the highest-ranked such field (tags, labels, notes, captured page text, then URL) with the matching words highlighted. All page text SHALL be escaped; only the highlights are markup.

#### Scenario: Highlight in title
- **WHEN** the user searches `kube` and a page titled "Kubernetes networking" is listed
- **THEN** "Kubernetes" is highlighted in its title

#### Scenario: Note snippet
- **GIVEN** a long note containing "…because the migration ran out of disk…"
- **WHEN** the user searches `migration` and the page is listed only because of its note
- **THEN** the result shows a short extract of the note around "migration", with "migration" highlighted

#### Scenario: Markup in page text stays text
- **GIVEN** a page whose note contains `<script>alert(1)</script> migration`
- **WHEN** the user searches `migration`
- **THEN** the snippet shows the angle brackets as text and no script element is in the page

#### Scenario: Page text snippet
- **GIVEN** a captured article whose text contains "…the planner chose a sequential scan…"
- **WHEN** the user searches `sequential` and nothing else about the page matches
- **THEN** the result shows a "Page text" snippet around "sequential", highlighted
