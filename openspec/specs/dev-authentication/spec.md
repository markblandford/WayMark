# dev-authentication Specification

## Purpose

Lets developers run WayMark locally without Cloudflare Access, while making it impossible for that shortcut to exist or be switched on in a production deployment.

## Requirements

### Requirement: Fixed test user in development builds
A development build SHALL resolve every web request to a fixed, enabled admin test user, without an Access JWT. The extension API SHALL still require device keys.

#### Scenario: Local web request in a dev build
- **GIVEN** a development build listening on a loopback address with no Access configuration
- **WHEN** a browser requests a web page without an Access JWT
- **THEN** the page is served as the test user

#### Scenario: Extension API still needs a key in a dev build
- **GIVEN** a development build
- **WHEN** a request to `/api/ext/me` has no device key
- **THEN** the system responds 401

### Requirement: Production builds contain no test user
A production build SHALL NOT contain the test-user behaviour at all. No setting, flag or environment variable SHALL be able to enable it.

#### Scenario: Production build on loopback still requires Access
- **GIVEN** a production build listening on a loopback address with Access configured
- **WHEN** a web request arrives without an Access JWT
- **THEN** the system responds 401 and does not serve it as the test user or any other user

### Requirement: Development builds refuse production-like settings
A development build SHALL refuse to start if it is configured to listen on a non-loopback address or if Access configuration is present.

#### Scenario: Dev build on a public address
- **WHEN** a development build is started listening on `0.0.0.0`
- **THEN** it exits with a non-zero status and an error explaining that dev builds may only listen on loopback

#### Scenario: Dev build with Access configured
- **WHEN** a development build is started with an Access team domain or audience set
- **THEN** it exits with a non-zero status and an error explaining that dev builds cannot use Access configuration
