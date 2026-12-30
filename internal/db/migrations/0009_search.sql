-- Full-text index of pages for search. Derived data: rows are written by
-- pages.indexPages and reconciled with the source tables at every startup,
-- so this migration copies no text.
--   title: bookmark title, newline, fetched title
--   site:  host and registrable domain
-- Column order is the ranking order (see bm25 weights in pages/search.go).
CREATE VIRTUAL TABLE page_search USING fts5 (
    title, tags, labels, site, description, notes, url,
    tokenize = 'unicode61 remove_diacritics 2',
    prefix = '2 3'
);

-- FTS tables can't use foreign keys; this covers every way a page is deleted.
CREATE TRIGGER page_search_delete AFTER DELETE ON pages BEGIN
    DELETE FROM page_search WHERE rowid = old.id;
END;
