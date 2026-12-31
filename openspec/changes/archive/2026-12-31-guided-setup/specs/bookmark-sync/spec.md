# Spec Delta

## ADDED Requirements

### Requirement: First sync shows both sides first
Before a browser's first sync, the options page SHALL show how many bookmarks WayMark's current version has, when it was made and from where (a device's name, an Inbox save, or a restore), and how many bookmarks this browser has, and SHALL explain what each choice does. Nothing SHALL change until the user starts the sync. When WayMark has no versions, or its current version equals this browser's bookmarks, it SHALL say so and offer to start without a choice.

#### Scenario: Joining with a nearly empty browser
- **GIVEN** WayMark's current version has 1,204 bookmarks, made today from "Laptop Chrome", and this browser has 37
- **WHEN** the user reaches the first-sync step
- **THEN** it shows both counts and "from Laptop Chrome", and nothing changes until the user starts the sync

#### Scenario: WayMark empty
- **GIVEN** WayMark has no versions for the user
- **WHEN** the user reaches the first-sync step
- **THEN** it says this browser's bookmarks will become WayMark's first version, and starting uploads them

#### Scenario: Server unreachable
- **WHEN** WayMark cannot be reached while preparing the step
- **THEN** the step says so and offers to try again, and nothing is synced

### Requirement: First sync suggests a choice when one is clear
The first-sync step SHALL suggest "Use WayMark's bookmarks" when this browser has fewer than half as many bookmarks as WayMark's current version, and SHALL suggest neither choice otherwise.

#### Scenario: Browser with few bookmarks
- **GIVEN** WayMark has 1,204 bookmarks and this browser has 37
- **WHEN** the user reaches the first-sync step
- **THEN** "Use WayMark's bookmarks" is marked as suggested

#### Scenario: Similar sizes
- **GIVEN** WayMark has 300 bookmarks and this browser has 280 different ones
- **WHEN** the user reaches the first-sync step
- **THEN** both choices are offered with none suggested

## MODIFIED Requirements

### Requirement: Recommend turning off the browser's bookmark sync
The options page SHALL recommend turning off the browser's own bookmark sync for profiles that use WayMark, as a setup step with a "Done" checkbox, explaining that both syncing the same bookmarks can cause unnecessary prompts. The recommendation SHALL remain readable on the options page after setup.

#### Scenario: Tip shown
- **WHEN** the user opens the options page
- **THEN** it shows the recommendation to turn off the browser's own bookmark sync

#### Scenario: Marked done
- **WHEN** the user ticks "Done" in that step
- **THEN** the step shows as done, and stays so when the page is opened again
