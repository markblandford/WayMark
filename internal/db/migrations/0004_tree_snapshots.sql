-- Safety snapshots: a device's tree saved before its bookmarks are replaced.
-- They never become the current version and have no version number.
CREATE TABLE tree_snapshots (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id),
    created_at TEXT    NOT NULL,
    api_key_id INTEGER NOT NULL REFERENCES api_keys (id),
    reason     TEXT    NOT NULL CHECK (reason IN ('first-sync', 'conflict')),
    hash       BLOB    NOT NULL,
    bookmarks  INTEGER NOT NULL,
    folders    INTEGER NOT NULL,
    tree_gz    BLOB    NOT NULL
);
CREATE INDEX tree_snapshots_user ON tree_snapshots (user_id, id);

-- A version can now also be restored from a snapshot. SQLite cannot change a
-- CHECK constraint in place, so tree_versions is rebuilt: create the new
-- table, copy every row, drop the old one, rename. This all runs in the
-- migration's transaction, so a failure leaves the old table intact.
CREATE TABLE tree_versions_new (
    user_id                INTEGER NOT NULL REFERENCES users (id),
    version                INTEGER NOT NULL,
    created_at             TEXT    NOT NULL,
    api_key_id             INTEGER REFERENCES api_keys (id),
    restored_from          INTEGER,
    restored_from_snapshot INTEGER REFERENCES tree_snapshots (id),
    hash                   BLOB    NOT NULL,
    bookmarks              INTEGER NOT NULL,
    folders                INTEGER NOT NULL,
    tree_gz                BLOB    NOT NULL,
    PRIMARY KEY (user_id, version),
    -- Exactly one origin. A comparison is 0 or 1 in SQL, so the sum counts them.
    CHECK ((api_key_id IS NOT NULL) + (restored_from IS NOT NULL) + (restored_from_snapshot IS NOT NULL) = 1)
);
INSERT INTO tree_versions_new
    (user_id, version, created_at, api_key_id, restored_from, restored_from_snapshot, hash, bookmarks, folders, tree_gz)
SELECT user_id, version, created_at, api_key_id, restored_from, NULL, hash, bookmarks, folders, tree_gz
FROM tree_versions;
DROP TABLE tree_versions;
ALTER TABLE tree_versions_new RENAME TO tree_versions;
