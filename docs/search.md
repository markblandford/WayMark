# Search

Every page in WayMark has a **search box** in the navigation bar. Type and press **Enter** to see matching pages. Press **/** anywhere outside a text field to jump to the box.

Search looks at everything WayMark knows about a page:

| What | Example |
|---|---|
| Your bookmark's title, and the title fetched from the page | `Kubernetes networking` |
| The address, the site and its domain | `go.dev`, `github` |
| Your notes and tags | `migration`, `postgres` |
| Labels: the folders the page is bookmarked in | `infra` finds pages in "Work › Infra" |
| The description fetched from the page (see [fetching.md](fetching.md)) | `terraform` |
| A capture's title, excerpt and the page's main text (see [capture.md](capture.md)) | `"write-ahead log"` |

Pages that are no longer bookmarked but kept for their notes live in **Removed** (see [pages.md](pages.md#removed)) and aren't in the results. When some of them match, the results end with **Also N matches in Removed**, which shows them there. The address bar's `wm` suggestions and the search API leave them out.

## What you can type

| You type | Finds pages that… |
|---|---|
| `kube net` | contain **every** word. Each also matches the start of longer words: `kube` finds "Kubernetes" |
| `"go by example"` | contain the exact phrase |
| `postgres -backups` | contain "postgres" but **not** "backups" |
| `-archive` | don't contain "archive" |
| `rust OR go` | contain either word (write `OR` in capitals) |

- **Case and accents don't matter:** `cafe` finds "Café".
- **Words are matched as written, by their start.** `run` finds "Running", but `ran` doesn't. There's no matching of other forms of a word, and no correction of typos.
- **Punctuation separates words.** `go.dev` searches for "go" followed by "dev", and `c++` searches for "c".
- **Nothing you type is an error.** Other symbols are ignored, and an unclosed quote runs to the end. Queries over 500 characters are cut.

## Results

- **Most relevant first.** A word in the title or a tag counts most, then labels and the domain, then the description, then notes, captured page text and the address.
- **Matching words are highlighted** in the title and description.
- **A snippet shows other matches.** When the search also matches a tag, a label, a note, a capture's page text or the address, one short extract is shown, such as "Note: …the **migration** ran out of disk…" or "Page text: …the planner chose a **sequential** scan…".

The search shows as a **Search** chip above the list, and combines with the other filters: a label, a tag and a domain (see [labels.md](labels.md)). For example, search `kubernetes` and then select the label "Work" in the sidebar. A new search from the box on the Pages list keeps the other filters. Remove the Search chip to go back to the filtered list in title order.

## Limits

- **A page's own text is searched only once it's captured** (see [capture.md](capture.md)). WayMark doesn't fetch page text itself.
- **Results update straight away** when bookmarks sync or you save notes or tags. Fetched descriptions count once they've been fetched.

## From other clients

- **From the address bar:** with the browser extension, type `wm` and a space in the address bar to get WayMark suggestions as you type (see [extension.md](extension.md#search-from-the-address-bar)).
- **Through the API:** device keys can search with [`GET /api/ext/search`](sync-api.md#search-get-apiextsearch).
