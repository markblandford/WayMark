# device-api-keys Specification

## Purpose

Lets each browser extension install (or other API client, such as an iOS Shortcut) authenticate to the extension API with its own revocable key, independently of Cloudflare Access.

## Requirements

### Requirement: Create a device key in the web view
A signed-in user SHALL be able to create a named device key. The full key SHALL be shown exactly once, at creation. Keys SHALL start with `wm_` and contain at least 32 random bytes.

#### Scenario: Key is shown once
- **GIVEN** a signed-in user
- **WHEN** they create a key named "Laptop Firefox"
- **THEN** the full key, starting with `wm_`, is shown once on the page
- **AND** the key list later shows the name and creation time, but never the full key

#### Scenario: Name is required
- **WHEN** a user tries to create a key with an empty name
- **THEN** the system refuses with a validation message and creates no key

### Requirement: Keys are never stored in a recoverable form
The system SHALL store only a one-way hash of each key. Neither the database nor any page or log SHALL contain a usable key after it has been shown.

#### Scenario: Database leak does not reveal keys
- **GIVEN** a user created a key
- **WHEN** the database contents are inspected
- **THEN** the key itself does not appear anywhere in it

### Requirement: Extension API authenticates every request
Every request to `/api/ext/*` SHALL present a device key as a bearer token, whether or not it also carries an Access JWT. A valid, unrevoked key belonging to an enabled user SHALL resolve the request to that user; anything else SHALL receive 401 with no detail about which check failed.

#### Scenario: Valid key
- **GIVEN** an active key belonging to an enabled user
- **WHEN** a request to `/api/ext/me` presents it
- **THEN** the system responds 200 with that user's ID and email

#### Scenario: Missing, malformed or unknown key
- **WHEN** a request to `/api/ext/*` has no key, a key without the `wm_` prefix, or a key that was never issued
- **THEN** the system responds 401

#### Scenario: Access JWT alone is not enough
- **WHEN** a request to `/api/ext/*` carries a valid Access JWT but no device key
- **THEN** the system responds 401

#### Scenario: Key of a disabled user
- **GIVEN** a key whose owner has been disabled
- **WHEN** it is presented
- **THEN** the system responds 401

### Requirement: Last-used time is recorded
The system SHALL record when each key was last used successfully, at least to the nearest minute, and show it in the key list.

#### Scenario: Use updates last-used
- **GIVEN** a key that has never been used
- **WHEN** it authenticates a request
- **THEN** the key list shows a last-used time for it

### Requirement: Revoke a key
A user SHALL be able to revoke any of their own keys. Revocation SHALL take effect on the next request, and other keys SHALL keep working.

#### Scenario: Revoked key stops working immediately
- **GIVEN** a user has keys "Laptop Chrome" and "Laptop Firefox"
- **WHEN** they revoke "Laptop Firefox"
- **THEN** the next request with that key receives 401
- **AND** requests with "Laptop Chrome" still succeed

### Requirement: Keys are scoped to their owner
Users SHALL only see and revoke their own keys.

#### Scenario: Another user's key cannot be revoked
- **GIVEN** user A and user B each have a key
- **WHEN** user A submits a revoke request naming user B's key
- **THEN** the system responds 404 and user B's key keeps working

#### Scenario: Key list shows only own keys
- **WHEN** user A views their key list
- **THEN** none of user B's keys appear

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
