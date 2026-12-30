# tree-inbox Specification

## Purpose

Lets a user save a bookmark to a fixed "WayMark Inbox" folder from anywhere (the extension API or the web view), as a new version of their tree that their browsers then pick up.

## Requirements

### Requirement: Save to the Inbox through the API
A device SHALL be able to save a URL, with an optional title, to its owner's Inbox. The save SHALL create a new current version equal to the current tree plus the new bookmark at the top of the Inbox, and the response SHALL give the new version number.

#### Scenario: Save from a phone shortcut
- **GIVEN** the current version is 7
- **WHEN** a device saves `https://go.dev/blog` titled "Go blog" to the Inbox
- **THEN** version 8 is created with "Go blog" as the first item of the Inbox, and the response says it was added as version 8

#### Scenario: A browser picks it up
- **GIVEN** a browser that last synced version 7 and has no local changes
- **WHEN** a bookmark is saved to the Inbox as version 8 and the browser checks
- **THEN** the bookmark appears in the browser's WayMark Inbox folder

### Requirement: Save to the Inbox from the web view
A signed-in user SHALL be able to save a bookmark to their Inbox on an "Add bookmark" page, which SHALL accept `url` and `title` in its address to pre-fill the form.

#### Scenario: Save through the form
- **WHEN** the user enters a URL and title on Add bookmark and saves
- **THEN** a new version is created with the bookmark at the top of the Inbox, and the page confirms it

#### Scenario: Pre-filled form
- **WHEN** the user opens `/add?url=https://example.com/&title=Example`
- **THEN** the form shows that URL and title, and nothing is saved until the user submits

### Requirement: Find or create the Inbox folder
The Inbox SHALL be the first folder titled exactly "WayMark Inbox" found directly in the roots, checked in the order toolbar, menu, other, mobile. If there is none, the save SHALL create it as the first item of the toolbar.

#### Scenario: First save creates the folder
- **GIVEN** a tree without a WayMark Inbox folder
- **WHEN** a bookmark is saved to the Inbox
- **THEN** a "WayMark Inbox" folder is created at the start of the toolbar, containing the bookmark

#### Scenario: Inbox moved by the user
- **GIVEN** the user moved the WayMark Inbox folder into Other bookmarks
- **WHEN** a bookmark is saved to the Inbox
- **THEN** it is added to that folder, and no new folder is created in the toolbar

#### Scenario: A nested folder with the same name is not the Inbox
- **GIVEN** a folder "WayMark Inbox" exists only inside another folder
- **WHEN** a bookmark is saved to the Inbox
- **THEN** a new Inbox folder is created at the start of the toolbar

### Requirement: Nothing is added twice to the Inbox
When the URL is already anywhere in the Inbox, the save SHALL NOT create a version, and the response SHALL say it is already in the Inbox.

#### Scenario: Saved twice
- **GIVEN** the Inbox already contains `https://go.dev/blog`
- **WHEN** the same URL is saved again
- **THEN** no version is created and the response says it is already in your Inbox

### Requirement: Say where a URL already is
When the URL already exists elsewhere in the tree, the save SHALL still add it to the Inbox, and the response SHALL list the folder paths where it already appears.

#### Scenario: Already bookmarked elsewhere
- **GIVEN** `https://go.dev/` is bookmarked in Toolbar › Work
- **WHEN** it is saved to the Inbox
- **THEN** it is added, and the response says it is also in "Toolbar › Work"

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

### Requirement: Inbox saves cannot race other writes
An Inbox save SHALL read the current version and write the next one in a single transaction, like pushes and restores. A device whose base predates the save SHALL get the usual stale answer on its next push.

#### Scenario: Device pushes after an Inbox save
- **GIVEN** a device last synced version 7, and a bookmark was saved to the Inbox as version 8
- **WHEN** that device pushes with base 7
- **THEN** it gets 409 with current version 8, and the Inbox bookmark is not lost
