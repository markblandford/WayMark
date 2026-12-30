# Spec Delta

## MODIFIED Requirements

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
