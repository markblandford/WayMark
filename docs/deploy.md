# Deploying WayMark

This guide takes you from nothing to a running WayMark that you and your browsers can reach at `https://waymark.example.com`. It uses Docker Compose, Cloudflare Access for sign-in, and a Cloudflare Tunnel, so your server needs no open inbound port.

```
browser --> Cloudflare Access --> Cloudflare Tunnel --> waymark container --> /data/waymark.db
extension ------ bypass for /api/ext/* ----^               checks its own device keys
```

WayMark checks every request itself: the Access sign-in on every web page, and a device key on every extension request. Access and the tunnel keep everything else away from it.

**Steps**
1. [What you need](#what-you-need)
2. [Get the code](#1-get-the-code)
3. [Set up Cloudflare Access](#2-set-up-cloudflare-access)
4. [Create the tunnel](#3-create-the-tunnel)
5. [Configure](#4-configure)
6. [Start WayMark](#5-start-waymark)
7. [Sign in and check](#6-sign-in-and-check)
8. [Connect your browsers and phones](#7-connect-your-browsers-and-phones)

**Then:** [Using an existing tunnel](#using-an-existing-tunnel) · [Settings](#settings) · [Adding people](#adding-people) · [Upgrading](#upgrading) · [Backups and restoring](#backups-and-restoring) · [Rolling back](#rolling-back) · [Without Compose or a tunnel](#without-compose-or-a-tunnel) · [Troubleshooting](#troubleshooting)

## What you need

- **A server** running Linux with **Docker** and the **Docker Compose plugin** (`docker compose version` works). WayMark is small: 1 CPU and 512 MB of memory are plenty. Plan disk space for history and page snapshots (see [operations.md](operations.md#tree-history-storage)).
- **Git**, to get the code.
- **A domain on Cloudflare,** such as `example.com`, so WayMark can live at a host name like `waymark.example.com`.
- **A Cloudflare Zero Trust account.** The free plan covers up to 50 users. When you first open Zero Trust, you choose a **team name**, which gives a team domain like `myteam.cloudflareaccess.com`.
- **Outbound internet access** from the server: to Cloudflare, and, unless you turn fetching off, to the sites you bookmark (see [Settings](#settings)).

To use the browser extension, you'll also need **Node.js** (current LTS) on the computer where you build it (see [extension.md](extension.md#installing)).

## 1. Get the code

On the server:

```sh
git clone https://github.com/markblandford/WayMark.git waymark
```

The repository's `deploy` folder holds:
- `build-image.sh`, which builds WayMark's Docker image from the repository;
- `compose.yaml`, which runs that image and a tunnel of its own;
- `compose.existing-tunnel.yaml`, the same without the tunnel, for when you already run one (see [Using an existing tunnel](#using-an-existing-tunnel));
- two settings templates, `waymark.env.example` and `tunnel.env.example`.

**Choose where WayMark runs from:** either the repository's `deploy` folder, or a folder of your own, such as `/srv/waymark`. A folder of your own keeps your settings apart from the code. Copy the three files into it:

```sh
mkdir -p /srv/waymark
cp waymark/deploy/compose.yaml waymark/deploy/*.env.example /srv/waymark/
cd /srv/waymark
```

Run every `docker compose` command in this guide from that folder, called **your run folder** below. `compose.yaml` works from anywhere: it never builds anything itself, it runs the image `build-image.sh` made.

## 2. Set up Cloudflare Access

Access decides who can open WayMark in a browser. Set it up **before** the tunnel, so the host name is never reachable without it.

In the [Cloudflare Zero Trust dashboard](https://one.dash.cloudflare.com/):

1. **Create the WayMark application.** Go to **Access → Applications → Add an application → Self-hosted**.
   - **Application name:** `WayMark`.
   - **Application domain:** your WayMark host name, such as `waymark.example.com`, with no path.
   - **Session duration:** the 24-hour default works well. Longer means signing in less often on your phone (see [android.md](android.md#when-your-access-session-has-expired)).
   - **Policy:** add one with action **Allow**, and an **Include** rule of **Emails** listing the people who may use WayMark. Start with your own.
   - **Login methods:** **One-time PIN** (a code sent by email) works with no further setup. You can add others, such as Google, later.
2. **Copy the audience tag.** Open the application's **Overview** and copy its **Application Audience (AUD) Tag**. You'll need it in step 4.
3. **Note your team domain.** It's shown under **Settings → Custom Pages** (or **Settings → General**), and looks like `myteam.cloudflareaccess.com`.
4. **Bypass the extension API, and nothing else.** The browser extension and phone Shortcuts can't sign in through Access; they use WayMark's own device keys instead. Add a **second** self-hosted application:
   - **Application name:** `WayMark extension API`.
   - **Application domain:** the same host name, with the path **`api/ext/*`**.
   - **Policy:** action **Bypass**, with an **Include** rule of **Everyone**.

   Don't widen this bypass, for example to `api/*` or `/`. Every other path would then reach WayMark without an Access token, and WayMark would refuse it with 401. Nothing would become public, but nothing would work either.

Every new person must be allowed in **both** places: this Access policy, and WayMark itself (see [Adding people](#adding-people)).

## 3. Create the tunnel

The tunnel lets Cloudflare reach WayMark without your server accepting any inbound connection.

**Already running a Cloudflare Tunnel on this server for other apps?** You can add WayMark to it instead of creating a new one: follow [Using an existing tunnel](#using-an-existing-tunnel), then continue at step 6.

1. In Zero Trust, go to **Networks → Tunnels → Create a tunnel**, choose **Cloudflared**, and name it `waymark`.
2. On the install page, choose **Docker**. The command shown ends with `--token eyJ…`. Copy **only the token** (the long value after `--token`). You won't run that command: Compose runs `cloudflared` for you.
3. Select **Next**, and add a **public host name**:
   - **Subdomain** `waymark`, **Domain** `example.com` (the host name you used in step 2);
   - **Service:** type **HTTP**, URL **`waymark:8080`**.

   `waymark` is the container's name on the Compose network, so the tunnel reaches it directly.
4. Save the tunnel. Its status shows **Inactive** until you start it in step 5.

## 4. Configure

In your run folder, create the two settings files from their templates:

```sh
cp waymark.env.example waymark.env
cp tunnel.env.example tunnel.env
chmod 600 waymark.env tunnel.env
```

Edit **`waymark.env`**:

```sh
WAYMARK_ACCESS_TEAM_DOMAIN=myteam.cloudflareaccess.com   # host name only, no https://
WAYMARK_ACCESS_AUD=4714c1358e65fe4b408ad6d432a5f878f08194bdb4752441fd56faefa9b2b6f2
WAYMARK_ADMIN_EMAIL=you@example.com                       # exactly as you sign in to Access
WAYMARK_FETCH=on
```

Edit **`tunnel.env`** and paste the token from step 3:

```sh
TUNNEL_TOKEN=eyJ...
```

In the repository's `deploy` folder Git ignores both files; in a run folder of your own, don't put them under Git. Keep them private: anyone with the tunnel token can run your tunnel. The settings are kept apart so that WayMark never sees the tunnel token, and `cloudflared` never sees WayMark's settings. Every setting is described in [Settings](#settings).

## 5. Start WayMark

First build the image from the repository (a few minutes the first time). The script works from any folder:

```sh
~/waymark/deploy/build-image.sh       # use the path of your clone
# ...
# built waymark:local (also tagged waymark:34ff6a4)
```

It tags the image `waymark:local`, which `compose.yaml` runs, and also with the code's commit, such as `waymark:34ff6a4`, which you can go back to later (see [Rolling back](#rolling-back)).

Then, in your run folder, start WayMark and the tunnel. The first start downloads `cloudflared`:

```sh
docker compose up -d
```

Then check both containers:

```sh
docker compose ps
# NAME             ...   STATUS
# waymark          ...   Up 10 seconds
# waymark-tunnel   ...   Up 10 seconds

docker compose logs waymark
# ... level=INFO msg="WayMark listening" addr=[::]:8080 mode=production
```

On first start, WayMark creates its database in the `waymark-data` volume and makes `WAYMARK_ADMIN_EMAIL` an admin. In Zero Trust, the tunnel's status changes to **Healthy**.

If WayMark stops straight away, `docker compose logs waymark` names the problem, such as a missing setting (see [Troubleshooting](#troubleshooting)).

## 6. Sign in and check

1. Open `https://waymark.example.com` in a browser. Access asks you to sign in: with One-time PIN, enter your email, then the code it sends.
2. WayMark opens on **Pages**, which is empty for now. As an admin, you also see **Users** in the menu.

Then check that the extension API bypass works, from any computer:

```sh
curl -s https://waymark.example.com/api/ext/me
# {"error":"unauthorized"}
```

That answer comes from WayMark itself, so the bypass is right. If you get an HTML sign-in page instead, the `api/ext/*` application from step 2 is missing, or its path is wrong.

## 7. Connect your browsers and phones

1. **Browsers:** build the extension and load it into each browser (see [extension.md](extension.md#installing)). Its options page guides you through creating a **Full** device key on WayMark's **Devices** page, and through your first sync.
2. **Android:** install WayMark from Chrome's menu to share pages to it (see [android.md](android.md)).
3. **iPhone and iPad:** build the Save to WayMark Shortcut with an **Inbox only** key (see [ios.md](ios.md)).

Each browser profile and each phone gets its own key, so you can revoke one without affecting the others (see [devices.md](devices.md)).

## Using an existing tunnel

If `cloudflared` already runs on this server for your other apps, WayMark can be one more **public host name** on that tunnel. Each public host name is its own route, so WayMark only needs an address that no other route uses. Here that's port **8095** on the server's loopback address.

1. **Set up Cloudflare Access** exactly as in step 2: the WayMark application for its host name, and the `api/ext/*` bypass.
2. **Choose a free port.** This checks 8095; no output means it's free:

   ```sh
   ss -ltn | grep :8095
   ```

   To use another port, change `8095` in `compose.yaml` and in the route below.
3. **Set up your run folder** with the tunnel-less Compose file and WayMark's settings:

   ```sh
   cp ~/waymark/deploy/compose.existing-tunnel.yaml /srv/waymark/compose.yaml
   cp ~/waymark/deploy/waymark.env.example /srv/waymark/
   cd /srv/waymark
   cp waymark.env.example waymark.env && chmod 600 waymark.env
   ```

   Fill in `waymark.env` as in step 4. You don't need `tunnel.env`.
4. **Build and start WayMark** as in step 5 (`build-image.sh`, then `docker compose up -d`). Check it answers on the server:

   ```sh
   curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8095/api/ext/me   # 401 (no device key)
   ```

5. **Add the route.** In Zero Trust, open your existing tunnel (**Networks → Tunnels**, then **Configure**) and add a **public host name**: your WayMark host name, service **HTTP**, URL:
   - **`localhost:8095`** if `cloudflared` runs directly on the server (installed as a service);
   - **`host.docker.internal:8095`** if `cloudflared` runs in a Docker container. On Linux, that container also needs `extra_hosts: ["host.docker.internal:host-gateway"]` in its Compose file (or `--add-host host.docker.internal:host-gateway` with `docker run`). Inside a container, `localhost` is the container itself.

   If your tunnel is configured with a local `config.yml` rather than in the dashboard, add an ingress rule above the final catch-all instead:

   ```yaml
   ingress:
     - hostname: waymark.example.com
       service: http://localhost:8095
     # ... your other routes ...
     - service: http_status:404
   ```

   Then restart `cloudflared`.
6. Continue at [step 6](#6-sign-in-and-check).

WayMark is published on `127.0.0.1` only, so nothing else on your network can reach it directly: every request still comes through the tunnel and Cloudflare Access.

## Settings

All settings are environment variables, set in `waymark.env` in your run folder.

| Variable | Required | Default | Example | Purpose |
|---|---|---|---|---|
| `WAYMARK_ACCESS_TEAM_DOMAIN` | yes | | `myteam.cloudflareaccess.com` | Your Cloudflare Zero Trust team domain. Host name only, without `https://` |
| `WAYMARK_ACCESS_AUD` | yes | | `4714c1358e65…` | The WayMark Access application's audience (AUD) tag |
| `WAYMARK_ADMIN_EMAIL` | on first start | | `you@example.com` | Makes sure this user exists and is an admin at every start (see [operations.md](operations.md#the-first-admin)) |
| `WAYMARK_DB` | no | `/data/waymark.db` | | The database file. Keep it inside the `/data` volume |
| `WAYMARK_LISTEN` | no | `:8080` | `127.0.0.1:8080` | The listen address. The tunnel's service URL must use the same port |
| `WAYMARK_FETCH` | no | `on` | `off` | Fetch page titles, descriptions and icons from bookmarked sites (see [fetching.md](fetching.md)). `off` stops all requests to bookmarked sites |

WayMark refuses to start if a required setting is missing, and its error names the setting:

```
error: WAYMARK_ACCESS_TEAM_DOMAIN is required
WAYMARK_ACCESS_AUD is required
```

It also refuses to start if there's no enabled admin and `WAYMARK_ADMIN_EMAIL` isn't set.

After changing `waymark.env`, apply it with `docker compose up -d`. Compose recreates the container and keeps the database volume.

**Outbound access.** WayMark needs to reach:
- your Access team domain, for its signing keys. It fetches them from `https://<team domain>/cdn-cgi/access/certs` at startup and every hour. If it can't, web pages return 503 until it can; the extension API keeps working;
- with `WAYMARK_FETCH=on`, the sites you bookmark, on ports 80 and 443, or whatever port an address names.

When fetching, it never connects to private or local networks (see [fetching.md](fetching.md#safety-rules)). The sites see your server's IP address. Fetching needs **direct** outbound access: proxy settings are ignored for safety, so if your server must go through a proxy, set `WAYMARK_FETCH=off`.

## Adding people

WayMark is for you, or a few trusted people. To add someone:

1. Add their email to the **Allow** policy of the WayMark Access application (step 2).
2. In WayMark, open **Users**, enter the same email, and select **Add user**.

Without both steps, they can't sign in. See [operations.md](operations.md#managing-users) for admin rights, disabling users, and the command line for when you're locked out.

## Upgrading

1. **Back up first** (see below).
2. Get the new code and build a new image:

   ```sh
   git -C ~/waymark pull
   ~/waymark/deploy/build-image.sh
   ```

3. In your run folder, restart WayMark on the new image:

   ```sh
   docker compose up -d
   ```

   Compose sees that `waymark:local` changed and recreates the container; the `waymark-data` volume is kept.
4. Check that `docker compose logs waymark` shows "WayMark listening".

If the repository's `compose.yaml` or settings templates change in an update (the release notes or `git log deploy/` say so), copy the changes into your run folder's files by hand; your own `waymark.env` and `tunnel.env` are never overwritten.

WayMark updates its database automatically when it starts. The first start with history pruning also rewrites the database file once to let it shrink, which needs free disk space about the size of the file (see [operations.md](operations.md#tree-history-storage)). Your browsers' extensions are updated separately: rebuild and reload them (see [extension.md](extension.md#installing)).

## Backups and restoring

Everything WayMark stores is in the `waymark-data` volume: the database file `waymark.db`, plus `waymark.db-wal` and `waymark.db-shm` while it's running. Scheduled backups aren't built in yet, so back the volume up yourself.

Your backups are also your only long-term history: WayMark itself keeps bookmark versions for at most a year, and fewer as they age (see [history.md](history.md#how-long-history-is-kept)). To be able to go back further, keep older backups.

### Backing up

Stop WayMark for a few seconds, so the copy is consistent, then archive the volume:

```sh
cd /srv/waymark               # your run folder
docker compose stop waymark
docker run --rm -v waymark-data:/data:ro -v "$PWD":/backup busybox \
  tar czf /backup/waymark-$(date +%F).tar.gz -C /data .
docker compose start waymark
```

This writes `waymark-YYYY-MM-DD.tar.gz` in the current folder; copy it somewhere off the server. While WayMark is stopped, browsers can't sync, and they catch up at their next check.

Don't copy the database while WayMark is running: a copy taken mid-write can be inconsistent.

### Restoring

A restore replaces everything in the volume with the backup:

```sh
cd /srv/waymark               # your run folder
docker compose stop waymark
docker run --rm -v waymark-data:/data -v "$PWD":/backup busybox \
  sh -c 'rm -rf /data/* && tar xzf /backup/waymark-2026-12-31.tar.gz -C /data && chown -R 65532:65532 /data'
docker compose start waymark
```

**What your browsers do afterwards.** WayMark's history now ends at the backup's version, so each browser finds that the version it last synced is gone. At its next check, a browser whose bookmarks differ from the restored ones changes nothing and **asks you which to keep**: its popup says "WayMark's bookmarks were restored from a backup or reset since this browser last synced", and the toolbar icon shows **?**.
- **Use WayMark's bookmarks** saves the browser's current bookmarks as a snapshot in **History**, then replaces them with the restored ones.
- **Keep this browser's** makes the browser's bookmarks the new current version. The restored version stays in History.

A browser whose bookmarks already match the restored ones just carries on. Each browser asks separately, so you can keep one browser's bookmarks and let the others follow it.

This needs the extension from the same release as the server, or later: **update your extensions before restoring** (see [extension.md](extension.md#installing)). An older extension with no unsynced changes would take the restored bookmarks without asking.

## Rolling back

To go back to an earlier version of WayMark, back up first. If you built that version before, its image is still tagged with its commit: point `waymark:local` back at it and restart:

```sh
docker images waymark                # lists waymark:local and the commit tags
docker tag waymark:<commit> waymark:local
docker compose up -d                 # in your run folder
```

Otherwise check out the earlier code and build it:

```sh
git -C ~/waymark checkout <tag or commit>
~/waymark/deploy/build-image.sh
docker compose up -d                 # in your run folder
```

Old images take disk space; remove ones you no longer need with `docker rmi waymark:<commit>`.

WayMark only ever updates the database forward. Older versions ignore what they don't know about, with one important exception: versions from before Inbox-only device keys (database version 14) don't know about key access, so they would give **Inbox-only keys full access**. Before running such a version, revoke every Inbox-only key on each user's **Devices** page.

Versions from before history pruning (database version 16) would list pruned versions in History with no bookmarks, and fail to show or restore them. Nothing else is affected.

## Without Compose or a tunnel

### Plain `docker run`

Build the image, then run it, from your run folder:

```sh
~/waymark/deploy/build-image.sh
docker volume create waymark-data
docker run -d --name waymark --restart unless-stopped \
  --env-file waymark.env \
  -v waymark-data:/data \
  -p 127.0.0.1:8080:8080 \
  waymark:local
```

This publishes WayMark only on the server's loopback address. Point a tunnel or reverse proxy on the same machine at `http://127.0.0.1:8080`. You can check both groups of routes locally:

```sh
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/devices     # 401 (no Access token)
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/api/ext/me  # 401 (no device key)
```

### Publishing a port instead of a tunnel

Prefer the tunnel. If you publish a port to the internet instead, WayMark still refuses web requests without a valid Access token. But the extension API (`/api/ext/*`) can then be reached without going through Cloudflare, protected only by device keys. Put the host name behind Cloudflare's proxy (the orange cloud in DNS), so Access still applies to the web app, and serve it over HTTPS.

### A bind mount instead of a volume

The container runs as user 65532. If you mount a host folder at `/data` instead of using a named volume, make it writable for that user first:

```sh
sudo mkdir -p /srv/waymark && sudo chown 65532:65532 /srv/waymark
```

## Troubleshooting

| Symptom | Likely cause and fix |
|---|---|
| `docker compose up` says "pull access denied" or "No such image: waymark:local" | The image hasn't been built on this server yet: run `build-image.sh` (step 5) |
| `waymark` exits at start with `... is required` | A setting is missing from `waymark.env`. Add it and run `docker compose up -d` |
| It exits saying there's no enabled admin | Set `WAYMARK_ADMIN_EMAIL` to your email |
| "No WayMark account exists" (403) after signing in | You signed in to Access with a different email from `WAYMARK_ADMIN_EMAIL`, or the person hasn't been added on **Users**. Emails are matched ignoring case |
| Web pages show 503 | WayMark can't fetch Access's signing keys. Check `WAYMARK_ACCESS_TEAM_DOMAIN`, and that the server can reach `https://<team domain>/cdn-cgi/access/certs`. `docker compose logs waymark` shows the error |
| Web pages show 401 | The Access token doesn't match. Check that `WAYMARK_ACCESS_AUD` is the tag of the **WayMark** application, not the extension API bypass application |
| Cloudflare error 1033, or the tunnel shows **Down** | `cloudflared` isn't running, or the token is wrong: check `docker compose logs cloudflared` |
| Cloudflare error 502 | The tunnel can't reach WayMark. Check that the public host name's service is `HTTP` `waymark:8080` (or, with an existing tunnel, `localhost:8095` or `host.docker.internal:8095`), and that `docker compose ps` shows `waymark` running |
| The extension says the key wasn't accepted, or gets an HTML page | `curl https://waymark.example.com/api/ext/me` should answer `{"error":"unauthorized"}`. If it shows a sign-in page, fix the `api/ext/*` bypass (step 2) |
| Page titles never appear | `WAYMARK_FETCH` is `off`, or the server has no direct outbound access (see [fetching.md](fetching.md)) |

For locked-out admins, managing users and storage use, see [operations.md](operations.md).
