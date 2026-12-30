-- Labels: each page location records its folder path without the root, as
-- folder names joined by the unit separator (char 31), which cannot be typed
-- into a bookmark title. '' means directly in a root (no label).
ALTER TABLE page_locations ADD COLUMN label_key TEXT NOT NULL DEFAULT '';
CREATE INDEX page_locations_label ON page_locations (label_key);

-- Which version of the page-sync logic last built a user's pages. Startup
-- resyncs users below the current format (2 = with labels).
CREATE TABLE page_sync (
    user_id INTEGER PRIMARY KEY REFERENCES users (id),
    format  INTEGER NOT NULL
);
