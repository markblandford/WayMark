// Package tree models a user's bookmark tree as browser-neutral snapshots
// and stores every accepted snapshot as a numbered version.
package tree

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

// Node types.
const (
	TypeFolder    = "folder"
	TypeBookmark  = "bookmark"
	TypeSeparator = "separator"
)

// Limits on an uploaded tree.
const (
	MaxBodyBytes = 10 << 20 // 10 MiB
	MaxNodes     = 100_000
	MaxDepth     = 25 // folder nesting; a folder directly under a root is depth 1
	MaxTitle     = 1_000
	MaxURL       = 65_536
)

// rootNames are the four browser-neutral roots, in their canonical order.
var rootNames = [...]string{"toolbar", "menu", "other", "mobile"}

// Node is a folder, a bookmark or a separator.
type Node struct {
	Type     string     `json:"type"`
	Title    string     `json:"title,omitempty"`
	URL      string     `json:"url,omitempty"`
	Added    *time.Time `json:"added,omitempty"` // nil when the browser gave no date
	Children []Node     `json:"children,omitempty"`
}

// MarshalJSON writes only the fields that belong to the node's type, and
// always writes a folder's children (as [] when empty), so clients never
// have to tell "missing" from "empty".
func (n Node) MarshalJSON() ([]byte, error) {
	switch n.Type {
	case TypeFolder:
		children := n.Children
		if children == nil {
			children = []Node{}
		}
		return json.Marshal(struct {
			Type     string     `json:"type"`
			Title    string     `json:"title"`
			Added    *time.Time `json:"added,omitempty"`
			Children []Node     `json:"children"`
		}{n.Type, n.Title, n.Added, children})
	case TypeBookmark:
		return json.Marshal(struct {
			Type  string     `json:"type"`
			Title string     `json:"title"`
			URL   string     `json:"url"`
			Added *time.Time `json:"added,omitempty"`
		}{n.Type, n.Title, n.URL, n.Added})
	default:
		return json.Marshal(struct {
			Type string `json:"type"`
		}{n.Type})
	}
}

// Roots is a whole tree: four ordered lists of nodes.
type Roots struct {
	Toolbar []Node `json:"toolbar"`
	Menu    []Node `json:"menu"`
	Other   []Node `json:"other"`
	Mobile  []Node `json:"mobile"`
}

// lists returns the roots in canonical order, paired with their names.
func (r *Roots) lists() [4]*[]Node {
	return [4]*[]Node{&r.Toolbar, &r.Menu, &r.Other, &r.Mobile}
}

// MarshalJSON writes empty roots as [] rather than null.
func (r Roots) MarshalJSON() ([]byte, error) {
	type plain Roots // a defined type without the method, to avoid recursion
	p := plain(r)
	for _, l := range (*Roots)(&p).lists() {
		if *l == nil {
			*l = []Node{}
		}
	}
	return json.Marshal(p)
}

// UnmarshalJSON requires exactly the four known roots and rejects unknown
// fields anywhere in the tree.
func (r *Roots) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return &ValidationError{Msg: "roots must be an object"}
	}
	for name := range raw {
		if !isRoot(name) {
			return &ValidationError{Msg: fmt.Sprintf("unknown root %q (want toolbar, menu, other, mobile)", name)}
		}
	}
	for i, l := range r.lists() {
		name := rootNames[i]
		msg, ok := raw[name]
		if !ok {
			return &ValidationError{Msg: fmt.Sprintf("missing root %q", name)}
		}
		if err := decodeStrict(msg, l); err != nil {
			return &ValidationError{Msg: fmt.Sprintf("%s: %v", name, err)}
		}
	}
	return nil
}

func isRoot(name string) bool {
	for _, n := range rootNames {
		if n == name {
			return true
		}
	}
	return false
}

// decodeStrict decodes JSON, rejecting unknown fields and trailing data.
func decodeStrict(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("unexpected data after JSON value")
	}
	return nil
}

// ValidationError means the client sent a tree we refuse (HTTP 400).
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

// Push is the body of a push request.
type Push struct {
	Base    *int64 `json:"base"`    // nil when absent
	BaseTag string `json:"baseTag"` // the base version's tag; "" from older extensions
	Roots   *Roots `json:"roots"`
}

// DecodePush reads and validates a push body. Errors are *ValidationError,
// or the reader's own error (such as *http.MaxBytesError).
func DecodePush(r io.Reader) (Push, error) {
	body, err := io.ReadAll(r)
	if err != nil {
		return Push{}, err
	}
	var p Push
	if err := decodeStrict(body, &p); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			return Push{}, ve
		}
		return Push{}, &ValidationError{Msg: "invalid JSON: " + err.Error()}
	}
	if p.Roots == nil {
		return Push{}, &ValidationError{Msg: `missing "roots"`}
	}
	if p.Base != nil && *p.Base < 0 {
		return Push{}, &ValidationError{Msg: `"base" must not be negative`}
	}
	if len(p.BaseTag) > 64 {
		return Push{}, &ValidationError{Msg: `"baseTag" is too long`}
	}
	if err := p.Roots.Validate(); err != nil {
		return Push{}, err
	}
	return p, nil
}

// Reason says why a device saved a snapshot.
type Reason string

const (
	ReasonFirstSync Reason = "first-sync" // before using WayMark's bookmarks on first sync
	ReasonConflict  Reason = "conflict"   // before resolving a conflict in WayMark's favour
)

// SnapshotBody is the body of a snapshot request.
type SnapshotBody struct {
	Reason Reason `json:"reason"`
	Roots  *Roots `json:"roots"`
}

// DecodeSnapshot reads and validates a snapshot body, with the same rules and
// limits as DecodePush. A "base" field is refused: snapshots have none.
func DecodeSnapshot(r io.Reader) (SnapshotBody, error) {
	body, err := io.ReadAll(r)
	if err != nil {
		return SnapshotBody{}, err
	}
	var b SnapshotBody
	if err := decodeStrict(body, &b); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			return SnapshotBody{}, ve
		}
		return SnapshotBody{}, &ValidationError{Msg: "invalid JSON: " + err.Error()}
	}
	if b.Reason != ReasonFirstSync && b.Reason != ReasonConflict {
		return SnapshotBody{}, &ValidationError{Msg: `"reason" must be "first-sync" or "conflict"`}
	}
	if b.Roots == nil {
		return SnapshotBody{}, &ValidationError{Msg: `missing "roots"`}
	}
	if err := b.Roots.Validate(); err != nil {
		return SnapshotBody{}, err
	}
	return b, nil
}

// Validate checks node types, fields and limits. Errors name the node's path,
// for example "toolbar[0].children[3]: bookmark has no url".
func (r *Roots) Validate() error {
	v := validator{}
	for i, l := range r.lists() {
		if err := v.nodes(rootNames[i], *l, 0); err != nil {
			return err
		}
	}
	return nil
}

type validator struct{ count int }

func (v *validator) nodes(path string, nodes []Node, depth int) error {
	for i, n := range nodes {
		p := fmt.Sprintf("%s[%d]", path, i)
		v.count++
		if v.count > MaxNodes {
			return &ValidationError{Msg: fmt.Sprintf("tree has more than %d nodes", MaxNodes)}
		}
		if err := checkNode(p, n, depth); err != nil {
			return err
		}
		if n.Type == TypeFolder {
			if err := v.nodes(p+".children", n.Children, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkNode(p string, n Node, depth int) error {
	bad := func(format string, args ...any) error {
		return &ValidationError{Msg: p + ": " + fmt.Sprintf(format, args...)}
	}
	if utf8.RuneCountInString(n.Title) > MaxTitle {
		return bad("title longer than %d characters", MaxTitle)
	}
	switch n.Type {
	case TypeFolder:
		if depth+1 > MaxDepth {
			return bad("folders nested deeper than %d levels", MaxDepth)
		}
		if n.URL != "" {
			return bad("folder has a url")
		}
	case TypeBookmark:
		if strings.TrimSpace(n.URL) == "" {
			return bad("bookmark has no url")
		}
		if utf8.RuneCountInString(n.URL) > MaxURL {
			return bad("url longer than %d characters", MaxURL)
		}
		if n.Children != nil {
			return bad("bookmark has children")
		}
	case TypeSeparator:
		if n.Title != "" || n.URL != "" || n.Added != nil || n.Children != nil {
			return bad("separator has fields other than type")
		}
	default:
		return bad("unknown node type %q (want folder, bookmark, separator)", n.Type)
	}
	return nil
}

// Canonical returns the tree's canonical encoding: fixed field order, times
// in UTC, empty lists as []. Equal trees have equal canonical bytes.
func (r Roots) Canonical() []byte {
	c := Roots{}
	src, dst := r.lists(), c.lists()
	for i := range src {
		*dst[i] = canonicalNodes(*src[i])
	}
	b, err := json.Marshal(c)
	if err != nil {
		// Only times outside year 0..9999 can fail, and they cannot be decoded.
		panic(err)
	}
	return b
}

func canonicalNodes(nodes []Node) []Node {
	out := make([]Node, len(nodes))
	for i, n := range nodes {
		if n.Added != nil {
			t := n.Added.UTC()
			n.Added = &t
		}
		if n.Type == TypeFolder {
			n.Children = canonicalNodes(n.Children)
		} else {
			n.Children = nil
		}
		out[i] = n
	}
	return out
}

// Hash is the SHA-256 of the canonical encoding.
func Hash(canonical []byte) []byte {
	sum := sha256.Sum256(canonical)
	return sum[:]
}

// Counts returns the number of bookmarks and folders in the tree.
func (r Roots) Counts() (bookmarks, folders int) {
	var walk func([]Node)
	walk = func(nodes []Node) {
		for _, n := range nodes {
			switch n.Type {
			case TypeBookmark:
				bookmarks++
			case TypeFolder:
				folders++
				walk(n.Children)
			}
		}
	}
	for _, l := range r.lists() {
		walk(*l)
	}
	return bookmarks, folders
}

// Decode parses a canonical (or any valid) tree encoding.
func Decode(b []byte) (Roots, error) {
	var r Roots
	if err := json.Unmarshal(b, &r); err != nil {
		return Roots{}, err
	}
	return r, nil
}

// RootNames returns the roots in display order, for templates.
func RootNames() []string { return rootNames[:] }

// Root returns the nodes of the named root.
func (r Roots) Root(name string) []Node {
	for i, l := range r.lists() {
		if rootNames[i] == name {
			return *l
		}
	}
	return nil
}

// At returns the folder reached from the named root by following child
// indexes, its display path (root label first), and whether it exists. With
// no indexes it returns the root's own contents.
func (r Roots) At(root string, idx ...int) (nodes []Node, path []string, ok bool) {
	l := r.list(root)
	if l == nil {
		return nil, nil, false
	}
	nodes, path = *l, []string{rootLabel[root]}
	for _, i := range idx {
		if i < 0 || i >= len(nodes) || nodes[i].Type != TypeFolder {
			return nil, nil, false
		}
		path = append(path, nodes[i].Title)
		nodes = nodes[i].Children
	}
	return nodes, path, true
}

// RootLabel is the display name of a root ("toolbar" -> "Toolbar").
func RootLabel(root string) string { return rootLabel[root] }
