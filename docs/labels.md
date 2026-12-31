# Labels, domains and browsing

Your bookmark folders are how you already organise things in every browser. WayMark reads them back as **labels** on your pages, so you can filter by folder, combine that with a site or a tag, and browse the tree, across all your browsers' bookmarks at once.

## Labels come from folders

A page gets one label for every folder it's bookmarked in. The label is the folder path **without** the browser's top-level folder:

| Bookmark | Label |
|---|---|
| Toolbar › Work › Go › *go.dev/doc* | `Work › Go` |
| Other bookmarks › Reading › *go.dev/doc* | `Reading` |
| Toolbar › *news.example* (directly on the toolbar) | none |

- **Bookmarking an address in two folders** gives its page both labels. It's still one page, with one set of notes.
- **The same folder path under different top-level folders is one label:** `Work` in the Toolbar and `Work` in Other bookmarks are both `Work`. The page view's **Bookmarked in** line still shows exactly where each bookmark is.
- **Labels are read-only in WayMark.** Change them by moving or copying bookmarks in a browser; WayMark updates at the next sync.
- **Folder names are compared exactly,** so a folder called `A › B` is not the same as a folder `B` inside `A`.

## Filtering on Pages

The **Pages** sidebar shows your labels as a tree. Each label shows how many pages have it or a label inside it. Open a folder to see its sub-folders.

- **Selecting a label** lists every page with that label **or any label inside it.** `Work` includes `Work › Go`, but not `Workshop`.
- **Filters combine:** one label, one tag and one domain. A page must match all of them. Pages whose bookmarks were removed aren't listed here: see **Removed** ([pages.md](pages.md#removed)). Choosing a label keeps your current domain filter, and so on.
- **Each active filter appears as a chip** at the top, such as "Label: Work ✕". Select it to remove just that filter, or **Clear all**.

The **Tags** section only appears once you've tagged a page. Tags are optional: extra names that live only in WayMark (see [pages.md](pages.md#tags)).

## Domains

**Domains**, linked from the Pages sidebar, lists the sites your bookmarked pages are on, most pages first (removed pages aren't counted). Subdomains are grouped under their registrable domain: `pkg.go.dev` counts as `go.dev`, and `www.bbc.co.uk` as `bbc.co.uk`. Select a domain to list its pages; you can add a label on top of that. **Ignore** next to a domain stops WayMark contacting it (see [ignored-sites.md](ignored-sites.md)).

## Browse

**Browse** shows your current bookmarks folder by folder, as in a file manager:
- It starts at the top-level folders (Toolbar, Menu if you use it, Other bookmarks, Mobile), each with its number of items.
- A folder shows its **direct** contents in order: sub-folders, bookmarks and separators.
- A bookmark links to its page in WayMark, and its address opens the site. Bookmarklets and browser-internal addresses are shown as text.

Browse addresses (like `/browse/toolbar/0/3`) point at positions in your *current* bookmarks. After the tree changes, an old address may no longer exist; you'll get a "not in your current bookmarks" page with a link back to the start.
