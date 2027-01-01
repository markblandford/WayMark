## MODIFIED Requirements

### Requirement: WayMark's mark
The extension's toolbar icon and the web app's tab icon SHALL show WayMark's own mark, a cyan bookmark ribbon carrying a sync loop, recognisable at 16 pixels. At 16 and 32 pixels it SHALL be drawn simplified, with a single loop arrow; from 48 pixels up it SHALL show the full two-arrow loop. The arrows SHALL be at least 3:1 against the ribbon.

#### Scenario: Toolbar icon
- **WHEN** the extension is installed
- **THEN** its toolbar icon is the small WayMark mark at 16 and 32 pixels

#### Scenario: Larger icons
- **WHEN** the browser's extensions page or an Android home screen shows WayMark's icon
- **THEN** it is the full mark, with both arrows of the sync loop

#### Scenario: A colour outside the mark's palette
- **GIVEN** a change to either drawing of the mark that uses a colour other than the mark's checked colours
- **WHEN** the tests run
- **THEN** the contrast test fails, naming the drawing and the colour
