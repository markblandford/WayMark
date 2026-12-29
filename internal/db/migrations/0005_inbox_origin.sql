-- Inbox saves: a version can now come from a save to the WayMark Inbox,
-- through the API (a device key is recorded) or the web view (no device).
-- tree_versions is rebuilt, as in 0004, because SQLite cannot change a CHECK
-- constraint in place. Runs in the migration's transaction.
CREATE TABLE tree_versions_new (
    user_id                INTEGER NOT NULL REFERENCES users (id),
    version                INTEGER NOT NULL,
    created_at             TEXT    NOT NULL,
    api_key_id             INTEGER REFERENCES api_keys (id),
    restored_from          INTEGER,
    restored_from_snapshot INTEGER REFERENCES tree_snapshots (id),
    inbox_via              TEXT CHECK (inbox_via IN ('api', 'web')),
    hash                   BLOB    NOT NULL,
    bookmarks              INTEGER NOT NULL,
    folders                INTEGER NOT NULL,
    tree_gz                BLOB    NOT NULL,
    PRIMARY KEY (user_id, version),
    -- Exactly one origin: a push (key, no inbox), an Inbox save (inbox_via,
    -- with a key for 'api' and none for 'web'), or a restore.
    CHECK (
        (restored_from IS NOT NULL) + (restored_from_snapshot IS NOT NULL)
        + (api_key_id IS NOT NULL OR inbox_via IS NOT NULL) = 1
        AND (inbox_via IS NOT 'api' OR api_key_id IS NOT NULL)
        AND (inbox_via IS NOT 'web' OR api_key_id IS NULL)
    )
);
INSERT INTO tree_versions_new
    (user_id, version, created_at, api_key_id, restored_from, restored_from_snapshot, inbox_via, hash, bookmarks, folders, tree_gz)
SELECT user_id, version, created_at, api_key_id, restored_from, restored_from_snapshot, NULL, hash, bookmarks, folders, tree_gz
FROM tree_versions;
DROP TABLE tree_versions;
ALTER TABLE tree_versions_new RENAME TO tree_versions;
