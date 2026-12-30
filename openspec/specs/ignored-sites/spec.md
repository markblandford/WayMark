# ignored-sites Specification

## Purpose

Lets a user name sites that WayMark must never contact on its own, such as banking, webmail or login-walled tools, and removes what was already fetched from them.

## Requirements

### Requirement: Entries cover a host and everything below it
An ignored-site entry SHALL match a page whose host equals the entry or ends with a dot followed by the entry. Entries SHALL be stored in lower case, without scheme, path, query, port, trailing dot or a leading `www.`, so that a pasted URL is accepted. A typed entry SHALL be an ASCII host name (letters, digits, hyphens, dots; international names in their `xn--` form) or an IPv4 address; the ignore shortcuts SHALL use the page's host exactly as stored.

#### Scenario: Subdomains are covered
- **GIVEN** the entry `mybank.com`
- **THEN** pages on `mybank.com`, `www.mybank.com` and `secure.mybank.com` are ignored, and pages on `notmybank.com` and `mybank.co.uk` are not

#### Scenario: A narrower entry
- **GIVEN** the entry `mail.google.com`
- **THEN** pages on `mail.google.com` are ignored and pages on `docs.google.com` and `google.com` are not

#### Scenario: Pasting a URL
- **WHEN** the user adds `https://WWW.MyBank.com:443/login?next=/`
- **THEN** the entry `mybank.com` is stored

#### Scenario: Not a host
- **WHEN** the user adds `not a site`, `bücher.example` or an empty value
- **THEN** nothing is stored and the page says the entry is not a valid site, suggesting the Ignore link on the Domains page for international names

### Requirement: The list stays small and non-overlapping
A user SHALL have at most 500 entries. An entry equal to or covered by an existing entry SHALL be refused, naming the entry that covers it. A new entry that covers existing entries SHALL replace them, and the page SHALL say which entries it replaced.

#### Scenario: Already covered
- **GIVEN** the entry `google.com`
- **WHEN** the user adds `mail.google.com`
- **THEN** nothing changes and the page says "mail.google.com is already covered by google.com"

#### Scenario: Wider entry replaces narrower ones
- **GIVEN** the entries `mail.google.com` and `docs.google.com`
- **WHEN** the user adds `google.com`
- **THEN** the list holds `google.com` only, and the page says it replaced `mail.google.com` and `docs.google.com`

#### Scenario: Limit reached
- **GIVEN** 500 entries
- **WHEN** the user adds another
- **THEN** it is refused with a message saying the limit is 500

### Requirement: Adding a site removes what was fetched from it
When an entry is added, the fetched title, fetched description, fetch error and automatic capture of every page it covers, and the stored icons of every host it covers, SHALL be removed in the same transaction, and those pages SHALL show "Not fetched: on your ignore list". Bookmark titles, notes, tags and labels SHALL NOT change, and search SHALL no longer find those pages by the removed details.

#### Scenario: Fetched details removed
- **GIVEN** a page on `secure.mybank.com` with the fetched title "Sign in" and an icon
- **WHEN** the user ignores `mybank.com`
- **THEN** the page has no fetched title, description or icon, shows "Not fetched: on your ignore list", and a search for `sign` no longer finds it by that title

#### Scenario: Notes stay
- **GIVEN** a page on `mybank.com` with a note
- **WHEN** the user ignores `mybank.com`
- **THEN** the note and the bookmark title are unchanged

#### Scenario: Automatic captures removed, click captures kept
- **GIVEN** a page on `mybank.com` with an automatic capture and another with a click capture
- **WHEN** the user ignores `mybank.com`
- **THEN** the automatic capture is removed and the click capture stays

### Requirement: Removing a site fetches its pages again
When an entry is removed, every page it covered, and that no remaining entry covers, SHALL be queued to be fetched as if new.

#### Scenario: Un-ignore
- **GIVEN** the entry `mybank.com` and a page on `www.mybank.com`
- **WHEN** the user removes the entry and the fetcher runs
- **THEN** the page's details and its site's icon are fetched again

### Requirement: Managing the list
The web view SHALL have an "Ignored sites" page listing the user's entries in name order, each with the number of the user's pages it covers and a Remove action, and a form to add an entry. It SHALL be linked from the Pages sidebar and the Domains page.

#### Scenario: Add and remove from the list page
- **WHEN** the user adds `mybank.com` on the Ignored sites page
- **THEN** it is listed with its page count, and choosing Remove takes it off the list

### Requirement: Ignore shortcuts confirm first
A page's view SHALL offer to ignore the page's host (without `www.`) and, when different, its registrable domain. The Domains page SHALL offer to ignore each domain. Each shortcut SHALL first show a confirmation stating the entry and how many of the user's pages it covers, and SHALL change nothing until confirmed.

#### Scenario: From a page view
- **GIVEN** a page on `secure.mybank.com` and two other pages on `www.mybank.com`
- **WHEN** the user chooses "Ignore mybank.com" on the page's view
- **THEN** a confirmation says "Ignore mybank.com? It covers 3 of your pages." and nothing is ignored until the user confirms

#### Scenario: Cancelled
- **WHEN** the user leaves the confirmation without confirming
- **THEN** the list and the pages are unchanged

### Requirement: Ignored sites are scoped to their owner
Each user's list SHALL apply only to that user's pages, and users SHALL only see and change their own entries.

#### Scenario: Another user's list
- **GIVEN** another user ignores `mybank.com`
- **WHEN** the user's own page on `mybank.com` is created
- **THEN** it is fetched as usual, and the user's Ignored sites page does not show the other user's entry
