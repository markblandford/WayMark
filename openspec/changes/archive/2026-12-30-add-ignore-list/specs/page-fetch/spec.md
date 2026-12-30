# Spec Delta

## MODIFIED Requirements

### Requirement: Fetch details for new pages
When a page is created, unless its site is on the user's ignore list, the server SHALL fetch its address in the background and store the page's title (`<title>`, or `og:title` when absent), its description (`meta name="description"`, or `og:description` when absent) and its site's favicon. Only `text/html` responses SHALL be read, and only up to 1 MiB.

#### Scenario: New bookmark gets details
- **GIVEN** a site whose page has a title and a description meta tag
- **WHEN** a version adds a bookmark for it and the fetcher runs
- **THEN** the page has that fetched title and description, and its site's icon is stored

#### Scenario: Not an HTML page
- **WHEN** the address returns a PDF or an image
- **THEN** no title or description is stored and the page is marked as fetched without details

#### Scenario: Ignored site not fetched
- **GIVEN** the user ignores `mybank.com`
- **WHEN** a version adds a bookmark for `https://www.mybank.com/accounts`
- **THEN** no request is sent to that address and the page shows "Not fetched: on your ignore list"

### Requirement: Fetch again on request
A signed-in user SHALL be able to fetch a page's details again from its page view, unless its site is on their ignore list, which SHALL replace the stored title, description and favicon with what is fetched now and show the outcome.

#### Scenario: Refresh a page's details
- **GIVEN** a page whose description changed on the site
- **WHEN** the user chooses "Fetch again"
- **THEN** the page shows the new description

#### Scenario: Ignored page
- **GIVEN** a page whose site the user ignores
- **WHEN** the user opens its page view
- **THEN** "Fetch again" is not offered, and a note links to the Ignored sites page
