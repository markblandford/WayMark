-- History pruning (specs/tree-history): a pruned version or snapshot keeps its
-- row (number, tag, time, origin, counts) with an empty tree_gz, and
-- pruned_at says when. Keeping the row keeps pruned versions known to
-- syncing and snapshot references from versions valid.
ALTER TABLE tree_versions ADD COLUMN pruned_at TEXT;
ALTER TABLE tree_snapshots ADD COLUMN pruned_at TEXT;
