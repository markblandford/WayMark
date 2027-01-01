## ADDED Requirements

### Requirement: WayMark's pages can ask for a sync
The extension SHALL let pages of the configured WayMark server, and no other site, know that it is present and ask it to sync now. A request from a web page SHALL run the same sync as Sync now in the popup, and SHALL answer with the resulting status. The extension SHALL refuse every other kind of request from a web page.

#### Scenario: A sync requested by History
- **GIVEN** the extension is set up for `https://waymark.example.com`
- **WHEN** a page on that server asks it to sync
- **THEN** it syncs as Sync now would, and answers with the status

#### Scenario: Another site
- **WHEN** a page on any other site tries to detect the extension or ask it to sync
- **THEN** it finds nothing, and nothing syncs

#### Scenario: Anything but a sync
- **WHEN** a WayMark page's script sends the extension any request other than a sync (for example, to change its settings)
- **THEN** the extension refuses it and changes nothing

#### Scenario: The server address changes
- **GIVEN** the extension was set up for one WayMark server
- **WHEN** the user saves a different server address in the options
- **THEN** only the new server's pages can detect the extension and ask it to sync
