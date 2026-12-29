-- Users. Emails are stored lowercased by the application; NOCASE is a second
-- safety net for uniqueness. Timestamps are RFC 3339 UTC text.
CREATE TABLE users (
    id          INTEGER PRIMARY KEY,
    email       TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    is_admin    INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1)),
    disabled_at TEXT,
    created_at  TEXT    NOT NULL
);
