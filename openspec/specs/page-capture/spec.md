# page-capture Specification

## Purpose

Lets the browser extension record what a page looked like and what it said (a small screenshot and the page's main text), so pages are recognisable in WayMark and searchable by their content.

## Requirements

### Requirement: What a capture holds
A capture SHALL hold the visible part of the page as an image 500 pixels wide and a thumbnail 160 pixels wide, both made in the browser from one screenshot, the page's main text as plain text of at most 200 KB, the tab's title, a short excerpt, whether it was taken by a click or automatically, and when. A page SHALL have at most one capture; a new capture SHALL replace the previous one.

#### Scenario: Article captured
- **GIVEN** a bookmarked article page open in the browser
- **WHEN** it is captured
- **THEN** WayMark stores a 500-pixel image and a 160-pixel thumbnail of the visible part, the article's main text without menus or footers, the tab title and an excerpt

#### Scenario: Recapture replaces
- **GIVEN** a page with a capture
- **WHEN** it is captured again
- **THEN** only the new capture is kept

#### Scenario: No main content
- **WHEN** a page with no recognisable article text is captured
- **THEN** the images and title are stored and the text is empty

### Requirement: Capture from the popup
On an `http(s)` page, the popup SHALL offer "Save page" when the address is not bookmarked in the browser, which saves it to the WayMark Inbox, captures it as a click capture and starts a sync, and "Update page" when it is bookmarked, which captures it as a click capture. The popup SHALL link to the page in WayMark once it exists. Click captures SHALL work on ignored sites. Capturing SHALL need no permission prompt.

#### Scenario: Save an unbookmarked page
- **GIVEN** an article that is not bookmarked
- **WHEN** the user opens the popup and chooses "Save page"
- **THEN** the address is saved to the WayMark Inbox with the tab's title, the page has a click capture, and the browser soon shows the bookmark in the WayMark Inbox folder

#### Scenario: Update a bookmarked page
- **GIVEN** a bookmarked page with an automatic capture from last month
- **WHEN** the user chooses "Update page"
- **THEN** the page has a new click capture and the old one is gone

#### Scenario: Bookmark not synced yet
- **GIVEN** a page the user bookmarked in the browser seconds ago, before the change was sent to WayMark
- **WHEN** the user chooses "Update page"
- **THEN** the extension sends its bookmark changes first and then captures the page, without an error

#### Scenario: Not a web page
- **WHEN** the user opens the popup on a browser settings page or a local file
- **THEN** no capture action is offered

#### Scenario: Server unreachable
- **WHEN** the user chooses "Save page" and the server cannot be reached
- **THEN** the popup says the page was not saved, and nothing is half-saved: no capture is stored without its bookmark

### Requirement: Automatic capture is opt-in
The options page SHALL offer "Capture bookmarked pages automatically", off by default. Turning it on SHALL request access to all `http` and `https` sites, and SHALL stay off if the user declines. Turning it off SHALL give that access back while keeping access to the WayMark server.

#### Scenario: Turned on
- **WHEN** the user turns the switch on and allows the browser's prompt
- **THEN** automatic capture is on

#### Scenario: Prompt declined
- **WHEN** the user turns the switch on and declines the prompt
- **THEN** the switch stays off and the page says why

#### Scenario: Turned off
- **WHEN** the user turns the switch off
- **THEN** the extension no longer has access to all sites, and syncing with the WayMark server still works

### Requirement: When automatic capture happens
With automatic capture on, when a tab finishes loading an `http(s)` page whose address is bookmarked in the browser, and the tab is the visible tab of a focused, non-private window, the extension SHALL ask the server whether the page needs a capture and SHALL capture it automatically if so. It SHALL NOT send the server any address that is not bookmarked in the browser.

#### Scenario: First visit to a bookmarked page
- **GIVEN** automatic capture is on and a bookmarked page has no capture
- **WHEN** the user opens it
- **THEN** it gets an automatic capture

#### Scenario: Already captured
- **GIVEN** a bookmarked page with a capture
- **WHEN** the user opens it again
- **THEN** no new capture is taken

#### Scenario: Not bookmarked or private
- **WHEN** the user opens a page that is not bookmarked, or a bookmarked page in a private window
- **THEN** nothing is captured and the server is not asked about it

### Requirement: The server decides which pages need a capture
Asked whether an address needs an automatic capture, the server SHALL answer yes only when the key's owner has a page for it that has no capture and whose site is not on their ignore list, and otherwise SHALL say why: no such page, already captured, or ignored. The extension SHALL ask again on a later visit when the answer was that no such page exists.

#### Scenario: Ignored site
- **GIVEN** the user ignores `mybank.com` and has bookmarked a page on it
- **WHEN** the user opens that page with automatic capture on
- **THEN** the server answers no and nothing is captured

#### Scenario: Unknown address
- **WHEN** the extension asks about an address the user has no page for
- **THEN** the server answers no, because there is no such page

#### Scenario: Visited before the bookmark synced
- **GIVEN** automatic capture is on and the user bookmarked a page seconds ago
- **WHEN** the user opens it before the bookmark reaches WayMark, and again after it has
- **THEN** nothing is captured on the first visit and the page is captured on the second

### Requirement: Capture upload rules
The server SHALL accept a capture only from a valid device key, only for an existing page of the key's owner, only with WebP or JPEG images (detected from their bytes) of at most 200 KB for the image and 50 KB for the thumbnail, and text of at most 200 KB. An automatic capture SHALL be refused, changing nothing, when the page already has a capture or its site is ignored.

#### Scenario: Image that is not an image
- **WHEN** a capture's image is an SVG or HTML file
- **THEN** the server refuses it with 400 and stores nothing

#### Scenario: Page not bookmarked
- **WHEN** a capture is sent for an address the user has no page for
- **THEN** the server refuses it with 404

#### Scenario: Automatic capture races a click capture
- **GIVEN** a page that just got a click capture
- **WHEN** an automatic capture for it arrives
- **THEN** the server refuses it and keeps the click capture

### Requirement: Captured details come first
A captured title and excerpt SHALL be used in place of the server-fetched title and description wherever those are shown, including as the page's display title when its bookmark title is empty or its address. The favicon SHALL remain the one fetched by the server.

#### Scenario: Captured title replaces a login page's title
- **GIVEN** a page whose fetched title is "Sign in" and whose bookmark title is its address
- **WHEN** the user captures it while logged in, with the tab title "Quarterly report"
- **THEN** the page is listed as "Quarterly report"

### Requirement: Showing captures
The Pages list and search results SHALL show each captured page's thumbnail beside its title, and the page view SHALL show the 500-pixel image with the capture's date and "Saved by you" for a click capture or "Captured automatically" otherwise. Capture images SHALL be served by WayMark only to their owner.

#### Scenario: Thumbnail in the list
- **GIVEN** a page with a capture
- **WHEN** the user opens Pages
- **THEN** its thumbnail is shown beside its title

#### Scenario: Another user's image
- **WHEN** a user requests the capture image of another user's page
- **THEN** the response is 404
