# web-authentication Specification

## Purpose

Resolves every web-view request to one enabled WayMark user by validating the Cloudflare Access JWT, without trusting the network path the request arrived on.

## Requirements

### Requirement: Every web request carries a valid Access JWT
Every request outside `/api/ext/*` SHALL carry a Cloudflare Access JWT, and the system SHALL validate it before serving anything. Requests without a valid JWT SHALL receive 401 and no user data.

#### Scenario: Valid JWT is accepted
- **GIVEN** a request with an Access JWT signed by a current Access key, with the configured issuer and audience, and not expired
- **AND** its email belongs to an enabled user
- **WHEN** the request reaches the server
- **THEN** it is served as that user

#### Scenario: Missing JWT
- **WHEN** a request arrives without an Access JWT (for example, sent directly to the server rather than through Cloudflare)
- **THEN** the system responds 401

#### Scenario: Tampered or wrongly signed JWT
- **WHEN** the JWT's signature does not verify against the Access keys
- **THEN** the system responds 401

#### Scenario: Wrong issuer or audience
- **WHEN** the JWT was issued for another Access team or another application
- **THEN** the system responds 401

#### Scenario: Expired JWT
- **WHEN** the JWT's expiry is in the past, beyond a small allowance for clock skew
- **THEN** the system responds 401

#### Scenario: Algorithm not allowed by the signing key
- **WHEN** the JWT header names an algorithm other than the one the matching Access key is published for (including `none` or an HMAC algorithm)
- **THEN** the system responds 401

### Requirement: Access configuration is required
A production build SHALL refuse to start unless the Access team domain and application audience are configured.

#### Scenario: Missing Access configuration
- **WHEN** a production build starts without an Access team domain or audience
- **THEN** it exits with a non-zero status and an error naming the missing setting

### Requirement: Access signing keys are cached and refreshed
The system SHALL fetch Cloudflare Access signing keys from the configured team domain, cache them, and fetch them again when a JWT names a key ID that is not cached. Refetches SHALL be rate-limited.

#### Scenario: Key rotation
- **GIVEN** the cache holds the old Access keys
- **WHEN** a valid JWT signed with a newly published key arrives
- **THEN** the system refetches the keys and accepts the request

#### Scenario: Unknown key IDs cannot force constant refetching
- **WHEN** many requests arrive naming key IDs that do not exist
- **THEN** the system refetches at most once per rate-limit interval and responds 401 to those requests

### Requirement: Fail closed when keys are unavailable
If the system has no usable Access signing key, it SHALL refuse web requests rather than accept them unverified. Requests to `/api/ext/*` SHALL be unaffected.

#### Scenario: Cloudflare unreachable with an empty cache
- **GIVEN** the Access key endpoint cannot be reached and no keys are cached
- **WHEN** a web request arrives
- **THEN** the system responds 503 and serves no user data

#### Scenario: Extension API keeps working
- **GIVEN** no Access keys are available
- **WHEN** a request with a valid device API key reaches `/api/ext/*`
- **THEN** it is served normally

### Requirement: Match the user by email
After validating the JWT, the system SHALL find the user whose email matches the JWT's email claim, ignoring case. It SHALL NOT create users.

#### Scenario: Email matches regardless of case
- **GIVEN** user `me@example.com` exists
- **WHEN** a valid JWT carries `Me@Example.COM`
- **THEN** the request is served as that user

#### Scenario: Unknown email
- **WHEN** a valid JWT carries an email that matches no user
- **THEN** the system responds 403 with a page saying the account does not exist
- **AND** no user is created

#### Scenario: Disabled user
- **WHEN** a valid JWT carries the email of a disabled user
- **THEN** the system responds 403

### Requirement: Cross-site state changes are refused
Web requests that change state SHALL be refused when the browser reports they came from another site, so a page elsewhere cannot use the user's Access session.

#### Scenario: Forged cross-site form post
- **GIVEN** a signed-in admin visits a malicious site
- **WHEN** that site submits a form to the WayMark admin page
- **THEN** the system responds 403 and changes nothing
