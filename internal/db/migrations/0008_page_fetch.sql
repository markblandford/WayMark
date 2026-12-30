-- What the server fetched for each page: its own title and description, and
-- the fetch's state. Deleted with the page: fetched details never keep a
-- page alive (only what the user adds does).
CREATE TABLE page_fetch (
    page_id     INTEGER PRIMARY KEY REFERENCES pages (id) ON DELETE CASCADE,
    status      TEXT    NOT NULL CHECK (status IN ('pending', 'ok', 'failed', 'refused')),
    attempts    INTEGER NOT NULL DEFAULT 0,
    next_at     TEXT    NOT NULL, -- RFC 3339; '' means now
    fetched_at  TEXT,
    title       TEXT    NOT NULL DEFAULT '',
    description TEXT    NOT NULL DEFAULT '',
    error       TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX page_fetch_due ON page_fetch (status, next_at);

-- One icon per user per host, served by WayMark itself.
CREATE TABLE favicons (
    user_id      INTEGER NOT NULL REFERENCES users (id),
    host         TEXT    NOT NULL,
    content_type TEXT    NOT NULL,
    data         BLOB    NOT NULL,
    fetched_at   TEXT    NOT NULL,
    PRIMARY KEY (user_id, host)
);

-- Existing pages are queued.
INSERT INTO page_fetch (page_id, status, next_at) SELECT id, 'pending', '' FROM pages;
