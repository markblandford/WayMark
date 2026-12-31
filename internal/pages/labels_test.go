package pages

import (
	"context"
	"reflect"
	"sort"
	"testing"
)

func titles(ps []Page) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Title)
	}
	sort.Strings(out)
	return out
}

func labelFixture(t *testing.T) *fx {
	f := newFx(t)
	f.sync(f.userID,
		bm("https://go.dev/doc", "GoDoc", "Toolbar", "Work", "Go"),
		bm("https://go.dev/doc", "GoDoc", "Other bookmarks", "Reading"),
		bm("https://go.dev/blog", "GoBlog", "Toolbar", "Work"),
		bm("https://example.com/plan", "Plan", "Other bookmarks", "Work"),
		bm("https://shop.example/", "Shop", "Toolbar", "Workshop"),
		bm("https://go.dev/play", "Play", "Toolbar", "Personal"),
		bm("https://sep.example/", "Sep", "Toolbar", "A › B"),
		bm("https://nested.example/", "Nested", "Toolbar", "A", "B"),
		bm("https://root.example/", "Root", "Toolbar"),
	)
	return f
}

func TestList_LabelIncludesSubfolders(t *testing.T) {
	t.Parallel()
	f := labelFixture(t)
	if got := titles(f.list(Filter{Label: []string{"Work"}})); !reflect.DeepEqual(got, []string{"GoBlog", "GoDoc", "Plan"}) {
		t.Errorf("Work: %q", got)
	}
	if got := titles(f.list(Filter{Label: []string{"Work", "Go"}})); !reflect.DeepEqual(got, []string{"GoDoc"}) {
		t.Errorf("Work › Go: %q", got)
	}
}

func TestList_LabelExactSegments(t *testing.T) {
	t.Parallel()
	f := labelFixture(t)
	if got := titles(f.list(Filter{Label: []string{"A › B"}})); !reflect.DeepEqual(got, []string{"Sep"}) {
		t.Errorf("A › B: %q", got)
	}
	if got := titles(f.list(Filter{Label: []string{"A", "B"}})); !reflect.DeepEqual(got, []string{"Nested"}) {
		t.Errorf("A / B: %q", got)
	}
}

func TestList_CombinedFilters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := labelFixture(t)
	if got := titles(f.list(Filter{Label: []string{"Work"}, Domain: "go.dev"})); !reflect.DeepEqual(got, []string{"GoBlog", "GoDoc"}) {
		t.Errorf("Work + go.dev: %q", got)
	}
	doc, _ := f.byKey("https://go.dev/doc")
	f.saveCurrent(ctx, f.userID, doc.ID, "", []string{"Reading"})
	if got := titles(f.list(Filter{Label: []string{"Work"}, Domain: "go.dev", Tag: "reading"})); !reflect.DeepEqual(got, []string{"GoDoc"}) {
		t.Errorf("+ tag: %q", got)
	}
	if got := f.list(Filter{Label: []string{"Work"}, NotBookmarked: true}); len(got) != 0 {
		t.Errorf("+ not bookmarked: %+v", got)
	}
	// Labels are loaded per page, distinct and in tree order.
	full := f.list(Filter{Label: []string{"Work", "Go"}})
	if !reflect.DeepEqual(full[0].Labels, [][]string{{"Work", "Go"}, {"Reading"}}) {
		t.Errorf("labels %q", full[0].Labels)
	}
	got, _ := f.store.Get(ctx, f.userID, doc.ID)
	if len(got.Labels) != 2 {
		t.Errorf("Get labels %q", got.Labels)
	}
}

type flat struct {
	path  string
	count int
}

func flatten(ns []*LabelNode, prefix string) []flat {
	var out []flat
	for _, n := range ns {
		p := prefix + n.Name
		out = append(out, flat{p, n.Count})
		out = append(out, flatten(n.Children, p+"/")...)
	}
	return out
}

func TestLabelTree_CountsDistinctPagesIncludingSubfolders(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID,
		bm("https://1.example/", "1", "Toolbar", "Work"),
		bm("https://2.example/", "2", "Toolbar", "Work"),
		bm("https://2.example/", "2", "Toolbar", "Work", "Go"), // also labelled Work: counted once
		bm("https://3.example/", "3", "Toolbar", "Work", "Go"),
		bm("https://4.example/", "4", "Toolbar", "Work", "Go"),
	)
	tree, err := f.store.LabelTree(context.Background(), f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if got := flatten(tree, ""); !reflect.DeepEqual(got, []flat{{"Work", 4}, {"Work/Go", 3}}) {
		t.Errorf("%+v", got)
	}
	if !reflect.DeepEqual(tree[0].Children[0].Segments, []string{"Work", "Go"}) {
		t.Errorf("segments %q", tree[0].Children[0].Segments)
	}
}

func TestLabelTree_MergesRootsAndSortsByName(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID,
		bm("https://a.example/", "a", "Toolbar", "work"),
		bm("https://b.example/", "b", "Other bookmarks", "Zeta"),
		bm("https://c.example/", "c", "Other bookmarks", "work"),
		bm("https://d.example/", "d", "Mobile", "alpha"),
		bm("https://e.example/", "e", "Toolbar"),
	)
	tree, _ := f.store.LabelTree(context.Background(), f.userID)
	if got := flatten(tree, ""); !reflect.DeepEqual(got, []flat{{"alpha", 1}, {"work", 2}, {"Zeta", 1}}) {
		t.Errorf("%+v", got)
	}
}

func TestDomains_Counts(t *testing.T) {
	t.Parallel()
	f := labelFixture(t)
	ds, err := f.store.Domains(context.Background(), f.userID)
	if err != nil {
		t.Fatal(err)
	}
	want := []DomainCount{{"go.dev", 3}, {"example.com", 1}, {"nested.example", 1}, {"root.example", 1}, {"sep.example", 1}, {"shop.example", 1}}
	if !reflect.DeepEqual(ds, want) {
		t.Errorf("%+v", ds)
	}
}
