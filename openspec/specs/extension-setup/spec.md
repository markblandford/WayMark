# extension-setup Specification

## Purpose

Connects one browser extension install to a WayMark server with its own device key, so the extension can call the extension API, while keeping access limited to that one server.

## Requirements

### Requirement: Configure server and key
The options page SHALL let the user enter the WayMark server URL and a device key, and SHALL store both for this install only, never in browser-synced storage. The URL SHALL be `https://`, or `http://` for `localhost` or `127.0.0.1` only. The key SHALL look like a WayMark key (`wm_` followed by 43 characters).

#### Scenario: Valid settings are saved
- **WHEN** the user enters `https://waymark.example.com` and a well-formed key and saves
- **THEN** both are stored for this install and the page confirms they were saved

#### Scenario: Insecure server URL
- **WHEN** the user enters `http://waymark.example.com`
- **THEN** the page refuses to save and explains that remote servers must use https

#### Scenario: Malformed key
- **WHEN** the user enters a key that does not start with `wm_` or has the wrong length
- **THEN** the page refuses to save and says the key is not a WayMark device key

### Requirement: Access limited to the configured server
The extension SHALL ask the browser for access to the configured server's origin only, when settings are saved, and SHALL NOT request access to any other site. If the user declines, the settings SHALL NOT be saved.

#### Scenario: User grants access
- **WHEN** the user saves settings for `https://waymark.example.com` and allows the browser's access prompt
- **THEN** the settings are saved and the extension can reach that server

#### Scenario: User declines access
- **WHEN** the user declines the browser's access prompt
- **THEN** the settings are not saved and the page explains that WayMark needs access to the server to back up

### Requirement: Test the connection
The options page SHALL offer a "Test connection" action that calls the server with the saved key and shows the email of the account the key belongs to, or a specific reason it failed.

#### Scenario: Working key
- **GIVEN** saved settings with a valid key for `you@example.com`
- **WHEN** the user tests the connection
- **THEN** the page shows "Connected as you@example.com"

#### Scenario: Revoked or unknown key
- **WHEN** the server answers 401
- **THEN** the page says the key was not accepted and suggests creating a new one on the Devices page

#### Scenario: Server unreachable
- **WHEN** the server cannot be reached
- **THEN** the page says the server could not be reached and shows the URL it tried
