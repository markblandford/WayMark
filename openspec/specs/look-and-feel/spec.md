# look-and-feel Specification

## Purpose

Gives every WayMark surface (the web app, the extension's popup and options page) one consistent look that stays readable for everyone: sufficient contrast in light and dark, a visible keyboard focus, and accessible icons, all served by WayMark itself.

## Requirements

### Requirement: Readable contrast in light and dark
Every combination of text and background colour that WayMark uses SHALL meet WCAG 2.2 AA in both light and dark modes: a contrast ratio of at least 4.5:1 for normal text and 3:1 for large text. Borders, focus indicators and other parts needed to see or use a control SHALL have at least 3:1 against what is next to them. Accent colours too light for text SHALL be used only where they carry no text.

#### Scenario: Link text on a page
- **WHEN** a link is shown on the page background in light mode, and again in dark mode
- **THEN** its contrast with the background is at least 4.5:1 in both

#### Scenario: A highlighted search match
- **WHEN** a search match is highlighted with the orange mark colour
- **THEN** the highlighted text has at least 4.5:1 contrast with the highlight behind it

#### Scenario: A colour that fails
- **GIVEN** a change to the stylesheet that pairs a text colour and background below the minimum
- **WHEN** the tests run
- **THEN** the contrast test fails, naming the pair and its ratio

### Requirement: Follows the system colour scheme
The web app, the extension's popup and its options page SHALL use a light or dark colour scheme to match the operating system or browser setting, including form controls and scroll bars.

#### Scenario: Dark system setting
- **GIVEN** the system is set to dark mode
- **WHEN** the user opens Pages, the popup or the options page
- **THEN** each is shown with a dark background and light text

### Requirement: Keyboard focus is always visible
Every link, button and form field SHALL show a clearly visible focus indicator when reached with the keyboard, with at least 3:1 contrast against its surroundings.

#### Scenario: Tabbing through Pages
- **WHEN** the user moves through the Pages view with the Tab key
- **THEN** the focused element is visibly outlined at every step

### Requirement: Accessible icons
Icons SHALL take the colour of the text beside them. An icon next to a text label SHALL be hidden from assistive technology, and a control shown only as an icon SHALL have an accessible text label.

#### Scenario: The popup's options control
- **WHEN** a screen reader reaches the popup's options control, shown as a gear icon
- **THEN** it is announced as "Options"

#### Scenario: Icon beside a word
- **WHEN** a screen reader reaches a "Delete" link with a bin icon
- **THEN** it reads "Delete" once, not the icon

### Requirement: Styles and icons come from WayMark
All stylesheets, icons and fonts used by the web app and the extension SHALL be served by WayMark itself or packaged in the extension, never loaded from another site. The web app SHALL NOT need inline styles.

#### Scenario: Loading Pages
- **WHEN** the user opens Pages
- **THEN** every stylesheet and icon comes from the WayMark server, and the page's security policy allows no inline styles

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
