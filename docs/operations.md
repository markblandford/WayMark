# Operations

## Managing users

WayMark users are matched to Cloudflare Access sign-ins by email. Nobody gets an account automatically: someone signing in through Access with an unknown email sees "No WayMark account exists" (403).

### The first admin

Set `WAYMARK_ADMIN_EMAIL` (see [deploy.md](deploy.md)). At every start, WayMark makes sure that user exists, is enabled and is an admin. This is safe to leave set:

- Restarting with the same value changes nothing.
- Changing it to another email adds a second admin. It never removes admin rights from anyone.
- If it is unset and there is no enabled admin, WayMark refuses to start.

### Adding a user

1. Sign in as an admin and open **Users**.
2. Enter the person's email and select **Add user**. They start as an enabled, non-admin user.
3. **Also allow the email in the Cloudflare Access policy.** WayMark reminds you after each add, because it cannot change Access for you. Without both steps, the person can't sign in.

### Disabling, re-enabling and admin rights

On **Users**, each row has buttons for these actions:

- **Disable:** the user can no longer sign in, and **all of their device keys are revoked**. Their data is kept. Nothing is deleted.
- **Enable:** the user can sign in again. Keys revoked when they were disabled **stay revoked**, so they need to create new ones.
- **Make admin** / **Remove admin:** grant or remove access to the Users page. Only enabled users can be made admins.

### The last-admin rule

WayMark always keeps at least one enabled admin. Removing admin rights from, or disabling, the only enabled admin is refused with "At least one enabled admin is required." Make someone else an admin first.

## Recovery CLI

The `waymark user` subcommands work directly on the database file. They don't need the server to be running and they don't use Cloudflare Access, so they still work when you're locked out of the web view. The server can stay running while you use them.

They read the database path from `WAYMARK_DB` (default `/data/waymark.db`). In these examples, `WAYMARK_DB` points at a local file:

```sh
export WAYMARK_DB=./waymark.db
```

| Command | What it does |
|---|---|
| `waymark user list` | List every user with their admin flag and status |
| `waymark user add <email>` | Add an enabled, non-admin user |
| `waymark user enable <email>` | Re-enable a disabled user (their old device keys stay revoked) |
| `waymark user grant-admin <email>` | Make an enabled user an admin |

Emails are matched ignoring case. The CLI applies the same rules as the admin page: emails must be valid and unique, and invalid input exits with a non-zero status and an error message.

```sh
waymark user add friend@example.com
# added friend@example.com
# remember to also allow this email in the Cloudflare Access policy

waymark user list
# EMAIL               ADMIN  STATUS
# friend@example.com  no     enabled
```

### In the container

Run the same commands inside the running container with `docker exec`. The container is named `waymark` in [deploy.md](deploy.md), and `WAYMARK_DB` is already set there:

```sh
docker exec waymark waymark user list
```

### Locked out: walkthrough

If you can no longer sign in as an admin (for example, your email changed):

1. Add your new email and make it an admin:

   ```sh
   docker exec waymark waymark user add new@example.com
   docker exec waymark waymark user grant-admin new@example.com
   ```

2. Make sure `new@example.com` is allowed by the Cloudflare Access policy.
3. Sign in to WayMark with the new email. On the admin page you can now disable the old account if you no longer need it.

If an admin account was disabled, `waymark user enable <email>` re-enables it.

## Tree history storage

Every sync that **changes** a user's bookmarks stores a complete copy of their tree as a new version (see [history.md](history.md)). Syncs that change nothing store nothing. Versions are gzip-compressed inside the same SQLite file (`tree_versions` table), so they're included in any backup of `/data`.

Old versions are **pruned** on a fixed schedule (see [history.md](history.md#how-long-history-is-kept)): every version for 5 days, one a day for 10 more days, one a month for a year, and always at least the newest 10. As a guide, a tree of 5,000 bookmarks in 100 folders takes about **120 KB** per version, so even at 10 changed syncs a day a user keeps at most about 72 versions, roughly **9 MB**. A pruned version keeps only a record of under 200 bytes.

Pruning runs at startup and then hourly, and the freed space is returned to the disk, so the database file shrinks. The server logs a line like `pruned history versions=312 snapshots=2` when it pruned anything.

**The first start after upgrading to a version with pruning** converts the database to incremental vacuuming with one full `VACUUM`, logged as "converting the database to incremental vacuuming". It rewrites the file, so it takes a few seconds for a large database and needs free disk space about the size of the file. It happens once. The first pruning run straight after it can then free most of a long history at once.

Pages (see [pages.md](pages.md)) take a few hundred bytes each plus their notes, so they're small next to the history. Captures are bigger: see below.

Safety snapshots (see [history.md](history.md#saved-snapshots)) are stored the same way in `tree_snapshots`. Each takes about as much space as a version, but they're only saved just before a browser's bookmarks are replaced, which is rare. They're kept for a year, and always the newest 10.

To see how much space history uses per user, query a copy of the database. The container has no `sqlite3`, so copy the whole `/data` folder out first, which keeps the `-wal` file with it:

```sh
docker cp waymark:/data ./waymark-data-copy
sqlite3 -header -column ./waymark-data-copy/waymark.db \
  "SELECT u.email,
          (SELECT COUNT(*) FROM tree_versions v WHERE v.user_id = u.id) AS versions,
          (SELECT COUNT(*) FROM tree_snapshots s WHERE s.user_id = u.id) AS snapshots,
          (SELECT COUNT(*) FROM pages p WHERE p.user_id = u.id) AS pages,
          (SELECT COALESCE(SUM(length(tree_gz)), 0) FROM tree_versions v WHERE v.user_id = u.id)
        + (SELECT COALESCE(SUM(length(tree_gz)), 0) FROM tree_snapshots s WHERE s.user_id = u.id) AS stored_bytes
   FROM users u ORDER BY u.email;"
# email            versions  snapshots  pages  stored_bytes
# ---------------  --------  ---------  -----  ------------
# you@example.com  1         0          5000   119601
```

Outside a container, run the same `sqlite3` command against the database file directly.

## Capture storage

Each page captured by the browser extension (see [capture.md](capture.md)) stores two small pictures (about 20 to 40 KB together) and its main text (typically 5 to 50 KB, at most 200 KB) in the `page_captures` table, and its text is added to the search index (`page_search`) too. As a guide, 5,000 captured pages take **200 to 400 MB**. Captures are in the same SQLite file, so backups of `/data` include them.

To see how much space captures use per user, on a copy of the database as above:

```sh
sqlite3 -header -column ./waymark-data-copy/waymark.db \
  "SELECT u.email, COUNT(c.page_id) AS captures,
          SUM(c.kind = 'click') AS saved_by_you,
          COALESCE(SUM(length(c.image) + length(c.thumb)), 0) AS image_bytes,
          COALESCE(SUM(length(c.text)), 0) AS text_bytes
   FROM users u LEFT JOIN pages p ON p.user_id = u.id LEFT JOIN page_captures c ON c.page_id = p.id
   GROUP BY u.id ORDER BY u.email;"
# email            captures  saved_by_you  image_bytes  text_bytes
# ---------------  --------  ------------  -----------  ----------
# you@example.com  1200      85            36122880     21430272
```

Removing a page's last bookmark deletes the page with its capture, unless the page has a note. There's no other clean-up.

