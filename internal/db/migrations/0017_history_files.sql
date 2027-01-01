-- Restoring from a file (specs/tree-history): a version can now come from a
-- WayMark file the user uploaded. restored_from_file holds the file's
-- description ("version 42 from Laptop Chrome, 3 Mar 2027"). tree_versions is
-- rebuilt, as in 0005, because SQLite cannot change a CHECK constraint in
-- place; every column, including tag (0015) and pruned_at (0016), is kept.
CREATE TABLE tree_versions_new (
    user_id                INTEGER NOT NULL REFERENCES users (id),
    version                INTEGER NOT NULL,
    created_at             TEXT    NOT NULL,
    api_key_id             INTEGER REFERENCES api_keys (id),
    restored_from          INTEGER,
    restored_from_snapshot INTEGER REFERENCES tree_snapshots (id),
    restored_from_file     TEXT,
    inbox_via              TEXT CHECK (inbox_via IN ('api', 'web')),
    hash                   BLOB    NOT NULL,
    bookmarks              INTEGER NOT NULL,
    folders                INTEGER NOT NULL,
    tree_gz                BLOB    NOT NULL,
    tag                    TEXT    NOT NULL DEFAULT '',
    pruned_at              TEXT,
    PRIMARY KEY (user_id, version),
    -- Exactly one origin: a push (key, no inbox), an Inbox save (inbox_via,
    -- with a key for 'api' and none for 'web'), or a restore of a version, a
    -- snapshot or a file.
    CHECK (
        (restored_from IS NOT NULL) + (restored_from_snapshot IS NOT NULL) + (restored_from_file IS NOT NULL)
        + (api_key_id IS NOT NULL OR inbox_via IS NOT NULL) = 1
        AND (inbox_via IS NOT 'api' OR api_key_id IS NOT NULL)
        AND (inbox_via IS NOT 'web' OR api_key_id IS NULL)
    )
);
INSERT INTO tree_versions_new
    (user_id, version, created_at, api_key_id, restored_from, restored_from_snapshot, inbox_via,
     hash, bookmarks, folders, tree_gz, tag, pruned_at)
SELECT user_id, version, created_at, api_key_id, restored_from, restored_from_snapshot, inbox_via,
       hash, bookmarks, folders, tree_gz, tag, pruned_at
FROM tree_versions;
DROP TABLE tree_versions;
ALTER TABLE tree_versions_new RENAME TO tree_versions;

-- An uploaded file waiting for the user to confirm or cancel its restore.
-- Deleted on either, or by the pruner after an hour.
CREATE TABLE pending_restores (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id),
    created_at TEXT    NOT NULL,
    label      TEXT    NOT NULL,
    bookmarks  INTEGER NOT NULL,
    folders    INTEGER NOT NULL,
    tree_gz    BLOB    NOT NULL
);
CREATE INDEX pending_restores_user ON pending_restores (user_id);
