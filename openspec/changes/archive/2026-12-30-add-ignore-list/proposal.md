# Proposal

## Why

The server fetches every bookmarked page, including ones you'd rather it didn't:
- login-walled sites, which give a misleading "Sign in" title;
- banking, webmail and intranet tools that you'd rather WayMark never contacted.

Automatic capture by the extension, which is next, raises the same question with more at stake: screenshots and page text. One list of ignored sites, kept in WayMark and shared by all browsers, answers it for both.

## What Changes

- **A per-user list of ignored sites.**
  - An entry covers its host and every host below it: `mybank.com` covers `www.mybank.com` and `secure.mybank.com`, but `mail.google.com` doesn't cover `docs.google.com`.
  - Entries are stored lower-cased, without a scheme, path, port or leading `www.`, so pasting a URL works.
  - Limits: up to 500 entries. An entry already covered by another is refused. A new entry that covers existing ones replaces them.
- **Ignored sites are never contacted automatically.**
  - The background fetcher skips their pages.
  - An untitled Inbox save for one keeps its address as the title, without waiting.
  - **Fetch again** is replaced by a note linking to the list.
  - Automatic capture will honour the list in the capture change.
- **Adding a site removes what was fetched for it:** the fetched titles, descriptions and the site's icons. Its pages show "Not fetched: on your ignore list". Bookmark titles, notes and tags are untouched, and search updates straight away.
- **Removing a site queues its pages to be fetched again.**
- **Managing the list:**
  - an **Ignored sites** page (`/ignored`), with an add box and a **Remove** button per entry, linked from the Pages sidebar and the Domains page;
  - an **Ignore** shortcut on a page's view (for its host or its registrable domain) and on the Domains page.

  Every shortcut confirms first and says how many pages are affected.

Out of scope:
- automatic capture (the next change), and any extension API for the list;
- wildcard patterns;
- ignoring sites for manual actions such as a click-capture.

## Capabilities

### New Capabilities

- `ignored-sites`: the per-user list of ignored sites:
  - entry rules and matching;
  - adding and removing, with their effect on fetched details;
  - the list page and shortcuts.

### Modified Capabilities

- `page-fetch`:
  - "Fetch details for new pages": skips ignored sites;
  - "Fetch again on request": not offered for ignored sites.
- `tree-inbox`: "Inbox input rules". An untitled save for an ignored site isn't fetched; its address becomes the title.

## Impact

- **Database:** migration `0010` adds `ignored_sites (user_id, host)`.
- **`internal/pages`:**
  - list storage, plus a matching helper (also used as an SQL condition);
  - the fetch queue skips ignored pages;
  - adding clears fetched details and icons and re-indexes search for the affected pages;
  - removing re-queues them.
- **`internal/web`:**
  - the `/ignored` page and its add, remove and confirm handlers;
  - shortcuts on the page view and the Domains page;
  - the Inbox title skip;
  - templates.
- **`cmd/waymark`:** removing an entry nudges the worker.
- **Docs:**
  - new `docs/ignored-sites.md`;
  - `docs/fetching.md`, `docs/inbox.md`, `docs/labels.md` (Domains);
  - a `README.md` link.
- **No extension changes.**
