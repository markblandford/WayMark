# extension-distribution Specification

## Purpose

TBD - created by archiving change extension-releases. Update Purpose after archive.

## Requirements

### Requirement: Signed Firefox add-on from a release
Each extension release SHALL provide a Firefox add-on signed by Mozilla for self-distribution (not listed publicly), with the ID `waymark@blandford.dev`, that release Firefox installs permanently by opening its file.

#### Scenario: Install on a new machine
- **GIVEN** a published release `ext-v0.2.0`
- **WHEN** the user opens its `waymark-firefox-0.2.0.xpi` link in Firefox and confirms
- **THEN** WayMark is installed, and it is still installed after Firefox restarts

### Requirement: Firefox updates itself
The Firefox add-on SHALL name an update address that always serves the latest release's `updates.json`, which lists that release's version and download address, so Firefox installs newer releases on its own.

#### Scenario: A new release
- **GIVEN** a machine with 0.2.0 installed from a release
- **WHEN** release `ext-v0.3.0` is published and Firefox next checks for add-on updates
- **THEN** Firefox installs 0.3.0, keeping WayMark's settings

### Requirement: Releases are built from a matching tag
A release SHALL be built and published only from a pushed tag `ext-vX.Y.Z` whose version equals the extension's manifest version, and only after its typecheck, tests, build and Firefox lint pass. A release SHALL also include the Chromium build as a zip.

#### Scenario: Tag and version disagree
- **GIVEN** the manifest says 0.3.0
- **WHEN** the tag `ext-v0.3.1` is pushed
- **THEN** the workflow stops before signing, saying the tag and the manifest version differ, and nothing is published

#### Scenario: A failing test
- **WHEN** a tag is pushed for a commit whose extension tests fail
- **THEN** nothing is signed or published

#### Scenario: Chromium package
- **WHEN** a release is published
- **THEN** it includes `waymark-chromium-X.Y.Z.zip`, which unzips to a folder Chromium's Load unpacked accepts
