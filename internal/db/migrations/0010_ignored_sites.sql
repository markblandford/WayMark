-- Sites the user never wants WayMark to contact automatically. An entry
-- covers its host and every host below it (pages.IgnoredSQL).
CREATE TABLE ignored_sites (
    user_id    INTEGER NOT NULL REFERENCES users (id),
    host       TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, host)
);
