package fetch

import (
	"context"
	"io"
	"mime"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	MaxTitle       = 1_000
	MaxDescription = 2_000
)

// Details are what is read from a page's head.
type Details struct {
	Title       string
	Description string
	Icons       []Icon   // candidate icons from <link rel=icon>, resolved
	FinalURL    *url.URL // after redirects
}

// Icon is a <link rel="icon"> candidate.
type Icon struct {
	URL  string
	Type string // the type attribute, if any
	Size int    // the largest of its sizes attribute, 0 if unknown
}

// Page fetches an http(s) page and reads its head. Non-HTML responses are
// refused (not retried).
func (c *Client) Page(ctx context.Context, raw string) (Details, error) {
	resp, err := c.get(ctx, raw, "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1")
	if err != nil {
		return Details{}, err
	}
	defer resp.Body.Close()
	mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mt != "text/html" && mt != "application/xhtml+xml" {
		return Details{FinalURL: resp.Request.URL}, refused("not an HTML page (%s)", orUnknown(mt))
	}
	d := ParseHead(io.LimitReader(resp.Body, MaxHTML), resp.Request.URL)
	d.FinalURL = resp.Request.URL
	return d, nil
}

// Title fetches only a page's title (for Inbox saves).
func (c *Client) Title(ctx context.Context, raw string) (string, error) {
	d, err := c.Page(ctx, raw)
	return d.Title, err
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown type"
	}
	return s
}

// ParseHead reads <title>, the description and icon links from HTML,
// stopping at <body> or </head>. og:title and og:description are used when
// the plain ones are missing. base resolves relative icon links.
func ParseHead(r io.Reader, base *url.URL) Details {
	z := html.NewTokenizer(r)
	var d Details
	var ogTitle, ogDesc string
	inTitle := false
	var title strings.Builder
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken: // end of input or of the size limit
			return finish(d, title.String(), ogTitle, ogDesc)
		case html.TextToken:
			if inTitle {
				title.Write(z.Text())
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			switch atom.Lookup(name) {
			case atom.Title:
				inTitle = false
			case atom.Head:
				return finish(d, title.String(), ogTitle, ogDesc)
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := map[string]string{}
			for hasAttr {
				var k, v []byte
				k, v, hasAttr = z.TagAttr()
				attrs[strings.ToLower(string(k))] = string(v)
			}
			switch atom.Lookup(name) {
			case atom.Body:
				return finish(d, title.String(), ogTitle, ogDesc)
			case atom.Title:
				if title.Len() == 0 {
					inTitle = tt == html.StartTagToken
				}
			case atom.Meta:
				content := attrs["content"]
				switch {
				case strings.EqualFold(attrs["name"], "description") && d.Description == "":
					d.Description = content
				case strings.EqualFold(attrs["property"], "og:title") && ogTitle == "":
					ogTitle = content
				case strings.EqualFold(attrs["property"], "og:description") && ogDesc == "":
					ogDesc = content
				}
			case atom.Link:
				if isIconRel(attrs["rel"]) && attrs["href"] != "" {
					if u, err := base.Parse(attrs["href"]); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
						d.Icons = append(d.Icons, Icon{URL: u.String(), Type: strings.ToLower(attrs["type"]), Size: largestSize(attrs["sizes"])})
					}
				}
			}
		}
	}
}

func isIconRel(rel string) bool {
	for _, r := range strings.Fields(strings.ToLower(rel)) {
		if r == "icon" {
			return true // "icon" and "shortcut icon"
		}
	}
	return false
}

func largestSize(sizes string) int {
	best := 0
	for _, s := range strings.Fields(strings.ToLower(sizes)) {
		w, _, ok := strings.Cut(s, "x")
		if n, err := strconv.Atoi(w); ok && err == nil && n > best {
			best = n
		}
	}
	return best
}

func finish(d Details, title, ogTitle, ogDesc string) Details {
	d.Title = clean(title, MaxTitle)
	if d.Title == "" {
		d.Title = clean(ogTitle, MaxTitle)
	}
	d.Description = clean(d.Description, MaxDescription)
	if d.Description == "" {
		d.Description = clean(ogDesc, MaxDescription)
	}
	return d
}

// clean collapses whitespace, replaces invalid UTF-8 and cuts to max runes.
func clean(s string, max int) string {
	s = strings.ToValidUTF8(s, "�")
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > max {
		r := []rune(s)
		s = strings.TrimSpace(string(r[:max-1])) + "…"
	}
	return s
}
