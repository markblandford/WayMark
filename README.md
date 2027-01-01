# WayMark

WayMark is a self-hosted bookmark manager that keeps your browsers' bookmarks in sync, and adds what built-in bookmarks lack: notes, tags, page snapshots and full-text search.

It works **with** the bookmarks already in your browser. You keep saving and organising them the way you always have, in Chrome, Edge, Brave, Vivaldi or Firefox; WayMark's extension keeps every browser in step and gives each bookmarked page a home on your own server. It's a replacement for xBrowserSync, and runs as one small container with a single SQLite file.

## Features

**Sync**
- **Two-way sync** of the toolbar, menu, other and mobile bookmarks across Chromium browsers and Firefox, using each browser's own bookmarks. Changes are sent about 3 seconds after you make them.
- **A safe first sync:** a new browser shows what's on both sides and lets you choose which to keep. When two browsers change at once, you choose again, and WayMark saves a snapshot before replacing anything.
- **History:** every change is kept as a version you can view and restore, plus snapshots taken before a browser's bookmarks were replaced.

**Your pages**
- **Notes and tags** for every bookmarked address, edited in the web app and shown in the extension's popup.
- **Page details:** WayMark fetches each page's title, description and site icon, with strict safety rules. **Ignored sites** are never contacted.
- **Page snapshots:** from the extension, save a small screenshot and the page's main text, which then becomes searchable.
- **Search** across titles, addresses, notes, tags, folder labels, descriptions and saved page text, from the web app or your browser's address bar (type `wm`).
- **Browse** by folder label or by site, and filter pages by both.
- **Removed:** pages whose bookmarks you deleted are kept only if they have a note, in a separate Removed area you can restore from.

**Saving from anywhere**
- **The WayMark Inbox:** a bookmark folder WayMark adds to, which your browsers pick up at their next sync. Save to it from the web app, a bookmarklet, the API, or a phone.
- **Android:** install WayMark from Chrome and share pages to it from any app.
- **iPhone and iPad:** a "Save to WayMark" Shortcut in the share sheet, using an Inbox-only key that can't read anything.

**Running it**
- **Self-hosted:** one container, one SQLite file, no other services. Your bookmarks never leave your server, except that, by default, WayMark fetches each bookmarked page's title, description and icon from the site itself (this can be turned off).
- **Sign-in through Cloudflare Access;** the extension and phones use revocable **device keys**, each Full or Inbox only.
- **For you, or a few trusted people:** every record belongs to a user, and admins manage users in the web app or from the command line.
- **Light and dark** to match your system, keyboard-friendly, and checked against WCAG 2.2 AA contrast.

## Getting started

1. **Deploy the server:** [docs/deploy.md](docs/deploy.md) walks through everything from Cloudflare Access to a running container with Docker Compose.
2. **Connect your browsers:** build and install the extension ([docs/extension.md](docs/extension.md)), then create a device key for each browser ([docs/devices.md](docs/devices.md)).
3. **Add your phone,** if you like: [Android](docs/android.md) or [iPhone and iPad](docs/ios.md).

The browser extension isn't in the browser stores yet: you build it from this repository and load it yourself.

## How it fits together

```
 Browsers with the                  Phones
 WayMark extension         (share sheet / Shortcut)
        |                             |
        |  device key                 |  Access sign-in (Android)
        |  /api/ext/*                 |  or Inbox-only key (iOS)
        v                             v
 +-------------------- Cloudflare ---------------------+
 |  Access: sign-in for the web app                    |
 |  bypass for /api/ext/* (WayMark checks device keys) |
 +--------------------------+--------------------------+
                            |  Cloudflare Tunnel
                            v
              +----------------------------+
              |  waymark container         |
              |  web app + extension API   |
              |  /data/waymark.db (SQLite) |
              +----------------------------+
```

## Documentation

**Setting up and running**
* [Deployment](docs/deploy.md): a complete setup with Docker Compose, Cloudflare Access and a tunnel; settings, upgrades, backups and troubleshooting
* [Operations](docs/operations.md): managing users, the recovery command line, and storage use
* [Device keys](docs/devices.md): keys for the browser extension and phones, Full or Inbox only

**Using WayMark**
* [Browser extension](docs/extension.md): installing the extension and syncing a browser's bookmarks
* [Pages](docs/pages.md): notes and tags for every bookmarked address
* [Search](docs/search.md): finding pages by title, address, notes, tags, labels and description
* [Labels, domains and browsing](docs/labels.md): filter pages by folder and site, and browse your bookmarks
* [Capturing pages](docs/capture.md): small screenshots and page text from the browser extension
* [Fetching page details](docs/fetching.md): titles, descriptions and site icons, and the safety rules
* [Ignored sites](docs/ignored-sites.md): sites WayMark never contacts on its own
* [WayMark Inbox](docs/inbox.md): saving bookmarks from the web app, a phone or a bookmarklet
* [WayMark on Android](docs/android.md): installing WayMark from Chrome and sharing pages to it
* [WayMark on iPhone and iPad](docs/ios.md): a Save to WayMark Shortcut with an Inbox-only key
* [Bookmark history](docs/history.md): viewing and restoring earlier versions of your bookmarks

**Developing**
* [Development](docs/development.md): building, running a dev build, the tests, and the look and feel
* [Sync API](docs/sync-api.md): the tree format and the extension API
* [Firefox checklist](docs/extension-firefox-checklist.md): manual extension checks in Firefox, run for every extension change

WayMark is written in Go (server) and TypeScript (extension), and built using spec-driven development with [OpenSpec](https://github.com/Fission-AI/openspec): the specs in `openspec/specs/` describe how it behaves.

## Licence

WayMark is released under the [MIT licence](LICENSE).

It includes third-party code under its own licences:
- [Open Props](https://open-props.style) design tokens (`internal/web/static/open-props.css`), MIT;
- [Lucide](https://lucide.dev) icons (`internal/web/static/icons.svg`), ISC;
- Mozilla's [Readability](https://github.com/mozilla/readability), bundled into the browser extension with its licence (`vendor/Readability.LICENSE.md`), Apache-2.0.
