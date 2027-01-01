# tree-sync Specification

## Purpose

Lets a device read and replace its owner's bookmark tree through the extension API, keeping every accepted tree as a numbered version and refusing uploads based on an out-of-date version.

## Requirements

### Requirement: Browser-neutral snapshot format
A tree snapshot SHALL have exactly four roots: `toolbar`, `menu`, `other` and `mobile`. Each root holds an ordered list of nodes. A node SHALL be a folder (title and ordered children), a bookmark (title and URL) or a separator. Folders and bookmarks MAY carry the time they were added. Order SHALL be preserved exactly.

#### Scenario: Round trip preserves the tree
- **GIVEN** a device pushes a tree with nested folders, bookmarks, separators, empty folders, empty titles and added times
- **WHEN** any device pulls the tree
- **THEN** it receives the same roots, nodes, order, titles, URLs and added times

#### Scenario: Unknown root or node type
- **WHEN** a device pushes a tree with a root named `bookmarks_bar` or a node of type `query`
- **THEN** the system responds 400 naming the problem and creates no version

#### Scenario: Bookmark without a URL
- **WHEN** a device pushes a bookmark whose URL is empty
- **THEN** the system responds 400 and creates no version

### Requirement: Snapshot limits
The system SHALL refuse a push whose body is larger than 10 MiB (413), or whose tree has more than 100,000 nodes, folders nested deeper than 25 levels, a title longer than 1,000 characters, or a URL longer than 65,536 characters (400). Any URL scheme SHALL be accepted, so bookmarklets and browser-internal URLs survive a sync.

#### Scenario: Oversized body
- **WHEN** a device pushes a body larger than 10 MiB
- **THEN** the system responds 413 and creates no version

#### Scenario: Too deep
- **WHEN** a device pushes folders nested 26 levels deep
- **THEN** the system responds 400 and creates no version

#### Scenario: Bookmarklet is kept
- **WHEN** a device pushes a bookmark whose URL starts with `javascript:`
- **THEN** the push succeeds and a pull returns the URL unchanged

### Requirement: Pull the current tree
A device SHALL be able to fetch its owner's current tree and version number. A user with no versions SHALL get version 0 and four empty roots.

#### Scenario: Pull current tree
- **GIVEN** the user's current tree is version 7
- **WHEN** a device pulls
- **THEN** it receives version 7 and that tree

#### Scenario: Nothing synced yet
- **GIVEN** a user with no versions
- **WHEN** a device pulls
- **THEN** it receives version 0 and four empty roots

### Requirement: Cheap check for changes
A pull SHALL identify the version it returns so that a device can ask "has it changed since version N?" A device asking this when version N is still current SHALL get a not-modified response with no tree.

#### Scenario: Unchanged since last pull
- **GIVEN** the current version is 7
- **WHEN** a device pulls and says it already has version 7
- **THEN** the system responds 304 with no body

#### Scenario: Changed since last pull
- **GIVEN** the current version is 8
- **WHEN** a device pulls and says it already has version 7
- **THEN** it receives version 8 and its tree

### Requirement: Push a new version
A device SHALL be able to upload a tree with the version it is based on. If that base is the current version, the tree SHALL become the next version and the response SHALL give its number. If the user has no versions, a push with base 0 or no base SHALL become version 1.

#### Scenario: Push on top of current
- **GIVEN** the current version is 7
- **WHEN** a device pushes a changed tree with base 7
- **THEN** the system creates version 8 and responds with version 8

#### Scenario: First push for a user
- **GIVEN** a user with no versions
- **WHEN** a device pushes a tree without a base
- **THEN** the system creates version 1

### Requirement: Stale pushes are refused
A push whose base is not the current version SHALL be refused with 409 and the current version number, and SHALL create no version. A push without a base SHALL be refused this way when the user already has versions. When two pushes with the same base arrive together, exactly one SHALL succeed.

#### Scenario: Another device pushed first
- **GIVEN** the current version is 8
- **WHEN** a device pushes with base 7
- **THEN** the system responds 409 with current version 8, and version 8 is still current

#### Scenario: No base when versions exist
- **GIVEN** the current version is 3
- **WHEN** a device pushes without a base
- **THEN** the system responds 409 with current version 3

#### Scenario: Simultaneous pushes
- **GIVEN** the current version is 7
- **WHEN** two devices push different trees with base 7 at the same time
- **THEN** one creates version 8 and the other gets 409 with current version 8

### Requirement: Identical pushes create no version
A push whose tree is identical to the current version SHALL succeed without creating a version, and SHALL respond with the current version number and an indication that nothing changed.

#### Scenario: Periodic sync with no changes
- **GIVEN** the current version is 7
- **WHEN** a device pushes the same tree again with base 7
- **THEN** the system responds with version 7, reports no change, and the history still ends at version 7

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

### Requirement: Trees are scoped to their owner
Each user SHALL have their own tree and version numbering. A device SHALL only pull and push its owner's tree.

#### Scenario: Another user's tree is invisible
- **GIVEN** user A has 5 versions and user B has none
- **WHEN** B's device pulls
- **THEN** it receives version 0 and empty roots
- **AND** B's first push creates B's version 1 and leaves A's tree unchanged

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
