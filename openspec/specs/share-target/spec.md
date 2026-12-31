# share-target Specification

## Purpose

Lets a user install WayMark as an app on an Android phone and share any page to it from another app's share sheet, landing on a filled-in Add bookmark form that works at phone size.

## Requirements

### Requirement: Installable as an app
WayMark SHALL publish a web app manifest naming the app WayMark, with a standalone display, `/pages` as its start address, and its mark as icons at 192 and 512 px, including one Android can crop to its icon shape. The manifest SHALL only be served to a signed-in user, like every other web page.

#### Scenario: Install from Chrome's menu
- **GIVEN** a signed-in user on WayMark in Chrome on Android
- **WHEN** they choose Install app (or Add to Home screen) from Chrome's menu
- **THEN** WayMark is installed with its name and mark, and opening it shows Pages without the browser's address bar

#### Scenario: The manifest is behind sign-in
- **GIVEN** a request without a valid Access session
- **WHEN** it asks for the manifest
- **THEN** it is refused, as for any other web page

### Requirement: Appears in the share sheet
The manifest SHALL declare a share target that opens Add bookmark with the shared title, text and address, so an installed WayMark is offered when the user shares from another app.

#### Scenario: Share a link from another app
- **GIVEN** WayMark is installed on the phone
- **WHEN** the user shares a page from another app and picks WayMark
- **THEN** WayMark opens on Add bookmark with that page's address and title filled in

### Requirement: Find the address in shared text
When Add bookmark is opened with no address but with shared text, it SHALL fill in the first web address (`http` or `https`) in that text. When no title was shared, it SHALL use the rest of the text, with the address removed and spaces tidied, as the title. Opening the form SHALL NOT save anything.

#### Scenario: Address only in the text
- **WHEN** Add bookmark opens with text "Great read https://go.dev/blog/loopvar" and no address or title
- **THEN** the address field shows `https://go.dev/blog/loopvar` and the title shows "Great read", and nothing is saved

#### Scenario: Address and title shared separately
- **WHEN** Add bookmark opens with address `https://go.dev/`, title "Go" and text "Check this out"
- **THEN** the form shows `https://go.dev/` and "Go"

#### Scenario: No address anywhere
- **WHEN** Add bookmark opens with only the text "remember to buy milk"
- **THEN** the address field is empty and the title shows "remember to buy milk", so the user can paste an address or go back

### Requirement: Save a share with one tap
A shared page SHALL be saved only when the user taps Save to Inbox, with the same results as any Inbox save: a new version, "already in your Inbox", or "also bookmarked in".

#### Scenario: Save, then see it in a browser
- **GIVEN** the user shared a page to WayMark
- **WHEN** they tap Save to Inbox
- **THEN** the page confirms it was saved, and their browsers show it in the WayMark Inbox folder after their next sync

#### Scenario: Shared twice
- **GIVEN** the shared page is already in the Inbox
- **WHEN** the user taps Save to Inbox
- **THEN** the page says it is already in the Inbox, and no version is created

### Requirement: Works at phone size
The Add bookmark form, its confirmation and the navigation above them SHALL be usable at 360 px wide: no sideways scrolling, fields the full width of the screen, and controls at least 44 px tall to tap.

#### Scenario: Open a share on a phone
- **WHEN** Add bookmark opens from a share on a 360 px wide screen
- **THEN** the page doesn't scroll sideways, the address and title fields span the width, and Save to Inbox is at least 44 px tall
