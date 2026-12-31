# Deploying WayMark

WayMark runs as one container with its SQLite database in a volume, behind Cloudflare Access.

```
browser --> Cloudflare Access --> (tunnel) --> waymark container --> /data/waymark.db
extension ------ bypass for /api/ext/* --^       checks its own API key
```

## Configuration

All settings are environment variables.

| Variable | Required | Default | Example | Purpose |
|---|---|---|---|---|
| `WAYMARK_ACCESS_TEAM_DOMAIN` | yes | | `myteam.cloudflareaccess.com` | Your Cloudflare Zero Trust team domain. Host name only, without `https://` |
| `WAYMARK_ACCESS_AUD` | yes | | `4714c1358e65fe4b408ad6d432a5f878f08194bdb4752441fd56faefa9b2b6f2` | The Access application's audience (AUD) tag |
| `WAYMARK_ADMIN_EMAIL` | on first start | | `you@example.com` | Makes sure this user exists and is an admin at every start (see [operations.md](operations.md)) |
| `WAYMARK_DB` | no | `/data/waymark.db` | | Database file |
| `WAYMARK_LISTEN` | no | `:8080` | `127.0.0.1:8080` | Listen address |
| `WAYMARK_FETCH` | no | `on` | `off` | Fetch page titles, descriptions and favicons from bookmarked sites (see [fetching.md](fetching.md)). `off` stops all requests to bookmarked sites |

WayMark refuses to start if a required setting is missing, and names the setting in its error:

```
error: WAYMARK_ACCESS_TEAM_DOMAIN is required
WAYMARK_ACCESS_AUD is required
```

It also refuses to start if there is no enabled admin and `WAYMARK_ADMIN_EMAIL` is not set.

## Cloudflare Access

WayMark trusts nothing about the network path. It verifies the Access token on every web request itself, so Access must be in front of it.

1. **Create the application.** In the Cloudflare Zero Trust dashboard, go to **Access → Applications → Add an application → Self-hosted**. Set the application domain to your WayMark host name, such as `waymark.example.com`, and add an **Allow** policy that includes the emails of the people who should use WayMark.
2. **Find the audience tag.** Open the application's overview and copy its **Application Audience (AUD) Tag** into `WAYMARK_ACCESS_AUD`.
3. **Find the team domain.** Under **Settings → Custom Pages** (or your team settings), the team domain looks like `myteam.cloudflareaccess.com`. Put it in `WAYMARK_ACCESS_TEAM_DOMAIN`.
4. **Bypass the extension API, and nothing else.** Add a second self-hosted application for the same domain with the path **`api/ext/*`**, and a policy whose action is **Bypass** for **Everyone**. The browser extension authenticates these requests with its own device key.

   Don't widen this bypass, for example to `api/*` or `/`. Every other path would then reach WayMark without an Access token and be refused with 401.

Every new user must be allowed in **both** places: the Access **Allow** policy and WayMark itself (see [operations.md](operations.md)).

**Outbound access.** The server needs to reach:
- your Access team domain, for its signing keys;
- with `WAYMARK_FETCH` on (the default), the sites you bookmark, on ports 80 and 443 or whatever port an address names.

It never connects to private or local networks for fetching (see [fetching.md](fetching.md#safety-rules)). The sites see your server's IP address. Fetching needs **direct** outbound access: proxy settings are ignored for safety, so behind a mandatory proxy, set `WAYMARK_FETCH=off`.

WayMark fetches Access's public signing keys from `https://<team domain>/cdn-cgi/access/certs` at startup and every hour. If it can't get them, web pages return 503 until it can. The extension API keeps working.

## Running the container

**Rolling back:** the database is migrated forward when WayMark starts, and older builds ignore columns they don't know. One case matters: builds before Inbox-only keys (database version 14) don't know about key access, so they would give **Inbox-only keys full access**. Before running such a build, revoke every Inbox-only key on each user's Devices page.

Build the image from the repository root:

```sh
docker build -t waymark .
```

Run it with a named volume for the database:

```sh
docker volume create waymark-data
docker run -d --name waymark --restart unless-stopped \
  -e WAYMARK_ACCESS_TEAM_DOMAIN=myteam.cloudflareaccess.com \
  -e WAYMARK_ACCESS_AUD=your-aud-tag \
  -e WAYMARK_ADMIN_EMAIL=you@example.com \
  -v waymark-data:/data \
  -p 127.0.0.1:8080:8080 \
  waymark
```

Check that it started:

```sh
docker logs waymark
# ... level=INFO msg="WayMark listening" addr=[::]:8080 mode=production
```

You can check the two route groups locally before Access is in front:

```sh
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/devices     # 401 (no Access token)
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/api/ext/me  # 401 (no device key)
```

### Exposing it: use a Cloudflare Tunnel

Prefer a [Cloudflare Tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/) (`cloudflared`) over publishing a port to the internet. The tunnel connects outwards to Cloudflare, so the server has no open inbound port, and all traffic passes through Access. Point the tunnel's public host name at `http://waymark:8080` on a shared Docker network, and drop the `-p` option above.

If you do publish a port, WayMark still rejects web requests without a valid Access token. But the extension API (`/api/ext/*`) would then be reachable without Cloudflare in front, protected only by device keys.

## Backups and recovery

- **Users and locked-out admins:** see [operations.md](operations.md).
- **The database** is the single file `/data/waymark.db` (plus `-wal` and `-shm` files while it is running). Scheduled backups are not part of this release yet.
