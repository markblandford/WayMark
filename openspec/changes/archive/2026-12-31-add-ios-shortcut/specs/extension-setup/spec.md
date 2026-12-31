## ADDED Requirements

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
