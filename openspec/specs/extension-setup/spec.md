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
The options page SHALL test the connection by itself right after the settings are saved, and SHALL also offer a "Test connection" action. A test calls the server with the saved key and shows the email of the account the key belongs to, or a specific reason it failed.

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

#### Scenario: Tested after saving
- **WHEN** the user saves a valid server address and key and allows access
- **THEN** the page shows "Connected as …" without the user choosing "Test connection"

### Requirement: Guided setup steps
Until setup is complete, the options page SHALL show numbered steps in order: the server address; creating a device key on the server's Devices page, linked from the step; entering and saving the key; turning off the browser's own bookmark sync; and the first sync. A step SHALL become available only when the steps before it are done, except the browser-sync step, which SHALL NOT block the first sync. Each completed step SHALL show that it is done.

#### Scenario: Fresh install
- **GIVEN** the extension has no settings
- **WHEN** the user opens the options page
- **THEN** step 1 (server address) is available, and steps 2 to 5 are shown but not yet available

#### Scenario: Link to create a key
- **GIVEN** the user entered `https://waymark.example.com` in step 1
- **WHEN** the user follows the link in step 2
- **THEN** the server's Devices page opens in a new tab, with the browser's name suggested for the key

#### Scenario: Browser sync step doesn't block
- **GIVEN** the key is saved and connected, and the browser-sync step isn't marked done
- **THEN** the first-sync step is available

### Requirement: Setup folds away once complete
When the first sync has succeeded, the options page SHALL show "Set up" with the server address and the account's email, followed by the settings, instead of the steps. Saving a different server address SHALL show the steps again from entering the key, as a different server needs its own key and first sync.

#### Scenario: Completed setup
- **GIVEN** this browser has synced with `https://waymark.example.com` as `you@example.com`
- **WHEN** the user opens the options page
- **THEN** it starts with "Set up" and "Connected to https://waymark.example.com as you@example.com", not the steps

#### Scenario: Different server
- **GIVEN** a completed setup
- **WHEN** the user saves a different server address
- **THEN** the steps are shown again, from entering a key for the new server

### Requirement: Options open on install
When the extension is first installed, it SHALL open its options page so the user can start setup. It SHALL NOT open the page on updates or browser restarts.

#### Scenario: Installed
- **WHEN** the extension is installed
- **THEN** its options page opens in a new tab

#### Scenario: Updated
- **WHEN** an installed extension is updated to a new version
- **THEN** no page opens

### Requirement: Explain an Inbox-only key
When the extension is given an Inbox-only key, testing the connection SHALL fail with a message saying the key can only save to the Inbox (it is for a phone Shortcut) and that this browser needs a Full key from the Devices page. Syncing with such a key SHALL stop as it does for a key that isn't accepted.

#### Scenario: Paste a Shortcut's key into the extension
- **GIVEN** an Inbox-only key saved in the extension's options
- **WHEN** the user tests the connection
- **THEN** the options say "This key can only save to the Inbox (for a phone Shortcut). Create a Full key on the Devices page for this browser." and the setup step isn't marked done

#### Scenario: Sync with an Inbox-only key
- **GIVEN** an Inbox-only key saved in the extension
- **WHEN** the extension tries to sync
- **THEN** it changes no bookmarks and shows that the key wasn't accepted
