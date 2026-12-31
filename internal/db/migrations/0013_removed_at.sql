-- When a page lost its last bookmark (it then lives in the Removed area,
-- kept for its note). Cleared when it's bookmarked again. Existing removed
-- pages get their last update as the best date available.
ALTER TABLE pages ADD COLUMN removed_at TEXT;
UPDATE pages SET removed_at = updated_at WHERE bookmarked = 0;
