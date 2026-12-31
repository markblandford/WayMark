## ADDED Requirements

### Requirement: Choose a key's access when creating it
When creating a device key, the user SHALL choose its access: Full, for a browser extension, or Inbox only, for a phone Shortcut. Full SHALL be the default. Keys created before this choice existed SHALL be Full. A key's access SHALL NOT change after creation, and the key list SHALL show each key's access.

#### Scenario: Create an Inbox-only key
- **WHEN** a user creates a key named "iPhone Shortcut" with Inbox only
- **THEN** the key is shown once, the list shows "iPhone Shortcut" with access "Inbox only", and the page explains it is for the Save to WayMark Shortcut

#### Scenario: Existing keys keep full access
- **GIVEN** a key created before key access existed
- **WHEN** the user opens Devices
- **THEN** that key is listed with access "Full" and keeps working for syncing

#### Scenario: An unknown access level
- **WHEN** a create request asks for an access level other than Full or Inbox only
- **THEN** the system refuses with a validation message and creates no key

### Requirement: Inbox-only keys can only save to the Inbox
An Inbox-only key SHALL be accepted only for saving to the Inbox (`POST /api/ext/inbox`). Every other extension API request made with it SHALL be refused with 403 and the message "This key can only save to the Inbox", without reading or changing anything. This SHALL hold for any route added later unless it is explicitly allowed.

#### Scenario: Save from a Shortcut
- **GIVEN** an Inbox-only key
- **WHEN** it saves `https://go.dev/blog` to the Inbox
- **THEN** the bookmark is added as a new version, as with any key

#### Scenario: Read the bookmarks with an Inbox-only key
- **GIVEN** an Inbox-only key
- **WHEN** it requests the bookmark tree, pushes a tree, searches, saves a snapshot, or reads or changes a page
- **THEN** each request is refused with 403 "This key can only save to the Inbox", and nothing is read or changed

#### Scenario: A revoked Inbox-only key
- **GIVEN** an Inbox-only key that has been revoked
- **WHEN** it saves to the Inbox
- **THEN** it is refused with 401, like any revoked key
