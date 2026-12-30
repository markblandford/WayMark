# page-fetch Specification

## Purpose

Gives every page a short public summary (its own title and description) and its site's icon by fetching it from the server, safely and politely, without browser permissions.

## Requirements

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

### Requirement: Fetching never reaches private networks
Every fetch SHALL refuse addresses that resolve to loopback, private, link-local, unique-local, carrier-grade NAT, multicast or unspecified IP ranges, checked on the address actually connected to, and again for every redirect. Redirects SHALL be limited to 5, each request to 10 seconds, and only `http` and `https` SHALL be fetched.

#### Scenario: Bookmark of an internal address
- **WHEN** a page's address is `http://192.168.1.1/` or a name that resolves to `127.0.0.1`
- **THEN** no request is sent and the page is marked as not fetchable

#### Scenario: Redirect into the private network
- **WHEN** a public address redirects to `http://169.254.169.254/`
- **THEN** the redirect is not followed and nothing from it is stored

#### Scenario: Slow or huge response
- **WHEN** a server takes longer than 10 seconds, or sends more than 1 MiB of HTML
- **THEN** the fetch stops at the limit without blocking other fetches

### Requirement: Polite fetching with retries
The fetcher SHALL make at most one request at a time to the same host, at most 2 requests per second overall, and identify itself with a `WayMark` user agent. A fetch that fails for a network or server error SHALL be retried up to 3 times with growing delays; a page that is refused (private address, 4xx) SHALL NOT be retried automatically.

#### Scenario: Temporary server error
- **WHEN** a site answers 503
- **THEN** the page is retried later, and after 3 failed attempts it is marked as failed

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

### Requirement: Favicons are served by WayMark
Favicons SHALL be stored once per site per user, only in PNG, ICO, GIF or JPEG format and at most 100 KB, and SHALL be served to the web view by WayMark itself, never by linking to the site. SVG icons SHALL NOT be stored.

#### Scenario: Icon shown in the list
- **GIVEN** a page whose site has a PNG favicon
- **WHEN** the user opens Pages
- **THEN** the icon is shown next to the page, loaded from WayMark

#### Scenario: SVG icon refused
- **WHEN** a site's only icon is an SVG
- **THEN** no icon is stored for it

### Requirement: Showing fetched details
The page view SHALL show the fetched title and description, and the Pages list SHALL show the description under each title. A page's bookmark title SHALL stay its primary title; the fetched title SHALL be used in its place only when the bookmark title is empty or equal to the address.

#### Scenario: Bookmark saved without a real title
- **GIVEN** a page whose bookmark title is its address
- **WHEN** the page's details are fetched with the title "Go Blog"
- **THEN** the Pages list shows "Go Blog" as the page's title

### Requirement: Fetching can be switched off
Setting `WAYMARK_FETCH=off` SHALL stop all outbound fetching: no background fetches, no Inbox title lookups, and no "Fetch again".

#### Scenario: Fetching off
- **GIVEN** the server runs with `WAYMARK_FETCH=off`
- **WHEN** pages are created and Inbox saves arrive without titles
- **THEN** no outbound request is made, and Inbox bookmarks use their address as title
