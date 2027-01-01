-- A random tag per version (12 hex characters), so a version is identified
-- by its number and tag. After a database is restored from a backup, later
-- numbers are created again with new tags, and browsers that synced the old
-- ones can tell (specs/tree-sync, bookmark-sync). New tags come from Go's
-- crypto/rand in internal/tree.
ALTER TABLE tree_versions ADD COLUMN tag TEXT NOT NULL DEFAULT '';
UPDATE tree_versions SET tag = lower(hex(randomblob(6)));
