## ADDED Requirements

### Requirement: A browser's rewriting of an address is the same address
When a browser stores a bookmark's address in another spelling than WayMark's (a different case in the host, a trailing slash on a bare domain, a default port, percent-encoding, a punycode host, or `chrome://` for `about:`), the extension SHALL treat it as the same address: applying SHALL succeed, SHALL NOT update the bookmark again at later syncs, and SHALL NOT count it as a change of this browser's.

#### Scenario: First sync in Chromium of bookmarks from Firefox
- **GIVEN** WayMark's bookmarks, pushed from Firefox, include `https://Example.com` and `https://example.com/a b`
- **WHEN** a Chromium browser uses WayMark's bookmarks
- **THEN** the sync completes, and the browser's bookmarks hold Chromium's spellings of those addresses

#### Scenario: Nothing changes at the next check
- **GIVEN** that Chromium browser synced those bookmarks
- **WHEN** the next check runs with no changes anywhere
- **THEN** no bookmark is updated and nothing is pushed

### Requirement: WayMark keeps its own spelling of an address
When this browser's bookmarks are sent to WayMark, an address that is only the browser's rewrite of the address WayMark sent SHALL be sent in WayMark's original spelling. An address the user changed SHALL be sent as the browser has it.

#### Scenario: A change in Chromium after syncing Firefox bookmarks
- **GIVEN** a Chromium browser synced bookmarks including `about:config` and `https://Example.com` from Firefox
- **WHEN** the user adds a bookmark in that browser and it is pushed
- **THEN** WayMark's new version has the new bookmark, and still has `about:config` and `https://Example.com` as Firefox saved them

### Requirement: A failed apply names the bookmark
When the browser's bookmarks still differ from WayMark's after applying, allowing for rewritten addresses, the extension SHALL say which bookmark differs and where, and SHALL try again at the next check.

#### Scenario: A bookmark changed while applying
- **GIVEN** WayMark is applying bookmarks, and another extension renames "Go blog" in Toolbar › Work meanwhile
- **WHEN** the check after applying runs
- **THEN** the status says the sync didn't complete, naming "Go blog" in Toolbar › Work, and the next check tries again
