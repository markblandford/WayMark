-- Pages: one per normalised http(s) URL per user, kept in step with the
-- current tree version. Notes and tags belong to the page, not the tree.
CREATE TABLE pages (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users (id),
    url_key      TEXT    NOT NULL,
    rule_version INTEGER NOT NULL,
    title        TEXT    NOT NULL,
    host         TEXT    NOT NULL,
    domain       TEXT    NOT NULL, -- registrable domain (Public Suffix List)
    bookmarked   INTEGER NOT NULL CHECK (bookmarked IN (0, 1)),
    notes        TEXT    NOT NULL DEFAULT '',
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL,
    UNIQUE (user_id, url_key)
);
CREATE INDEX pages_user_domain ON pages (user_id, domain);

-- Where each page is bookmarked in the current version, in tree order.
CREATE TABLE page_locations (
    page_id  INTEGER NOT NULL REFERENCES pages (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    path     TEXT    NOT NULL, -- e.g. "Toolbar › Work"
    PRIMARY KEY (page_id, position)
);

-- A user's tags; names are matched ignoring (ASCII) case and displayed as
-- first typed.
CREATE TABLE tags (
    id      INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users (id),
    name    TEXT    NOT NULL,
    UNIQUE (user_id, name COLLATE NOCASE)
);
CREATE TABLE page_tags (
    page_id INTEGER NOT NULL REFERENCES pages (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id),
    PRIMARY KEY (page_id, tag_id)
);
