## ADDED Requirements

### Requirement: Versions have a tag
Every version SHALL have a random tag, set when the version is created and never changed. A version's identity SHALL be its number and its tag. A pull SHALL return the current version's tag, and a successful push SHALL return the new version's tag.

#### Scenario: Pull returns the tag
- **GIVEN** the current version is 7 with tag `a1`
- **WHEN** a device pulls
- **THEN** it receives version 7, tag `a1` and the tree

#### Scenario: Every new version gets a new tag
- **GIVEN** the current version is 7 with tag `a1`
- **WHEN** a device pushes a changed tree with base `7.a1`
- **THEN** the system creates version 8 and responds with its number and a new tag

### Requirement: Not modified only for the same number and tag
The not-modified response SHALL be given only when the device names the current version's number and tag.

#### Scenario: Unchanged since the last pull
- **GIVEN** the current version is 7 with tag `a1`
- **WHEN** a device pulls naming version `7.a1`
- **THEN** the system responds 304 with no body

#### Scenario: Same number, different version
- **GIVEN** the history was restored from a backup, and the current version is 10 with tag `b2`
- **WHEN** a device pulls naming version `10.c3`, the version 10 it synced before the restore
- **THEN** it receives version 10 with tag `b2` and its tree, not 304

### Requirement: A push's base includes the tag
A push that gives a base tag SHALL be refused with 409 and the current version unless both the base number and the base tag are the current version's. A push that gives only a base number SHALL be checked against the number alone, so older extensions keep working.

#### Scenario: A push based on a reused number
- **GIVEN** the current version is 10 with tag `b2`
- **WHEN** a device pushes with base 10 and base tag `c3`
- **THEN** the system responds 409 with the current version, and creates no version

#### Scenario: An older extension pushes by number
- **GIVEN** the current version is 7 with tag `a1`
- **WHEN** a device pushes with base 7 and no base tag
- **THEN** the system creates version 8 with a new tag, as before

### Requirement: Say whether a device's last version is still known
A pull SHALL accept the identity of the version the device last synced, and the response SHALL say whether a version with that number and tag is in the user's history. A version that isn't (because the history was restored from a backup or rebuilt) SHALL be reported as unknown.

#### Scenario: Normal history
- **GIVEN** a device last synced version `7.a1`, and versions 8 and 9 were added since
- **WHEN** it pulls naming `7.a1`
- **THEN** the response says its version is known

#### Scenario: Restored from a backup
- **GIVEN** a device last synced version `10.c3`, and the history was restored to version 7 and has since reached version 12
- **WHEN** it pulls naming `10.c3`
- **THEN** the response says its version is unknown

#### Scenario: Rebuilt empty
- **GIVEN** a device last synced version `10.c3`, and the server was rebuilt with no versions
- **WHEN** it pulls naming `10.c3`
- **THEN** it receives version 0, and the response says its version is unknown
