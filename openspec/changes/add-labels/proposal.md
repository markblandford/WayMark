# Proposal

## Why

Folders are how you already organise bookmarks, in every browser. Labels bring that organisation into WayMark's Pages view: filter by folder, including sub-folders, and combine it with a domain or a tag. That's what native bookmark managers can't do across browsers. Browsing the tree folder by folder, and listing pages by domain, round out how you find things before search arrives in the next step.

## What Changes

- **Labels:** each page gets one label for every folder it's bookmarked in. The label is the folder path without the browser root (`Toolbar › Work › Go` becomes `Work › Go`), and it's stored as a list of folder names, so unusual folder titles can't be confused.
  - The same path under different roots is one label.
  - Bookmarks directly in a root have no label.
  - Labels are read-only: you change them by moving bookmarks in a browser.
- **Pages list:**
  - a sidebar with the **label tree** and page counts, where a label's count includes its sub-folders;
  - a **Tags** section only once you've used tags;
  - a link to **Domains**.
- **Combined filters:** one label (which includes its sub-folders), one tag, one domain and "not bookmarked" combine (all must match). Each active filter shows as a removable chip.
- **Domains page:** registrable domains with their page counts, each linking to the Pages list filtered by that domain.
- **Browse:** the current bookmark tree folder by folder, starting from the roots, showing a folder's direct contents. Bookmarks link to their pages.
- **Page view:** the labels are shown, and the Tags field moves below the notes as "Tags (optional)".
- **Existing pages** are rebuilt once at startup to gain their labels.
- Out of scope: search (step 3), capture (step 4), and editing labels from WayMark.

## Capabilities

### New Capabilities

- `labels`: folder-derived labels, the label list, label filtering, the Domains page, and browsing the tree.

### Modified Capabilities

- `pages`: "Pages list and filters" now combines a label, a tag, a domain and "not bookmarked", shows active filters as chips, and shows tags only once used.

## Impact

- **Code:**
  - migration `0007_labels.sql`: label segments on `page_locations`, plus a per-user sync-format marker;
  - `internal/pages` (labels, label tree, domains, combined filter);
  - `internal/tree` (`Roots` by path, used by Browse);
  - the `/pages` template, `/domains` and `/browse` pages, and nav.
- **No new dependencies.**
- **Docs:**
  - new `docs/labels.md`;
  - `docs/pages.md`: filters, and tags as optional;
  - `README.md` link.
