## ADDED Requirements

### Requirement: Old versions are pruned on a schedule
WayMark SHALL keep every version created in the last 5 days, the last version of each UTC day for the 10 days before that, and the last version of each UTC month for the year before that, and SHALL prune the others. It SHALL always keep at least the newest 10 versions and the current version, whatever their age.

#### Scenario: A busy fortnight
- **GIVEN** a user made 10 versions a day for the last 20 days
- **WHEN** pruning runs
- **THEN** every version from the last 5 days is kept, plus the last version of each of the 10 days before, and the older versions are pruned

#### Scenario: Older history thins to months
- **GIVEN** a user has versions every day for the last two years
- **WHEN** pruning runs
- **THEN** beyond the first 15 days only the last version of each month is kept, and nothing older than a year remains, except to make up the newest 10

#### Scenario: A quiet account keeps its last 10
- **GIVEN** a user's newest 12 versions are all more than a year old
- **WHEN** pruning runs
- **THEN** the newest 10 are kept and the other 2 are pruned

### Requirement: Old snapshots are pruned
WayMark SHALL keep saved snapshots for a year, and SHALL always keep at least the newest 10, whatever their age.

#### Scenario: Snapshots over a year old
- **GIVEN** a user has 15 snapshots, 3 of them more than a year old
- **WHEN** pruning runs
- **THEN** the 3 older snapshots are pruned

#### Scenario: Few snapshots
- **GIVEN** a user has 4 snapshots, all more than a year old
- **WHEN** pruning runs
- **THEN** all 4 are kept

### Requirement: History shows what can still be restored
History SHALL list only versions and snapshots that have not been pruned, and SHALL say that older ones are pruned when any have been. Viewing or restoring a pruned version or snapshot SHALL be refused with a page saying it was pruned.

#### Scenario: After pruning
- **GIVEN** some of a user's versions have been pruned
- **WHEN** they open History
- **THEN** only kept versions are listed, with a note that older versions are pruned

#### Scenario: Opening a pruned version
- **GIVEN** version 40 was pruned
- **WHEN** the user opens version 40's view, or tries to restore it
- **THEN** the page says the version was pruned, and nothing is restored

### Requirement: Pruned versions stay known to syncing
Pruning SHALL keep each version's number, tag, time, origin and counts, and drop only its bookmarks, so a device asking whether its last-synced version is still known SHALL get the same answer as before the version was pruned.

#### Scenario: A browser offline for a month
- **GIVEN** a browser last synced version 40, which has since been pruned
- **WHEN** it checks for changes, naming version 40 and its tag
- **THEN** WayMark says that version is known, and the browser applies the current version as usual instead of asking about a restore
