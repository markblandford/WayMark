# user-accounts Specification

## Purpose

Defines who can use WayMark: user records, how the first admin is created, how admins manage other users, and how an operator recovers access without the web view.

## Requirements

### Requirement: User records
The system SHALL store each user with a stable internal ID, a unique email address, an admin flag and an enabled state. Emails SHALL be compared case-insensitively and stored in lowercase.

#### Scenario: Email uniqueness ignores case
- **GIVEN** a user with email `me@example.com` exists
- **WHEN** an admin tries to add `Me@Example.com`
- **THEN** the system refuses with a message that the user already exists
- **AND** no second user is created

### Requirement: Bootstrap admin at startup
When `WAYMARK_ADMIN_EMAIL` is set, the system SHALL ensure at startup that a user with that email exists, is enabled and is an admin. It SHALL never remove admin rights or disable any other user as part of this step.

#### Scenario: First start creates the admin
- **GIVEN** an empty database and `WAYMARK_ADMIN_EMAIL=me@example.com`
- **WHEN** the server starts
- **THEN** an enabled admin user `me@example.com` exists

#### Scenario: Restart is idempotent
- **GIVEN** the bootstrap admin already exists
- **WHEN** the server restarts with the same setting
- **THEN** no user is added, removed or changed

#### Scenario: Changing the setting adds an admin without demoting
- **GIVEN** `me@example.com` is an admin
- **WHEN** the server restarts with `WAYMARK_ADMIN_EMAIL=other@example.com`
- **THEN** both users are admins

#### Scenario: Bootstrap re-enables a disabled admin email
- **GIVEN** user `me@example.com` exists but is disabled and not an admin
- **WHEN** the server starts with `WAYMARK_ADMIN_EMAIL=me@example.com`
- **THEN** that user is enabled and an admin

#### Scenario: No bootstrap and no admin
- **GIVEN** `WAYMARK_ADMIN_EMAIL` is unset and no enabled admin exists
- **WHEN** the server starts
- **THEN** it refuses to start and reports that an admin is required

### Requirement: Admins add users
An admin SHALL be able to add a user by email from the admin page. New users SHALL be enabled and not admins.

#### Scenario: Admin adds a user
- **GIVEN** an authenticated admin
- **WHEN** they add `friend@example.com`
- **THEN** an enabled, non-admin user with that email exists
- **AND** the page reminds the admin that the email must also be allowed by the Cloudflare Access policy

#### Scenario: Invalid email is rejected
- **WHEN** an admin submits `not-an-email`
- **THEN** the system refuses with a validation message and creates no user

### Requirement: Admin page is admin-only
Admin pages and actions SHALL be available only to enabled admins.

#### Scenario: Non-admin is refused
- **GIVEN** an authenticated, enabled, non-admin user
- **WHEN** they request the admin page or submit an admin action
- **THEN** the system responds 403 and changes nothing

### Requirement: Disable and re-enable users
An admin SHALL be able to disable and re-enable a user. Disabling SHALL revoke all of that user's device API keys and SHALL NOT delete any of their other data. Re-enabling SHALL NOT restore revoked keys.

#### Scenario: Disabling revokes keys and keeps data
- **GIVEN** user `friend@example.com` has two active device keys
- **WHEN** an admin disables that user
- **THEN** the user is disabled, both keys are revoked, and the user record still exists

#### Scenario: Re-enabled user's old keys stay revoked
- **GIVEN** a disabled user whose keys were revoked when they were disabled
- **WHEN** an admin re-enables them
- **THEN** the user can sign in to the web view, and requests with the old keys are still refused

### Requirement: Grant and remove admin
An admin SHALL be able to grant admin rights to an enabled user and remove admin rights from a user.

#### Scenario: Admin grants admin
- **WHEN** an admin grants admin rights to `friend@example.com`
- **THEN** that user can use the admin page

### Requirement: Last enabled admin is protected
The system SHALL refuse any action that would leave no enabled admin, whether it comes from the admin page or the recovery CLI.

#### Scenario: Last admin cannot be demoted
- **GIVEN** `me@example.com` is the only enabled admin
- **WHEN** anyone tries to remove their admin rights
- **THEN** the system refuses and explains that at least one enabled admin is required

#### Scenario: Last admin cannot be disabled
- **GIVEN** `me@example.com` is the only enabled admin
- **WHEN** anyone tries to disable them
- **THEN** the system refuses and the user stays enabled

### Requirement: Recovery CLI
The binary SHALL provide subcommands that work directly on the database file, without the server or Cloudflare Access, to list users, add a user, enable a user and grant admin. The CLI SHALL enforce the same validation and last-admin rules as the admin page.

#### Scenario: Operator recovers admin access
- **GIVEN** the only admin's email changed and they can no longer sign in
- **WHEN** the operator runs the CLI to add their new email and grant it admin
- **THEN** that user can sign in and use the admin page

#### Scenario: CLI rejects invalid input
- **WHEN** the operator runs the add-user subcommand with `not-an-email`
- **THEN** the command exits non-zero with a validation message and creates no user
