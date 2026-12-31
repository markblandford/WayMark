# labels Specification

## Purpose

Brings the user's bookmark folders into WayMark as labels on pages, and lets them find pages by folder, by domain, or by browsing the tree.

## Requirements

### Requirement: Labels from folders
A page SHALL have one label for each folder it is bookmarked in within the current tree: the folder path without the root (toolbar, menu, other, mobile). The same path under different roots SHALL be the same label. A bookmark directly in a root SHALL give its page no label from that bookmark. Labels SHALL be read-only in WayMark.

#### Scenario: Page in two folders
- **GIVEN** `https://go.dev/doc` is bookmarked in Toolbar › Work › Go and in Other bookmarks › Reading
- **WHEN** the user views the page
- **THEN** its labels are "Work › Go" and "Reading"

#### Scenario: Same folder name under two roots
- **GIVEN** a folder "Work" in the toolbar and a folder "Work" in Other bookmarks, each with a bookmark
- **WHEN** the user opens the label list
- **THEN** there is one label "Work" counting both pages

#### Scenario: Bookmark directly in a root
- **GIVEN** a bookmark placed directly on the toolbar and nowhere else
- **WHEN** the user views its page
- **THEN** the page has no labels

### Requirement: Folder names are kept exactly
Labels SHALL be identified by their sequence of folder names, so a folder whose title contains the display separator, or any other character, SHALL NOT be confused with nested folders.

#### Scenario: Separator inside a folder title
- **GIVEN** a folder titled "A › B" and, separately, a folder "B" inside a folder "A"
- **WHEN** the user filters by each label
- **THEN** each filter lists only the pages in that folder

### Requirement: Label filter includes sub-folders
Filtering the Pages list by a label SHALL list every page that has that label or any label below it.

#### Scenario: Parent label
- **GIVEN** pages labelled "Work", "Work › Go" and "Personal"
- **WHEN** the user filters by "Work"
- **THEN** the pages labelled "Work" and "Work › Go" are listed, and not the one labelled "Personal"

### Requirement: Label list with counts
The Pages list SHALL show the user's labels as a tree, each with the number of distinct pages that have it or a label below it, in folder-name order.

#### Scenario: Counts include sub-folders
- **GIVEN** two pages labelled "Work" and three labelled "Work › Go", one of which is also labelled "Work"
- **WHEN** the user opens Pages
- **THEN** "Work" shows 4 and "Work › Go" shows 3

### Requirement: Domains list
The web view SHALL list the registrable domains of the user's bookmarked pages with their page counts, most pages first, each linking to the Pages list filtered by that domain. Removed pages SHALL NOT be counted.

#### Scenario: Pages by domain
- **GIVEN** pages on `pkg.go.dev`, `go.dev` and `bbc.co.uk`
- **WHEN** the user opens Domains and selects `go.dev`
- **THEN** Domains shows `go.dev` with 2 and `bbc.co.uk` with 1, and the filtered list shows the two go.dev pages

#### Scenario: Removed pages not counted
- **GIVEN** a bookmarked page and a removed page on `go.dev`
- **WHEN** the user opens Domains
- **THEN** `go.dev` is shown with 1

### Requirement: Browse the tree
The web view SHALL show the current bookmark tree folder by folder: the roots first, then a selected folder's direct contents (folders, bookmarks and separators) in order, with the path to it. A bookmark with a page SHALL link to that page. Asking for a folder that does not exist in the current tree SHALL answer 404.

#### Scenario: Open a folder
- **GIVEN** the toolbar has a folder "Work" containing a folder "Go" and a bookmark "Plan"
- **WHEN** the user browses Toolbar, then Work
- **THEN** the page shows "Toolbar › Work" and lists the folder "Go" and the bookmark "Plan", which links to its page

#### Scenario: Folder no longer there
- **WHEN** the user opens a browse address for a folder that the current tree does not have
- **THEN** the system responds 404
