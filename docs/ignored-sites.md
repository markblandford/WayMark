# Ignored sites

Some sites you bookmark are ones WayMark shouldn't contact on its own: your bank, webmail, or tools behind a login, where fetching only gets a "Sign in" page. Add them to **Ignored sites**, and WayMark leaves them alone.

**What ignoring a site does:**
- **No background fetch.** WayMark doesn't fetch the title, description or icon of its pages (see [fetching.md](fetching.md)). The page shows "Not fetched: on your ignore list", and **Fetch again** isn't offered.
- **No Inbox wait.** Saving one of its pages to the Inbox without a title keeps the address as the title, straight away (see [inbox.md](inbox.md)).
- **No automatic capture** by the browser extension (see [capture.md](capture.md)). You can still capture a page with **Save page** or **Update page**.
- **It removes what was already fetched.** The fetched titles, descriptions, the site's icons and automatic captures go when you add the site, and search stops finding pages by them. Your bookmark titles, notes, tags, labels and the captures you saved stay as they are.

It doesn't remove bookmarks or pages, and doesn't stop you opening the site. The list is yours alone, and shared by all your browsers.

## What an entry covers

An entry covers its site and **every site below it**:

| Entry | Covers | Doesn't cover |
|---|---|---|
| `mybank.com` | `mybank.com`, `www.mybank.com`, `secure.mybank.com` | `notmybank.com`, `mybank.co.uk` |
| `mail.google.com` | `mail.google.com` | `docs.google.com`, `google.com` |

You can type a site's name or paste any address from it: `https://www.mybank.com/login?next=/` becomes `mybank.com`. The scheme, path, port and a leading `www.` are dropped, and case doesn't matter.

## Adding and removing

Open **Ignored sites** from the Pages sidebar or the Domains page. Enter a site and select **Ignore**. The page confirms how many of your pages it covers.

Or ignore a site where you notice it:
- **On a page's view:** below **From the page**, select **Ignore** followed by the page's site (for example `secure.mybank.com`) or its whole domain (`mybank.com`).
- **On Domains:** select **Ignore** next to a domain.

These shortcuts first show what they'll do ("Ignore mybank.com? It covers 3 of your pages."), and change nothing until you confirm.

To stop ignoring a site, select **Remove** next to it on **Ignored sites**. Its pages are then fetched again, as if new.

## Rules

- **An entry that's already covered is refused.** With `google.com` on the list, adding `mail.google.com` says "mail.google.com is already covered by google.com".
- **A wider entry replaces narrower ones.** Adding `google.com` when `mail.google.com` and `docs.google.com` are listed replaces both, and says so.
- **Up to 500 sites.**
- **Names you type must be plain host names:** letters, digits, hyphens and dots, or an IPv4 address. For a site with an international name, such as `bücher.example`, use the **Ignore** link on Domains or the page's view, which uses the name exactly as WayMark stores it. Or type its `xn--` form.
