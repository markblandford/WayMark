-- What the browser extension captured for a page: a small screenshot (two
-- sizes, made in the browser), its main text, title and excerpt. One per
-- page; a new capture replaces it. Captures don't keep a page without
-- bookmarks: only notes do (pages.hasContent).
CREATE TABLE page_captures (
    page_id     INTEGER PRIMARY KEY REFERENCES pages (id) ON DELETE CASCADE,
    kind        TEXT    NOT NULL CHECK (kind IN ('click', 'auto')),
    captured_at TEXT    NOT NULL,
    title       TEXT    NOT NULL DEFAULT '',
    excerpt     TEXT    NOT NULL DEFAULT '',
    text        TEXT    NOT NULL DEFAULT '',
    image_type  TEXT    NOT NULL, -- image/webp or image/jpeg, detected from the bytes
    image       BLOB    NOT NULL, -- 500 px wide
    thumb       BLOB    NOT NULL  -- 160 px wide
);

-- The search index gains a column for captured page text. It is derived
-- data: recreated empty here and refilled by pages.ReconcileSearch at startup.
DROP TRIGGER page_search_delete;
DROP TABLE page_search;
CREATE VIRTUAL TABLE page_search USING fts5 (
    title, tags, labels, site, description, notes, url, content,
    tokenize = 'unicode61 remove_diacritics 2',
    prefix = '2 3'
);
CREATE TRIGGER page_search_delete AFTER DELETE ON pages BEGIN
    DELETE FROM page_search WHERE rowid = old.id;
END;

-- From now on only notes keep a page without bookmarks (tags no longer do):
-- remove the pages that were kept only for their tags. Their tags go with
-- them (page_tags cascades), and the trigger above removes them from search.
DELETE FROM pages WHERE bookmarked = 0 AND notes = '';
