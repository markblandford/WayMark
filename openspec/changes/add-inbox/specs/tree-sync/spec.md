# Spec Delta

## MODIFIED Requirements

### Requirement: Versions record their origin
Each version SHALL record when it was created and where it came from: the device key that pushed it, the version it was restored from, the snapshot it was restored from, or an Inbox save (from a named device or from the web view). The device's name SHALL remain available after the key is revoked.

#### Scenario: Push records the device
- **WHEN** the key named "Laptop Firefox" pushes version 4
- **THEN** version 4 records its creation time and "Laptop Firefox"

#### Scenario: Revoked device still named
- **GIVEN** version 4 was pushed by "Laptop Firefox"
- **WHEN** that key is revoked
- **THEN** version 4 still shows "Laptop Firefox"

#### Scenario: Restore from a snapshot records the snapshot
- **GIVEN** "Laptop Chrome" saved a snapshot
- **WHEN** the user restores that snapshot as version 9
- **THEN** version 9 records that it was restored from the snapshot saved by "Laptop Chrome"

#### Scenario: Inbox saves record where they came from
- **WHEN** the key named "Phone" saves to the Inbox as version 10, and the web view saves to the Inbox as version 11
- **THEN** version 10 records an Inbox save from "Phone", and version 11 an Inbox save from the web view
