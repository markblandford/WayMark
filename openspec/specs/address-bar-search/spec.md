# address-bar-search Specification

## Purpose

Lets the user find and open their WayMark pages from the browser's address bar, using the `wm` keyword in the extension, without opening WayMark first.

## Requirements

### Requirement: The wm keyword
The extension SHALL register the address-bar keyword `wm` in Chromium and Firefox without requesting any new host or API permission. In Firefox its data-collection declaration SHALL include search terms, as typed searches are sent to the WayMark server. Text typed after the keyword SHALL be searched with the same syntax and results as WayMark's search box.

#### Scenario: Keyword available after install
- **GIVEN** the extension is installed and set up
- **WHEN** the user types `wm` and a space in the address bar
- **THEN** the browser switches to WayMark search mode

#### Scenario: No new site or API access
- **WHEN** the built manifests are inspected
- **THEN** their permissions and host permissions are unchanged, and the Firefox manifest's required data collection lists bookmarks and search terms

### Requirement: Suggestions while typing
While the user types after the keyword, the extension SHALL show up to 6 of the user's matching WayMark pages, most relevant first, each showing its title and address. In Chromium the words matching the search SHALL be highlighted; any page text SHALL be shown as text, never interpreted as markup.

#### Scenario: Matching pages suggested
- **GIVEN** the user has a page titled "Kubernetes networking" at `https://k8s.example/net`
- **WHEN** the user types `wm kube net`
- **THEN** a suggestion shows "Kubernetes networking" and `k8s.example/net`

#### Scenario: Markup in titles stays text
- **GIVEN** a page titled `<b>Tips & tricks</b>`
- **WHEN** it is suggested
- **THEN** the suggestion shows the angle brackets and ampersand as typed, and the suggestion list still works

### Requirement: Choosing a suggestion opens the site
Choosing a suggested page SHALL open its address, honouring the browser's choice of current tab, new foreground tab or new background tab.

#### Scenario: Open in the current tab
- **WHEN** the user chooses the "Kubernetes networking" suggestion with Enter
- **THEN** the current tab opens `https://k8s.example/net`

#### Scenario: Open in a new tab
- **WHEN** the user chooses the suggestion with the browser's new-tab modifier (for example Alt+Enter)
- **THEN** `https://k8s.example/net` opens in a new tab

### Requirement: Enter searches in WayMark
Pressing Enter on the typed text, without choosing a suggestion, SHALL open WayMark's Pages list with that search applied, using the same tab choice. With no text after the keyword it SHALL open the Pages list unfiltered.

#### Scenario: Enter on typed text
- **WHEN** the user types `wm kube net` and presses Enter without choosing a suggestion
- **THEN** WayMark's Pages list opens with the search `kube net`

#### Scenario: Typed text that looks like an address
- **GIVEN** `https://k8s.example/net` was not among the suggestions
- **WHEN** the user types `wm https://k8s.example/net` and presses Enter
- **THEN** WayMark's Pages list opens searching for that text, and the address itself is not opened

### Requirement: Explain when WayMark cannot answer
When suggestions cannot be shown, the first line SHALL say why, and Enter SHALL do what that line says. When the extension is not set up, or the server rejects the device key, Enter SHALL open the extension's options. When the server cannot be reached, answers with an error, or does not answer within 2 seconds, Enter SHALL open WayMark's search for the typed text. When nothing matches, the line SHALL say so, and Enter SHALL open WayMark's search.

#### Scenario: Not set up
- **GIVEN** the extension has no server or key saved
- **WHEN** the user types `wm kube`
- **THEN** the first line says WayMark is not set up, and Enter opens the extension's options

#### Scenario: Key not accepted
- **GIVEN** the saved device key was revoked
- **WHEN** the user types `wm kube`
- **THEN** the first line says the device key was not accepted, and Enter opens the extension's options

#### Scenario: Server unreachable or slow
- **GIVEN** the server does not answer within 2 seconds
- **WHEN** the user types `wm kube`
- **THEN** no page suggestions are shown, the first line says WayMark could not be reached, and Enter opens WayMark's search for `kube`

#### Scenario: Nothing matches
- **WHEN** the user types `wm zzzz` and no page matches
- **THEN** the first line says no pages match, and Enter opens WayMark's search for `zzzz`

### Requirement: Never slows the browser or affects sync
Address-bar search SHALL NOT block typing: it SHALL request suggestions only after typing pauses for about 150 milliseconds, SHALL give up on a request after 2 seconds, and SHALL never show suggestions for text the user has already changed. It SHALL NOT change the sync status, the toolbar badge or any stored sync state, whatever the server answers.

#### Scenario: Fast typing
- **WHEN** the user types `wm kubernetes` quickly, one character after another
- **THEN** at most one request is made after typing pauses, not one per character

#### Scenario: Late answer
- **GIVEN** a request for `kube` is still running
- **WHEN** the user changes the text to `kube net` and the `kube` answer arrives afterwards
- **THEN** the `kube` results are never shown

#### Scenario: Rejected key leaves sync alone
- **GIVEN** sync status "Up to date" with no badge
- **WHEN** an address-bar search gets a 401 from the server
- **THEN** the sync status and badge are unchanged
