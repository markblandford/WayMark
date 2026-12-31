# Pages

Every web address you have bookmarked has a **page** in WayMark. That's where WayMark keeps what browsers don't: **notes** and **tags** now, with screenshots and highlights to come. All of it is searchable (see [search.md](search.md)). A page belongs to the *address*, not to a bookmark, so:
- **The same address bookmarked in two folders is one page.** Its view lists both folders.
- **Moving a bookmark** doesn't change its page.
- **Restoring an old version** in History never changes notes or tags.

Open **Pages** in the web view to see them. The sidebar lets you filter by **label** (your bookmark folders), tag and domain, and the filters combine (see [labels.md](labels.md)). The **search box** in the navigation bar finds pages by their titles, address, notes, tags, labels and fetched description, and combines with the same filters (see [search.md](search.md)).

## Which bookmarks have pages

Only ordinary web addresses (`http://` and `https://`) have pages. Bookmarklets, Firefox smart bookmarks (`place:`), browser-internal pages and files don't.

Addresses are compared after a light **normalisation**, so trivially different spellings share a page:
- The scheme and host are lowercased: `HTTPS://Go.Dev` is `https://go.dev`.
- Default ports are dropped: `:443` for https, `:80` for http.
- An empty path becomes `/`: `https://go.dev` is `https://go.dev/`.
- Known tracking parameters are removed: `utm_*`, `fbclid`, `gclid`, `msclkid` and similar.

Everything else is kept, because it can mean a different page:
- `#fragments`;
- other query parameters and their order;
- a trailing `/` on a longer path;
- `www.`;
- `http` versus `https`.

The server also fetches each page's own **title**, **description** and the site's **icon**, shown on the page and in the list (see [fetching.md](fetching.md)). Your bookmark's title stays the page's name, unless the bookmark has no real title.

Each page shows its **domain**: the registrable domain, such as `go.dev` for `pkg.go.dev`, or `bbc.co.uk` for `www.bbc.co.uk`. Where it differs, it also shows the exact host.

## Notes

Notes are **plain text**, up to 100,000 characters:
- **Line breaks are kept,** and text is shown exactly as typed. You can write Markdown, such as `**bold**` or lists, but it isn't formatted.
- **Web addresses** (`https://…`, `http://…`) become links.

## Tags

Tags are **optional**. Your bookmark folders already appear as labels (see [labels.md](labels.md)), and for most organising, that's enough. Tags are extra names that live only in WayMark: useful for things like "to read" or "for the course", where you don't want another copy of the bookmark in another folder. On a page, they're under **Tags (optional)**, below the notes.

Enter tags separated by commas, for example `reading, to do`:
- Tags are flat: no hierarchy.
- They're matched **ignoring case**: `Go` and `go` are the same tag. A tag keeps the spelling you first used. Case is only folded for the letters A–Z, so `Ä` and `ä` remain different tags.
- Spaces around tags are ignored, and each tag can be up to 100 characters.

On **Pages**, the **Tags** section appears once you've used a tag; select one to list only the pages with it.

## Editing in two places

You edit a page's note and tags on its page in WayMark; the browser extension's popup shows them, and its **Edit note** link opens that page (see [extension.md](extension.md#the-popup)). If the same page is open for editing in two places at once, for example two tabs or two computers, WayMark never lets one save silently replace the other:

- Every save remembers which version of the note and tags it started from.
- If they were saved somewhere else since, for example in another tab or on another computer, the save is **refused** with "changed elsewhere since you opened it".
- WayMark then shows the **current version**, and keeps your text in the form. Copy across what you need, merging the two by hand, and select **Save** again. That save goes through.

Changes to your bookmarks, fetched details and captures don't count as edits, so syncing never causes this.

## When a bookmark is removed

A page whose address is no longer bookmarked anywhere is:
- **kept in Removed if it has a note.** It leaves **Pages**, the Domains counts and search results, and waits in the **Removed** area, linked from the Pages sidebar as "Removed (N)".
- **deleted otherwise,** with its tags, capture (see [capture.md](capture.md)) and fetched details. Only a note keeps a page.

If you clear the note of a page that isn't bookmarked, it's deleted straight away.

### Removed

**Removed** lists these pages, most recently removed first, each with its note and when its bookmark was removed. Its own search box searches only removed pages. Nothing in Removed is ever deleted by itself.

For each page:
- **Bookmark again** saves the address to the WayMark Inbox (see [inbox.md](inbox.md)). The page is back in Pages straight away with its note and tags, and your browsers get the bookmark at their next sync. Bookmarking the address in a browser, or restoring a version in History that has it, does the same.
- **Delete** asks you to confirm, then deletes the page, its note and its tags. This can't be undone.

A removed page's own view says when its bookmark was removed and offers the same two actions. You can still edit its note there.
