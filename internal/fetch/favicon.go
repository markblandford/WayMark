package fetch

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"sort"
)

// Allowed icon types, detected from the bytes (never from the header).
// SVG is never accepted: it can contain scripts.
var iconTypes = map[string]bool{
	"image/png": true, "image/x-icon": true, "image/vnd.microsoft.icon": true,
	"image/gif": true, "image/jpeg": true,
}

// Favicon fetches the best icon for a page: its <link rel="icon"> candidates
// (PNG first, closest to 32 px), then /favicon.ico on the page's host. It
// returns the detected content type and the bytes.
func (c *Client) Favicon(ctx context.Context, page *url.URL, icons []Icon) (string, []byte, error) {
	cands := append([]Icon(nil), icons...)
	sort.SliceStable(cands, func(i, j int) bool { return iconRank(cands[i]) < iconRank(cands[j]) })
	var urls []string
	for _, ic := range cands {
		if ic.Type == "image/svg+xml" {
			continue
		}
		urls = append(urls, ic.URL)
	}
	urls = append(urls, (&url.URL{Scheme: page.Scheme, Host: page.Host, Path: "/favicon.ico"}).String())

	var lastErr error = refused("no icon")
	for _, u := range urls {
		ct, data, err := c.icon(ctx, u)
		if err == nil {
			return ct, data, nil
		}
		lastErr = err
	}
	return "", nil, lastErr
}

// iconRank orders candidates: PNG first, then by distance from 32 px.
func iconRank(ic Icon) int {
	r := 0
	if ic.Type != "image/png" {
		r += 1000
	}
	if ic.Size == 0 {
		return r + 500
	}
	d := ic.Size - 32
	if d < 0 {
		d = -d
	}
	return r + d
}

func (c *Client) icon(ctx context.Context, u string) (string, []byte, error) {
	resp, err := c.get(ctx, u, "image/png,image/x-icon,image/*;q=0.8")
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxIcon+1))
	if err != nil {
		return "", nil, failed("could not read the icon")
	}
	if len(data) > MaxIcon {
		return "", nil, refused("icon larger than %d bytes", MaxIcon)
	}
	ct := http.DetectContentType(data)
	if !iconTypes[ct] {
		return "", nil, refused("icon is not PNG, ICO, GIF or JPEG (%s)", ct)
	}
	return ct, data, nil
}
