-- How many times a page's note or tags have been saved. A save carries the
-- count it started from and is refused if the page moved on since, so two
-- places (the web view, the extension popup) never silently overwrite each
-- other. Syncs, fetches and captures don't change it.
ALTER TABLE pages ADD COLUMN edits INTEGER NOT NULL DEFAULT 0;
