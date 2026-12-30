# Capturing pages

The browser extension can keep a **capture** of a page: a small picture of what it looked like, and its main text. Captures make pages recognisable in WayMark and searchable by what they say (see [search.md](search.md)).

## Save page and Update page

Open the WayMark popup (the toolbar button) on any web page:
- **Save page** appears on a page you haven't bookmarked. It saves the address to the **WayMark Inbox** (see [inbox.md](inbox.md)) and captures it. The bookmark appears in this browser's WayMark Inbox folder a moment later, after a sync.
- **Update page** appears on a bookmarked page. It captures the page again, replacing its previous capture. If you bookmarked the page only moments ago, before the bookmark was sent to WayMark (that happens about 30 seconds after your last change), **Update page** syncs first, then captures.

Afterwards, **Open in WayMark** goes to the page. Capturing from the popup needs no permission prompt, because clicking the toolbar button gives the extension access to that one tab, at that moment. It works on any `http` or `https` page, including [ignored sites](ignored-sites.md): you asked for it. It isn't offered on browser pages (settings, new tab), local files or PDFs.

If the server can't be reached, **Save page** saves nothing. If the bookmark was saved but the capture failed, the popup says so; use **Update page** once the page is bookmarked.

## Automatic capture

In the extension's **Options**, under **Capture**, turn on **Capture bookmarked pages automatically**. It's off by default.

- **Turning it on** asks the browser for access to all sites ("Read and change all your data on all websites"). Automatic capture needs it to take pictures without a click. If you decline, the switch stays off.
- **While it's on,** a bookmarked page that has no capture yet is captured once, about a second and a half after you open it, while it's the visible tab. After that, only **Update page** captures it again.
- **Never captured automatically:**
  - pages in private windows;
  - pages on [ignored sites](ignored-sites.md);
  - pages that aren't bookmarked;
  - browser pages and files.
- **New bookmarks are captured on a later visit.** A page you open within about 30 seconds of bookmarking it isn't known to WayMark yet; it's captured the next time you open it.
- **Only bookmarked addresses are sent to WayMark.** The extension checks this browser's bookmarks first, and only then asks the server whether the page needs a capture. Other sites you visit are never sent.
- **Turning it off** gives the access back. Some browsers also remove access to your WayMark server when they do that. If so, the options page shows **Allow access to your WayMark server again**; select it to keep syncing.

## What's captured

| Part | Details |
|---|---|
| A picture | The visible part of the page, as a 500 px wide image for the page's view and a 160 px wide thumbnail for lists, made in the browser: the full-size screenshot never leaves it |
| The main text | The article or body text, found with Mozilla's Readability (the code behind Firefox's Reader View): menus, footers and sidebars are left out. Plain text, up to 200 KB. Pages without a recognisable article get no text |
| Title and excerpt | The tab's title and a short excerpt. They take the place of the title and description WayMark fetched (see [fetching.md](fetching.md)), so a page captured while you're logged in shows its real title rather than "Sign in" |
| When, and how | The date, and whether you saved it (**Saved by you**) or it was **Captured automatically** |

Pictures appear as small thumbnails beside pages in **Pages** and search results. A page's view shows the larger picture, with when and how it was captured. A page has one capture: a new one replaces it.

## Keeping pages

Captures don't keep a page: when you remove a page's last bookmark, its capture goes with it unless the page has a note (see [pages.md](pages.md#when-a-bookmark-is-removed)).

Adding a site to [Ignored sites](ignored-sites.md) removes its automatic captures; captures you saved stay.

## Storage

A capture takes about 20 to 40 KB for the two pictures, plus its text (an article is typically 5 to 50 KB). 5,000 captured pages take roughly 200 to 400 MB in the database, including the search index. See [operations.md](operations.md#capture-storage) to check how much yours use.
