# Spec Delta

## MODIFIED Requirements

### Requirement: Inbox input rules
A URL SHALL be required. A URL without a scheme SHALL get `https://` in front. A missing or blank title SHALL be fetched from the page, waiting at most 5 seconds, and SHALL become the URL when it cannot be fetched in time, fetching is off, or the site is on the user's ignore list (which skips the fetch). URLs and titles SHALL follow the same length limits as pushes, and a save that would exceed the tree limits SHALL be refused, creating nothing.

#### Scenario: No scheme and no title
- **WHEN** `example.com/page` is saved without a title and the page cannot be fetched
- **THEN** the bookmark's URL is `https://example.com/page` and its title is the same URL

#### Scenario: Missing URL
- **WHEN** a save has an empty URL
- **THEN** the system refuses it (400 for the API, a message on the form) and creates no version

#### Scenario: Title fetched for an untitled save
- **GIVEN** a page whose `<title>` is "Go Blog"
- **WHEN** its address is saved to the Inbox without a title
- **THEN** the bookmark is saved with the title "Go Blog"

#### Scenario: Ignored site saved without a title
- **GIVEN** the user ignores `mybank.com`
- **WHEN** `https://mybank.com/statements` is saved to the Inbox without a title
- **THEN** no request is sent to it, and the bookmark's title is the address
