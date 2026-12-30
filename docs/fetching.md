# Fetching page details

For every page (see [pages.md](pages.md)), the WayMark server fetches a short public summary from the site itself:
- **the page's title:** its `<title>`, or `og:title`;
- **its description:** the `description` meta tag, or `og:description`;
- **the site's icon (favicon).**

This makes pages easier to recognise and, with search, easier to find. Your browsers' extensions need no extra permissions for it.

## When pages are fetched

- **New pages** are fetched in the background shortly after a bookmark first appears, from any browser, the Inbox or a restore.
- **Existing pages** are fetched gradually after you upgrade. At most 2 requests a second are made in total, so a few thousand pages take some tens of minutes.
- **Each page is fetched once.** To refresh it, open the page and select **Fetch again**.
- **Ignored sites are never fetched.** Add sites you don't want WayMark to contact, such as your bank or webmail, to **Ignored sites** (see [ignored-sites.md](ignored-sites.md)). Adding a site also removes what was already fetched from it.
- **Failures:**
  - if a site is down or slow (a server error or timeout), WayMark tries again after about 10 minutes, then after about 100 minutes, and then gives up;
  - if a site refuses (for example "404 Not Found"), or the address isn't a normal web page, it isn't retried.

  The page shows the reason under **From the page**.

**Your bookmark's title always comes first.** The fetched title appears under **From the page**, and it's used as the page's name only when the bookmark has no real title, for example when it was saved with just its address.

**Icons** are fetched once per site and shown next to pages in the lists. They're served by your WayMark server, so sites don't see when you open your page lists. Only PNG, ICO, GIF and JPEG icons are kept (SVG icons can contain scripts), up to 100 KB.

Fetched details don't keep a page alive: when you remove the last bookmark of a page without notes or tags, its fetched details go with it.

## Safety rules

The server only fetches ordinary web addresses (`http://` and `https://`), and **never connects to private or local networks**: `127.0.0.1`, `localhost`, `10.x`, `192.168.x`, `172.16–31.x`, link-local addresses such as `169.254.169.254`, IPv6 local ranges and similar. The check is made on the address actually being connected to, after any name lookup, and again for every redirect. So a bookmark of your router or an intranet page is never fetched; it shows "refused: the address is in a private or local network".

Other limits:
- at most 5 redirects;
- 10 seconds per request;
- 1 MiB of HTML, read only up to the end of the page's `<head>`;
- one request at a time per site;
- 2 requests a second overall.

Requests identify themselves as `WayMark/1 (self-hosted bookmark manager)`.

## Turning it off

Set `WAYMARK_FETCH=off` and restart (see [deploy.md](deploy.md#configuration)). The server then makes no requests to bookmarked sites:
- pages keep only their bookmark titles;
- untitled Inbox saves keep their address as title;
- **Fetch again** is hidden.

Pages already fetched keep their details.

## Limits

- **Only UTF-8 pages** are read correctly. Titles from pages in older character sets may show "�".
- **WayMark sees what a logged-out visitor sees.** Pages behind a login usually give the login page's title, or nothing. Ignore such sites to keep those titles out (see [ignored-sites.md](ignored-sites.md)).
- **The page text itself** isn't fetched or searched yet.
- **HTTP proxy settings (`HTTP_PROXY`, `HTTPS_PROXY`) are ignored on purpose:** a proxy would connect on WayMark's behalf, bypassing the private-network check. A server that can only reach the internet through a proxy can't fetch page details, and every page shows "could not connect". Turn fetching off in that case.
