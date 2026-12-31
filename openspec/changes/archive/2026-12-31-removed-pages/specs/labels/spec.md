# Spec Delta

## MODIFIED Requirements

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
