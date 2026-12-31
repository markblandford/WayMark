# pages Specification

## Purpose

Gives every bookmarked web address a page that holds what native bookmarks lack, starting with notes and tags, independent of where or how many times it is bookmarked.

## Requirements

### Requirement: Pages from bookmarks
Every bookmark with an `http:` or `https:` URL in the user's current tree SHALL have a page, with one page per normalised URL however many times it is bookmarked. Bookmarks with other schemes SHALL NOT have pages. A page's title SHALL be the title of its first bookmark in tree order.

#### Scenario: Same page in two folders
- **GIVEN** `https://go.dev/` is bookmarked in Toolbar › Work and in Other bookmarks
- **WHEN** the user opens Pages
- **THEN** there is exactly one page for it, and its view lists both folders

#### Scenario: Bookmarklet has no page
- **WHEN** the tree contains a `javascript:` bookmark
- **THEN** no page is created for it

### Requirement: URL normalisation
A page's key SHALL be its URL with the scheme and host lowercased, default ports removed, an empty path replaced by `/`, and known tracking parameters (such as `utm_*`, `fbclid`, `gclid`) removed. Everything else, including the fragment, the remaining query parameters and their order, and http versus https, SHALL be kept. Each page SHALL record the version of these rules that produced its key.

#### Scenario: Variants of one address share a page
- **GIVEN** bookmarks for `HTTPS://Go.dev:443?utm_source=x` and `https://go.dev/`
- **WHEN** pages are built
- **THEN** both belong to one page whose key is `https://go.dev/`

#### Scenario: Different pages stay different
- **GIVEN** bookmarks for `http://go.dev/`, `https://go.dev/#tour` and `https://go.dev/?q=1`
- **WHEN** pages are built
- **THEN** each has its own page

### Requirement: Domains
Each page SHALL record its exact host and its registrable domain according to the Public Suffix List. For an IP address or a single-label host such as `localhost`, the registrable domain SHALL be the host itself.

#### Scenario: Subdomain and public suffix
- **WHEN** pages are built for `https://pkg.go.dev/net/http` and `https://user.github.io/x`
- **THEN** their registrable domains are `go.dev` and `user.github.io`, and their hosts are `pkg.go.dev` and `user.github.io`

### Requirement: Pages follow the current tree
Every new version of the tree (from a push, a restore, a snapshot restore or an Inbox save) SHALL update the user's pages in the same transaction, so pages always match the current version. Pages SHALL be built once at startup for users who have versions but no pages yet.

#### Scenario: New bookmark
- **WHEN** a device pushes a version that adds a bookmark for a new address
- **THEN** a page for it exists as soon as the push succeeds

#### Scenario: Existing data after upgrading
- **GIVEN** a user with tree versions from before pages existed
- **WHEN** the server starts
- **THEN** that user has a page for every http(s) address in their current version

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

### Requirement: Notes
A user SHALL be able to write a plain-text note on a page, up to 100,000 characters. Notes SHALL be shown exactly as typed, with line breaks kept and Markdown syntax not rendered, and `http`/`https` web addresses in them SHALL be shown as links. Everything else SHALL be shown as text, never as HTML.

#### Scenario: Note with a link and Markdown
- **WHEN** the user saves the note `**Read** https://go.dev/doc <b>x</b>`
- **THEN** the page shows `**Read**` and `<b>x</b>` as typed, and the address as a link

#### Scenario: Note too long
- **WHEN** the user saves a note longer than 100,000 characters
- **THEN** it is refused with a message and the previous note is unchanged

### Requirement: Tags
A user SHALL be able to give a page any number of flat tags, entered as a comma-separated list. Tags SHALL be trimmed, empty ones ignored, each at most 100 characters, and matched ignoring case, so a page cannot have the same tag twice. A tag SHALL be displayed as it was first typed for that user.

#### Scenario: Tags entered with mixed case and spaces
- **WHEN** the user saves the tags ` Go, learning ,go,, Reading `
- **THEN** the page has the tags "Go", "learning" and "Reading"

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

### Requirement: Pages are scoped to their owner
Users SHALL only see and edit their own pages, notes and tags. Two users bookmarking the same address SHALL have separate pages.

#### Scenario: Another user's page
- **GIVEN** user A has a page
- **WHEN** user B requests to view it or save notes or tags on it
- **THEN** the system responds 404 and A's page is unchanged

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
