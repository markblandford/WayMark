-- Bookmark tree versions. Every accepted push or restore is a full snapshot,
-- numbered per user. tree_gz is the gzip-compressed canonical JSON; hash is
-- the SHA-256 of the uncompressed canonical JSON, used to detect identical
-- uploads. A version comes from exactly one of a device key or a restore.
CREATE TABLE tree_versions (
    user_id       INTEGER NOT NULL REFERENCES users (id),
    version       INTEGER NOT NULL,
    created_at    TEXT    NOT NULL,
    api_key_id    INTEGER REFERENCES api_keys (id),
    restored_from INTEGER,
    hash          BLOB    NOT NULL,
    bookmarks     INTEGER NOT NULL,
    folders       INTEGER NOT NULL,
    tree_gz       BLOB    NOT NULL,
    PRIMARY KEY (user_id, version),
    CHECK ((api_key_id IS NULL) <> (restored_from IS NULL))
);
