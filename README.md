# WayMark

## About

WayMark is a self-hosted bookmark manager that keeps your bookmarks in sync across browsers.
It works with the bookmarks already built into your browser, so you can keep saving and organising them the way you always have.
Behind the scenes, WayMark adds what native bookmarks lack:

* notes
* tags
* page screenshots
* Highlights
* smarter search

It runs on your own server, so your bookmarks stay under your control.

WayMark is written in Go and built using spec-driven development with [OpenSpec](https://github.com/Fission-AI/openspec).

## Documentation

* [Development](docs/development.md): building, running a dev build, and running the tests
* [Deployment](docs/deploy.md): configuration, Cloudflare Access setup, and running the container
* [Operations](docs/operations.md): managing users and the recovery CLI
* [Device keys](docs/devices.md): connecting the browser extension and other clients
* [Browser extension](docs/extension.md): installing the extension and syncing a browser's bookmarks
* [Pages](docs/pages.md): notes and tags for every bookmarked address
* [Search](docs/search.md): finding pages by title, address, notes, tags, labels and description
* [Fetching page details](docs/fetching.md): titles, descriptions and site icons, and the safety rules
* [Ignored sites](docs/ignored-sites.md): sites WayMark never contacts on its own
* [Capturing pages](docs/capture.md): small screenshots and page text from the browser extension
* [Labels, domains and browsing](docs/labels.md): filter pages by folder and site, and browse your bookmarks
* [WayMark Inbox](docs/inbox.md): saving bookmarks from the web view, a phone or a bookmarklet
* [WayMark on Android](docs/android.md): installing WayMark from Chrome and sharing pages to it
* [WayMark on iPhone and iPad](docs/ios.md): a Save to WayMark Shortcut with an Inbox-only key
* [Bookmark history](docs/history.md): viewing and restoring earlier versions of your bookmarks
* [Sync API](docs/sync-api.md): the tree format and the pull/push API used by the extension
* [Firefox checklist](docs/extension-firefox-checklist.md): manual extension checks in Firefox, run for every extension change
