-- What a device key may do: 'full' (the browser extension: sync, search,
-- pages) or 'inbox' (a phone Shortcut: only POST /api/ext/inbox). Existing
-- keys are full. Enforced by internal/web's inboxOnly allow-list.
ALTER TABLE api_keys ADD COLUMN scope TEXT NOT NULL DEFAULT 'full' CHECK (scope IN ('full', 'inbox'));
