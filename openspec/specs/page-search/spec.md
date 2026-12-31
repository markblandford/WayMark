# page-search Specification

## Purpose

Lets a user find their pages by words from anything WayMark knows about them: titles, address, notes, tags, folder labels and fetched descriptions.

## Requirements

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

### Requirement: Query syntax
Every plain word SHALL have to match, in any searched field, and SHALL also match longer words starting with it. Text in double quotes SHALL match as a phrase. A word or phrase preceded by `-` SHALL exclude pages containing it. `OR` between two terms SHALL match either. Case and accents SHALL be ignored, and words SHALL NOT be reduced to their stems.

#### Scenario: Every word and prefixes
- **GIVEN** pages titled "Kubernetes networking" and "Kubernetes storage"
- **WHEN** the user searches `kube net`
- **THEN** only "Kubernetes networking" is listed

#### Scenario: Phrase
- **GIVEN** pages titled "Go by example" and "Example of Go"
- **WHEN** the user searches `"go by example"`
- **THEN** only "Go by example" is listed

#### Scenario: Exclude a word
- **GIVEN** pages titled "Postgres backups" and "Postgres replication"
- **WHEN** the user searches `postgres -backups`
- **THEN** only "Postgres replication" is listed

#### Scenario: Either word
- **GIVEN** pages titled "Rust book", "Go tour" and "Python docs"
- **WHEN** the user searches `rust OR go`
- **THEN** "Rust book" and "Go tour" are listed

#### Scenario: Case and accents ignored, no stemming
- **GIVEN** a page titled "Café Running Club"
- **WHEN** the user searches `cafe`, and then `run`, and then `ran`
- **THEN** the first two searches list it and `ran` does not

### Requirement: Any query is accepted
No search input SHALL cause an error. Characters with special meaning to the search engine SHALL be treated as ordinary text, and unbalanced quotes SHALL be treated as closed at the end of the input. A query made only of excluded terms SHALL list every page that contains none of them. A query with no words SHALL be treated as no search. Queries longer than 500 characters SHALL be cut to 500.

#### Scenario: Special characters
- **WHEN** the user searches `c++ (title:go) NEAR* "unclosed`
- **THEN** the list is shown without an error, matching the words as plain text

#### Scenario: Only exclusions
- **GIVEN** pages titled "Postgres backups" and "Go tour"
- **WHEN** the user searches `-postgres`
- **THEN** only "Go tour" is listed

#### Scenario: Empty query
- **WHEN** the user submits the search box with only spaces or punctuation
- **THEN** the unfiltered Pages list is shown, with no search chip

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

### Requirement: Search box in the navigation
Every signed-in web page SHALL show a search box in the navigation. Submitting it SHALL open the Pages list with the query applied, and on the Pages list the box SHALL show the current query. Pressing `/` outside a text field SHALL focus the box.

#### Scenario: Search from another page
- **GIVEN** the user is on the History page
- **WHEN** the user types `kube` in the search box and presses Enter
- **THEN** the Pages list opens showing results for `kube`, with `kube` still in the box

#### Scenario: Slash focuses
- **GIVEN** the user is on any page and no text field has focus
- **WHEN** the user presses `/`
- **THEN** the search box has focus and the `/` is not typed into it

### Requirement: Search API for device keys
`GET /api/ext/search?q=` SHALL return the device key owner's pages matching the query, using the same syntax, scope and order as the web view, as JSON with each page's id, URL, display title, domain, description and whether it is bookmarked. It SHALL return at most 20 pages unless a `limit` of at most 100 is given. An empty query SHALL return an empty list.

#### Scenario: Search with a device key
- **GIVEN** the user has a page titled "Kubernetes networking"
- **WHEN** a device with the user's key requests `/api/ext/search?q=kube`
- **THEN** the response is 200 with that page's id, URL and title in the results

#### Scenario: Without a valid key
- **WHEN** the request has no key or a revoked one
- **THEN** the response is 401 and no pages are returned

#### Scenario: Bad limit
- **WHEN** a device requests `/api/ext/search?q=go&limit=1000`
- **THEN** the response is 400 with an error message

### Requirement: Search results stay current
A change to anything searched SHALL be reflected in the very next search: a new or removed bookmark, a renamed bookmark or folder, saved notes or tags, and fetched details. Pages that existed before search was added SHALL be searchable after the upgrade without any action.

#### Scenario: Renamed folder
- **GIVEN** a page bookmarked in folder "Infra"
- **WHEN** a device pushes a tree where the folder is renamed "Platform"
- **THEN** a search for `platform` lists the page and a search for `infra` no longer does

#### Scenario: Saved note
- **WHEN** the user saves the note "ask Sam about quotas" on a page
- **THEN** a search for `quotas` lists that page

#### Scenario: Deleted page
- **GIVEN** a page without notes or tags matching `kube`
- **WHEN** its last bookmark is removed
- **THEN** a search for `kube` no longer lists it

#### Scenario: Existing pages after upgrade
- **GIVEN** a database with pages created before search existed
- **WHEN** the server starts with this version
- **THEN** those pages are found by search
