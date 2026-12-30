package tree

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// body builds a push body with the given toolbar JSON and empty other roots.
func body(toolbar string) string {
	return `{"base":1,"roots":{"toolbar":` + toolbar + `,"menu":[],"other":[],"mobile":[]}}`
}

func nested(depth int) string {
	s := `{"type":"bookmark","title":"leaf","url":"https://example.com/"}`
	for range depth {
		s = `{"type":"folder","title":"f","children":[` + s + `]}`
	}
	return "[" + s + "]"
}

func manyNodes(n int) string {
	var b strings.Builder
	b.WriteString("[")
	for i := range n {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"type":"separator"}`)
	}
	b.WriteString("]")
	return b.String()
}

func TestValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		body    string
		wantErr string // "" means valid
	}{
		{"valid tree", body(`[{"type":"folder","title":"Work","added":"2025-03-01T10:00:00Z","children":[
			{"type":"bookmark","title":"Go","url":"https://go.dev/"},{"type":"separator"}]}]`), ""},
		{"unknown root", `{"roots":{"bookmarks_bar":[],"toolbar":[],"menu":[],"other":[],"mobile":[]}}`, `unknown root "bookmarks_bar"`},
		{"missing root", `{"roots":{"toolbar":[],"menu":[],"other":[]}}`, `missing root "mobile"`},
		{"missing roots", `{"base":1}`, `missing "roots"`},
		{"unknown node type", body(`[{"type":"query","title":"q"}]`), `toolbar[0]: unknown node type "query"`},
		{"unknown field", body(`[{"type":"bookmark","title":"x","url":"https://x/","id":"7"}]`), `unknown field "id"`},
		{"bookmark without URL", body(`[{"type":"bookmark","title":"x","url":"  "}]`), "toolbar[0]: bookmark has no url"},
		{"nested path in error", body(`[{"type":"folder","title":"a","children":[{"type":"separator"},{"type":"bookmark","title":"x"}]}]`), "toolbar[0].children[1]: bookmark has no url"},
		{"folder with URL", body(`[{"type":"folder","title":"x","url":"https://x/"}]`), "folder has a url"},
		{"bookmark with children", body(`[{"type":"bookmark","title":"x","url":"https://x/","children":[]}]`), "bookmark has children"},
		{"separator with title", body(`[{"type":"separator","title":"x"}]`), "separator has fields"},
		{"100,001 nodes", body(manyNodes(MaxNodes + 1)), "more than 100000 nodes"},
		{"100,000 nodes", body(manyNodes(MaxNodes)), ""},
		{"depth 25 accepted", body(nested(MaxDepth)), ""},
		{"depth 26", body(nested(MaxDepth + 1)), "nested deeper than 25 levels"},
		{"long title", body(`[{"type":"bookmark","title":"` + strings.Repeat("é", MaxTitle+1) + `","url":"https://x/"}]`), "title longer than 1000"},
		{"long URL", body(`[{"type":"bookmark","title":"x","url":"https://x/` + strings.Repeat("a", MaxURL) + `"}]`), "url longer than 65536"},
		{"javascript: URL kept", body(`[{"type":"bookmark","title":"bm","url":"javascript:alert(1)"}]`), ""},
		{"negative base", `{"base":-1,"roots":{"toolbar":[],"menu":[],"other":[],"mobile":[]}}`, "must not be negative"},
		{"not JSON", `{"roots":`, "invalid JSON"},
		{"trailing data", body(`[]`) + `{}`, "unexpected data"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DecodePush(strings.NewReader(tt.body))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("got %v (%T), want *ValidationError", err, err)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestDecodePush_JavascriptURLUnchanged(t *testing.T) {
	t.Parallel()
	p, err := DecodePush(strings.NewReader(body(`[{"type":"bookmark","title":"bm","url":"javascript:alert(1)"}]`)))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := Decode(p.Roots.Canonical())
	if got.Toolbar[0].URL != "javascript:alert(1)" {
		t.Errorf("url = %q", got.Toolbar[0].URL)
	}
}

const sample = `{"toolbar":[
  {"type":"folder","title":"Work","added":"2025-03-01T11:00:00+01:00","children":[
    {"type":"bookmark","title":"Go","url":"https://go.dev/","added":"2025-03-01T10:00:05Z"},
    {"type":"separator"},
    {"type":"folder","title":"","children":[]},
    {"type":"bookmark","title":"","url":"https://example.com/#x"}
  ]}],
 "menu":[{"type":"bookmark","title":"Menu item","url":"https://menu.example/"}],
 "other":[],
 "mobile":[{"type":"folder","title":"Empty"}]}`

func decodeRoots(t *testing.T, s string) Roots {
	t.Helper()
	r, err := Decode([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCanonical_SameTreeSameHash(t *testing.T) {
	t.Parallel()
	a := decodeRoots(t, sample)
	// Same tree: different whitespace, key order and time zone for the same instant.
	b := decodeRoots(t, `{"mobile":[{"title":"Empty","type":"folder","children":[]}],"other":[],
		"menu":[{"url":"https://menu.example/","title":"Menu item","type":"bookmark"}],
		"toolbar":[{"children":[{"added":"2025-03-01T10:00:05Z","url":"https://go.dev/","title":"Go","type":"bookmark"},
		{"type":"separator"},{"type":"folder","title":""},{"type":"bookmark","url":"https://example.com/#x","title":""}],
		"title":"Work","type":"folder","added":"2025-03-01T10:00:00Z"}]}`)
	if !bytes.Equal(Hash(a.Canonical()), Hash(b.Canonical())) {
		t.Errorf("hashes differ:\n%s\n%s", a.Canonical(), b.Canonical())
	}

	c := decodeRoots(t, strings.Replace(sample, `"title":"Go"`, `"title":"Go!"`, 1))
	if bytes.Equal(Hash(a.Canonical()), Hash(c.Canonical())) {
		t.Error("different trees have the same hash")
	}
}

func TestCanonical_RoundTrip(t *testing.T) {
	t.Parallel()
	a := decodeRoots(t, sample)
	canon := a.Canonical()
	b, err := Decode(canon)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(canon, b.Canonical()) {
		t.Errorf("not stable:\n%s\n%s", canon, b.Canonical())
	}

	// Spot-check that order, empty titles, separators, empty folders and
	// added times survived.
	work := b.Toolbar[0]
	if work.Title != "Work" || len(work.Children) != 4 {
		t.Fatalf("work folder: %+v", work)
	}
	wantAdded := time.Date(2025, 3, 1, 10, 0, 0, 0, time.UTC)
	if work.Added == nil || !work.Added.Equal(wantAdded) {
		t.Errorf("folder added = %v", work.Added)
	}
	types := []string{}
	for _, n := range work.Children {
		types = append(types, n.Type+":"+n.Title)
	}
	if want := []string{"bookmark:Go", "separator:", "folder:", "bookmark:"}; !reflect.DeepEqual(types, want) {
		t.Errorf("children = %v, want %v", types, want)
	}
	if b.Mobile[0].Children == nil && !strings.Contains(string(canon), `"title":"Empty","children":[]`) {
		t.Error("empty folder lost its children list")
	}
	if !strings.Contains(string(canon), `"other":[]`) {
		t.Error("empty root not written as []")
	}
}

func TestCounts(t *testing.T) {
	t.Parallel()
	bm, f := decodeRoots(t, sample).Counts()
	if bm != 3 || f != 3 {
		t.Errorf("bookmarks=%d folders=%d, want 3 and 3", bm, f)
	}
}

func TestNodeJSON_OnlyTypeFields(t *testing.T) {
	t.Parallel()
	b, _ := json.Marshal(Node{Type: TypeSeparator})
	if string(b) != `{"type":"separator"}` {
		t.Errorf("separator: %s", b)
	}
	b, _ = json.Marshal(Node{Type: TypeBookmark, URL: "u"})
	if string(b) != `{"type":"bookmark","title":"","url":"u"}` {
		t.Errorf("bookmark: %s", b)
	}
}

func TestRootsAt(t *testing.T) {
	t.Parallel()
	r := Roots{Toolbar: []Node{
		{Type: TypeBookmark, Title: "x", URL: "https://x/"},
		{Type: TypeFolder, Title: "Work", Children: []Node{{Type: TypeFolder, Title: "Go"}, {Type: TypeBookmark, Title: "Plan", URL: "https://p/"}}},
	}}
	nodes, path, ok := r.At("toolbar")
	if !ok || len(nodes) != 2 || !reflect.DeepEqual(path, []string{"Toolbar"}) {
		t.Fatalf("root: %v %v %v", nodes, path, ok)
	}
	nodes, path, ok = r.At("toolbar", 1)
	if !ok || nodes[1].Title != "Plan" || !reflect.DeepEqual(path, []string{"Toolbar", "Work"}) {
		t.Fatalf("Work: %v %v %v", nodes, path, ok)
	}
	if _, path, ok = r.At("toolbar", 1, 0); !ok || !reflect.DeepEqual(path, []string{"Toolbar", "Work", "Go"}) {
		t.Fatalf("Go: %v %v", path, ok)
	}
	for _, bad := range [][]int{{0}, {5}, {-1}, {1, 1}} { // a bookmark, out of range, negative
		if _, _, ok := r.At("toolbar", bad...); ok {
			t.Errorf("%v accepted", bad)
		}
	}
	if _, _, ok := r.At("nope"); ok {
		t.Error("unknown root accepted")
	}
}
