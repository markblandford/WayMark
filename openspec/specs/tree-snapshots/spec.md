# tree-snapshots Specification

## Purpose

Lets a device save its bookmark tree as a safety snapshot before its bookmarks are replaced, so nothing that existed only in that browser is lost, without changing the current version.

## Requirements

### Requirement: Save a snapshot
A device SHALL be able to save a tree as a snapshot of its owner's bookmarks, with a reason of `first-sync` or `conflict`. The tree SHALL be validated and limited exactly like a push. A saved snapshot SHALL NOT become the current version, SHALL NOT change any version, and SHALL NOT need or check a base version.

#### Scenario: Snapshot before replacing local bookmarks
- **GIVEN** the user's current version is 7
- **WHEN** a device saves its different tree as a snapshot with reason `first-sync`
- **THEN** the snapshot is stored, the response identifies it, and version 7 is still current

#### Scenario: Snapshot does not interfere with the version check
- **GIVEN** a device last pushed version 7, and another device then saves a snapshot
- **WHEN** the first device pushes with base 7
- **THEN** the push succeeds as version 8

#### Scenario: Invalid snapshot
- **WHEN** a device saves a snapshot with an unknown node type, an unknown reason, or a body over 10 MiB
- **THEN** the system refuses it (400, 400 or 413) and stores nothing

### Requirement: Skip snapshots identical to the current version
A snapshot whose tree is identical to the current version SHALL NOT be stored, and the response SHALL say it was not needed.

#### Scenario: Nothing unique to save
- **GIVEN** the user's current version is 7
- **WHEN** a device saves a snapshot identical to version 7
- **THEN** no snapshot is stored and the response says it was not needed

#### Scenario: No versions yet
- **GIVEN** a user with no versions
- **WHEN** a device saves a snapshot
- **THEN** the snapshot is stored

### Requirement: Snapshots record their origin
Each snapshot SHALL record when it was saved, the device key that saved it, its reason, and its bookmark and folder counts. The device's name SHALL remain available after the key is revoked.

#### Scenario: Device and reason recorded
- **WHEN** the key named "Laptop Chrome" saves a snapshot with reason `conflict`
- **THEN** the snapshot shows its time, "Laptop Chrome", the conflict reason and its counts, also after that key is revoked

### Requirement: Snapshots are scoped to their owner
Snapshots SHALL belong to the user whose device saved them. Users SHALL only see, view and restore their own snapshots.

#### Scenario: Another user's snapshot
- **GIVEN** user A has a snapshot
- **WHEN** user B requests to view or restore it
- **THEN** the system responds 404 and A's snapshot and versions are unchanged
