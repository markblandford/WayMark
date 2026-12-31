package pages

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestParseIgnoredSite(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"mybank.com":     "mybank.com",
		"  MyBank.COM  ": "mybank.com",
		"https://WWW.MyBank.com:443/login?next=/": "mybank.com",
		"www.mybank.com/accounts":                 "mybank.com",
		"mybank.com:8443":                         "mybank.com",
		"mybank.com.":                             "mybank.com",
		"mail.google.com":                         "mail.google.com",
		"www.com":                                 "www.com",
		"localhost":                               "localhost",
		"192.168.1.10":                            "192.168.1.10",
		"http://10.0.0.1:8080/x":                  "10.0.0.1",
		"xn--bcher-kva.example":                   "xn--bcher-kva.example",
		"a-b.c-d.example":                         "a-b.c-d.example",
	} {
		got, err := ParseIgnoredSite(in)
		if err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "   ", "not a site", "bücher.example", "-bad.com", "bad-.com", "a..b", "[::1]", "http://[::1]/", "ex_ample.com",
		strings.Repeat("a", 64) + ".com", strings.Repeat("a.", 127) + "com"} {
		if got, err := ParseIgnoredSite(in); err == nil {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}

func TestCovers(t *testing.T) {
	t.Parallel()
	cases := []struct {
		entry, host string
		want        bool
	}{
		{"mybank.com", "mybank.com", true},
		{"mybank.com", "www.mybank.com", true},
		{"mybank.com", "secure.mybank.com", true},
		{"mybank.com", "notmybank.com", false},
		{"mybank.com", "mybank.co.uk", false},
		{"mybank.com", "mybank.com.evil.example", false},
		{"mail.google.com", "mail.google.com", true},
		{"mail.google.com", "docs.google.com", false},
		{"mail.google.com", "google.com", false},
		{"com", "mybank.com", true},
		{"my_bank.com", "myxbank.com", false}, // no LIKE wildcards
	}
	f := newFx(t)
	var bms []Bookmark
	hosts := map[string]bool{}
	for _, c := range cases {
		if !hosts[c.host] {
			hosts[c.host] = true
			bms = append(bms, bm("https://"+c.host+"/", c.host))
		}
	}
	f.sync(f.userID, bms...)
	for _, c := range cases {
		if got := Covers(c.entry, c.host); got != c.want {
			t.Errorf("Go: Covers(%q, %q) = %v", c.entry, c.host, got)
		}
		f.db.Exec(`DELETE FROM ignored_sites`)
		f.db.Exec(`INSERT INTO ignored_sites (user_id, host, created_at) VALUES (?, ?, '')`, f.userID, c.entry)
		var n int
		if err := f.db.QueryRow(`SELECT COUNT(*) FROM pages p WHERE p.host = ? AND `+ignoredSQL, c.host).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if (n == 1) != c.want {
			t.Errorf("SQL: %q covers %q = %v", c.entry, c.host, n == 1)
		}
	}
}

func (f *fx) ignore(input string) IgnoreResult {
	f.t.Helper()
	r, err := f.store.IgnoreSite(context.Background(), f.userID, input)
	if err != nil {
		f.t.Fatalf("ignore %q: %v", input, err)
	}
	return r
}

func (f *fx) entries(userID int64) string {
	l, err := f.store.IgnoredSites(context.Background(), userID)
	if err != nil {
		f.t.Fatal(err)
	}
	var out []string
	for _, e := range l {
		out = append(out, fmt.Sprintf("%s:%d", e.Host, e.Pages))
	}
	return strings.Join(out, " ")
}

func TestIgnoreSite_Covered(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.ignore("google.com")
	for in, msg := range map[string]string{
		"mail.google.com": "mail.google.com is already covered by google.com.",
		"www.google.com":  "google.com is already on your ignore list.",
	} {
		_, err := f.store.IgnoreSite(context.Background(), f.userID, in)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Msg != msg {
			t.Errorf("%q: %v", in, err)
		}
	}
	if got := f.entries(f.userID); got != "google.com:0" {
		t.Errorf("entries %q", got)
	}
}

func TestIgnoreSite_ReplacesNarrower(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://mail.google.com/", "Mail"), bm("https://maps.google.com/", "Maps"))
	f.ignore("mail.google.com")
	f.ignore("docs.google.com")
	f.ignore("other.example")
	r := f.ignore("google.com")
	if strings.Join(r.Replaced, ",") != "docs.google.com,mail.google.com" || r.Pages != 2 {
		t.Errorf("%+v", r)
	}
	if got := f.entries(f.userID); got != "google.com:2 other.example:0" {
		t.Errorf("entries %q", got)
	}
}

func TestIgnoreSite_Limit(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	for i := range MaxIgnoredSites {
		f.db.Exec(`INSERT INTO ignored_sites (user_id, host, created_at) VALUES (?, ?, '')`, f.userID, fmt.Sprintf("s%d.example", i))
	}
	_, err := f.store.IgnoreSite(context.Background(), f.userID, "one-more.example")
	var ve *ValidationError
	if !errors.As(err, &ve) || !strings.Contains(ve.Msg, "at most 500") {
		t.Fatalf("got %v", err)
	}
	// Replacing narrower entries keeps the count, so that is allowed.
	f.db.Exec(`UPDATE ignored_sites SET host = 'a.wide.example' WHERE host = 's0.example'`)
	f.db.Exec(`UPDATE ignored_sites SET host = 'b.wide.example' WHERE host = 's1.example'`)
	if r := f.ignore("wide.example"); len(r.Replaced) != 2 {
		t.Errorf("%+v", r)
	}
}

func TestIgnoreSite_ClearsFetched(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://secure.mybank.com/login", "My bank", "Toolbar", "Money"), bm("https://other.example/", "Other"))
	p, _ := f.byKey("https://secure.mybank.com/login")
	o, _ := f.byKey("https://other.example/")
	f.saveCurrent(ctx, f.userID, p.ID, "account notes", []string{"finance"})
	now := time.Now()
	f.store.RecordFetch(ctx, p.ID, Outcome{Status: "ok", Title: "Sign in", Description: "Secure login"}, now)
	f.store.RecordFetch(ctx, o.ID, Outcome{Status: "ok", Title: "Other site"}, now)
	f.store.SaveIcon(ctx, f.userID, "secure.mybank.com", "image/png", []byte("x"), now)
	f.store.SaveIcon(ctx, f.userID, "other.example", "image/png", []byte("x"), now)
	sameKeys(t, "before", f.indexed(f.userID, "sign"), "https://secure.mybank.com/login")

	r := f.ignore("https://www.mybank.com/")
	if r.Host != "mybank.com" || r.Pages != 1 {
		t.Errorf("%+v", r)
	}
	got, _ := f.byKey("https://secure.mybank.com/login")
	if got.FetchedTitle != "" || got.Description != "" || got.HasIcon || !got.Ignored || got.FetchStatus != "pending" {
		t.Errorf("fetched details left: %+v", got)
	}
	if got.Title != "My bank" || got.Notes != "account notes" || strings.Join(got.Tags, ",") != "finance" || len(got.Labels) != 1 {
		t.Errorf("user content changed: %+v", got)
	}
	sameKeys(t, "search by fetched title", f.indexed(f.userID, "sign"))
	sameKeys(t, "search by note", f.indexed(f.userID, "account"), "https://secure.mybank.com/login")
	other, _ := f.byKey("https://other.example/")
	if other.FetchedTitle != "Other site" || !other.HasIcon || other.Ignored {
		t.Errorf("other site touched: %+v", other)
	}
}

func TestIgnoredSites_Scoped(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://mybank.com/", "Mine"))
	f.sync(f.other, bm("https://mybank.com/", "Theirs"))
	if _, err := f.store.IgnoreSite(ctx, f.other, "mybank.com"); err != nil {
		t.Fatal(err)
	}
	if got := f.entries(f.userID); got != "" {
		t.Errorf("user sees %q", got)
	}
	if ig, _ := f.store.IsIgnored(ctx, f.userID, "mybank.com"); ig {
		t.Error("other user's entry applies")
	}
	if p, _ := f.byKey("https://mybank.com/"); p.Ignored {
		t.Error("page marked ignored")
	}
	if err := f.store.UnignoreSite(ctx, f.userID, "mybank.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing another user's entry: %v", err)
	}
	// A page's stored host is accepted even when it is not plain ASCII.
	f.sync(f.userID, bm("https://bücher.example/", "Books"))
	pv, err := f.store.Preview(ctx, f.userID, "bücher.example")
	if err != nil || pv.Pages != 1 {
		t.Errorf("stored international host: %+v %v", pv, err)
	}
	if _, err := f.store.Preview(ctx, f.userID, "nichtda.exampleä"); err == nil {
		t.Error("unknown international name accepted")
	}
}
