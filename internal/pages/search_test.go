package pages

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/markblandford/waymark/internal/db"
)

func (f *fx) search(query string, filter ...Filter) []Result {
	f.t.Helper()
	var fl Filter
	if len(filter) > 0 {
		fl = filter[0]
	}
	fl.Query = query
	rs, err := f.store.Search(context.Background(), f.userID, fl, 0)
	if err != nil {
		f.t.Fatalf("search %q: %v", query, err)
	}
	return rs
}

func resultTitles(rs []Result) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.DisplayTitle())
	}
	return out
}

func wantTitles(t *testing.T, query string, rs []Result, want ...string) {
	t.Helper()
	got := resultTitles(rs)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("%q: got %q, want %q", query, got, want)
	}
}

func TestParseQuery(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ in, match, exclude string }{
		{`kube net`, `"kube"* AND "net"*`, ``},
		{`"go by example"`, `"go by example"`, ``},
		{`postgres -backups`, `("postgres"*) NOT ("backups"*)`, `"backups"*`},
		{`rust OR go`, `("rust"* OR "go"*)`, ``},
		{`a OR b OR c d`, `("a"* OR "b"* OR "c"*) AND "d"*`, ``},
		{`OR go`, `"OR"* AND "go"*`, ``},
		{`rust OR`, `"rust"* AND "OR"*`, ``},
		{`a OR -b`, `("a"* AND "OR"*) NOT ("b"*)`, `"b"*`},
		{`rust or go`, `"rust"* AND "or"* AND "go"*`, ``},
		{`go.dev`, `"go dev"*`, ``},
		{`-postgres -"x y"`, ``, `"postgres"* OR "x y"`},
		{`c++ (title:go) NEAR* "unclosed`, `"c"* AND "title go"* AND "NEAR"* AND "unclosed"`, ``},
		{`Café`, `"Café"*`, ``},
		{"marked", `"marked"*`, ``},
		{`  ... -  "" `, ``, ``},
		{``, ``, ``},
	} {
		q := ParseQuery(tt.in)
		if q.match != tt.match || q.exclude != tt.exclude {
			t.Errorf("%q: match %q exclude %q, want %q / %q", tt.in, q.match, q.exclude, tt.match, tt.exclude)
		}
	}
	long := ParseQuery(strings.Repeat("a", 600))
	if long.match != `"`+strings.Repeat("a", MaxQuery)+`"*` {
		t.Errorf("long query not cut to %d", MaxQuery)
	}
	if !ParseQuery(" ,. ").Empty() || ParseQuery("-x").Empty() || !ParseQuery("-x").OnlyExclusions() {
		t.Error("Empty/OnlyExclusions")
	}
}

// FuzzParseQuery checks that no input produces an expression SQLite rejects.
func FuzzParseQuery(f *testing.F) {
	for _, s := range []string{`kube net`, `"a b`, `-x OR y`, `c++ (title:go) NEAR*`, `a OR OR b`, `"" - -- "-"`, `^x {a b}:c`, ""} {
		f.Add(s)
	}
	d, err := db.Open(context.Background(), filepath.Join(f.TempDir(), "w.db"))
	if err != nil {
		f.Fatal(err)
	}
	defer d.Close()
	f.Fuzz(func(t *testing.T, s string) {
		q := ParseQuery(s)
		for _, m := range []string{q.match, q.exclude} {
			if m == "" {
				continue
			}
			var n int
			if err := d.QueryRow(`SELECT COUNT(*) FROM page_search WHERE page_search MATCH ?`, m).Scan(&n); err != nil {
				t.Fatalf("%q -> %q: %v", s, m, err)
			}
		}
	})
}

func TestSearch_Fields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID,
		bm("https://notes.example/", "Release notes"),
		bm("https://infra.example/", "Platform docs", "Toolbar", "Work", "Infra"),
		bm("https://other.example/", "Unrelated"))
	p, _ := f.byKey("https://notes.example/")
	f.saveCurrent(ctx, f.userID, p.ID, "the migration took four hours", nil)
	p, _ = f.byKey("https://infra.example/")
	f.store.RecordFetch(ctx, p.ID, Outcome{Status: "ok", Description: "Using Terraform at scale"}, f.store.now())
	wantTitles(t, "note", f.search("migration"), "Release notes")
	wantTitles(t, "label+description", f.search("infra terraform"), "Platform docs")
	wantTitles(t, "domain", f.search("infra.example"), "Platform docs")
	wantTitles(t, "url", f.search("notes.example"), "Release notes")
}

func TestSearch_KeptPage(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://hr.example/", "HR portal"))
	p, _ := f.byKey("https://hr.example/")
	f.saveCurrent(context.Background(), f.userID, p.ID, "salary review", nil)
	f.sync(f.userID)
	// The search box leaves removed pages out; searching Removed finds it.
	wantTitles(t, "default", f.search("salary"))
	rs := f.search("salary", Filter{Removed: true})
	wantTitles(t, "in Removed", rs, "HR portal")
	if len(rs) == 1 && rs[0].Bookmarked {
		t.Error("kept page shown as bookmarked")
	}
	if n, _ := f.store.CountSearch(context.Background(), f.userID, Filter{Query: "salary", Removed: true}); n != 1 {
		t.Errorf("count in Removed: %d", n)
	}
}

func TestSearch_ScopedToUser(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.other, bm("https://k8s.example/", "Kubernetes"))
	wantTitles(t, "other user's", f.search("kubernetes"))
	wantTitles(t, "other user's, excluding", f.search("-zzz"))
}

func TestSearch_Syntax(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID,
		bm("https://1.example/", "Kubernetes networking"), bm("https://2.example/", "Kubernetes storage"),
		bm("https://3.example/", "Go by example"), bm("https://4.example/", "Example of Go"),
		bm("https://5.example/", "Postgres backups"), bm("https://6.example/", "Postgres replication"),
		bm("https://7.example/", "Rust book"), bm("https://8.example/", "Go tour"), bm("https://9.example/", "Python docs"),
		bm("https://10.example/", "Café Running Club"))
	wantTitles(t, "every word, prefixes", f.search("kube net"), "Kubernetes networking")
	wantTitles(t, "phrase", f.search(`"go by example"`), "Go by example")
	wantTitles(t, "exclude", f.search("postgres -backups"), "Postgres replication")
	got := resultTitles(f.search("rust OR tour"))
	if len(got) != 2 || !strings.Contains(strings.Join(got, "|"), "Rust book") || !strings.Contains(strings.Join(got, "|"), "Go tour") {
		t.Errorf("either: %q", got)
	}
	wantTitles(t, "accents", f.search("cafe"), "Café Running Club")
	wantTitles(t, "case and prefix", f.search("RUN"), "Café Running Club")
	wantTitles(t, "no stemming", f.search("ran"))
}

func TestSearch_HostileInput(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://c.example/", "C title go"))
	for _, s := range []string{`c++ (title:go) NEAR* "unclosed`, `"`, `*`, `^go`, `NOT`, `AND OR NOT`, `title:`, `{a b}`, `NEAR(a b)`, `'; DROP TABLE pages; --`} {
		f.search(s) // fails the test on any error
	}
	wantTitles(t, "plain text", f.search(`c++ (title:go)`), "C title go")
}

func TestSearch_OnlyExclusions(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://p.example/", "Postgres backups"), bm("https://g.example/", "Go tour"))
	wantTitles(t, "-postgres", f.search("-postgres"), "Go tour")
}

func TestSearch_EmptyQuery(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://b.example/", "Beta"), bm("https://a.example/", "Alpha"))
	wantTitles(t, "spaces", f.search("   ...  "), "Alpha", "Beta")
}

func TestSearch_RankTitleOverNote(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://w.example/", "Weekly notes"), bm("https://t.example/", "Terraform modules"))
	p, _ := f.byKey("https://w.example/")
	f.saveCurrent(context.Background(), f.userID, p.ID, "Talked about terraform briefly, then lunch.", nil)
	wantTitles(t, "rank", f.search("terraform"), "Terraform modules", "Weekly notes")
}

func TestSearch_CombinedWithFilters(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://w.example/", "Kubernetes at work", "Toolbar", "Work"),
		bm("https://p.example/", "Kubernetes at home", "Toolbar", "Personal"))
	wantTitles(t, "label", f.search("kubernetes", Filter{Label: []string{"Work"}}), "Kubernetes at work")
	wantTitles(t, "domain", f.search("kubernetes", Filter{Domain: "p.example"}), "Kubernetes at home")
}

func TestHighlight(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ q, text, want string }{
		{"kube café", "Kubernetes at the Cafe <b>", "<mark>Kubernetes</mark> at the <mark>Cafe</mark> &lt;b&gt;"},
		{`"go by"`, "Go by example", "<mark>Go</mark> <mark>by</mark> example"},
		{"go -by", "Go by", "<mark>Go</mark> by"},
		{"mark", "fake mark <i>", "fake <mark>mark</mark> &lt;i&gt;"},
		{"", "<b>", "&lt;b&gt;"},
	} {
		if got := string(ParseQuery(tt.q).Highlight(tt.text)); got != tt.want {
			t.Errorf("%q on %q: %q, want %q", tt.q, tt.text, got, tt.want)
		}
	}
}

func TestSearch_NoteSnippet(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://n.example/", "Ops log"))
	p, _ := f.byKey("https://n.example/")
	note := strings.Repeat("Nothing much happened today. ", 20) + "It failed because the migration ran out of disk <script>alert(1)</script>. " + strings.Repeat("More filler text here. ", 20)
	f.saveCurrent(context.Background(), f.userID, p.ID, note, nil)
	rs := f.search("migration")
	if len(rs) != 1 || rs[0].Match.Snippet == nil {
		t.Fatalf("%+v", rs)
	}
	sn := rs[0].Match.Snippet
	h := string(sn.HTML)
	if sn.Field != "Note" || !strings.Contains(h, "<mark>migration</mark>") || !strings.Contains(h, "…") ||
		len(h) > 400 || strings.Contains(h, "<script") || !strings.Contains(h, "&lt;script&gt;") {
		t.Errorf("snippet %s: %s", sn.Field, h)
	}
	if string(rs[0].Match.Title) != "Ops log" {
		t.Errorf("title %q", rs[0].Match.Title)
	}
	// A title match shows no note snippet when nothing else matched.
	rs = f.search("ops")
	if len(rs) != 1 || rs[0].Match.Snippet != nil || string(rs[0].Match.Title) != "<mark>Ops</mark> log" {
		t.Errorf("title-only: %+v", rs)
	}
}
