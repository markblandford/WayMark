package pages

import (
	"html"
	"html/template"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxQuery is the longest query used; longer input is cut.
const MaxQuery = 500

// Query is a parsed search. Users never write FTS5 syntax: every word is
// quoted before it reaches SQLite, so nothing they type can be an operator
// or a syntax error.
type Query struct {
	match   string   // FTS5 expression for the positive terms (with NOT exclusions)
	exclude string   // FTS5 expression for the excluded terms alone
	words   []string // folded words of the positive terms, for highlighting
}

// Empty reports whether the query has no words at all (no search).
func (q Query) Empty() bool { return q.match == "" && q.exclude == "" }

// OnlyExclusions reports whether the query has only "-term"s.
func (q Query) OnlyExclusions() bool { return q.match == "" && q.exclude != "" }

type term struct {
	words  []string
	phrase bool // in quotes: matched exactly, no prefix
	neg    bool
	or     bool // a bare OR (an operator only between two positive terms)
}

// words splits s into runs of letters and digits, as the unicode61 tokenizer does.
func splitWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// expr renders a term as a quoted FTS5 string, with a prefix search unless
// it was a quoted phrase.
func (t term) expr() string {
	e := `"` + strings.Join(t.words, " ") + `"`
	if !t.phrase {
		e += "*"
	}
	return e
}

// ParseQuery turns search box input into a Query: words must all match (and
// match word starts), "quoted phrases" match exactly, -term excludes, and OR
// between two terms matches either. It never fails.
func ParseQuery(s string) Query {
	s = stripMarks.Replace(s)
	if utf8.RuneCountInString(s) > MaxQuery {
		s = string([]rune(s)[:MaxQuery])
	}
	var terms []term
	rs := []rune(s)
	for i := 0; i < len(rs); {
		if unicode.IsSpace(rs[i]) {
			i++
			continue
		}
		neg := false
		if rs[i] == '-' && i+1 < len(rs) && !unicode.IsSpace(rs[i+1]) {
			neg = true
			i++
		}
		if rs[i] == '"' { // a phrase runs to the closing quote or the end
			j := i + 1
			for j < len(rs) && rs[j] != '"' {
				j++
			}
			terms = append(terms, term{words: splitWords(string(rs[i+1 : j])), phrase: true, neg: neg})
			i = j + 1
			continue
		}
		j := i
		for j < len(rs) && !unicode.IsSpace(rs[j]) {
			j++
		}
		w := string(rs[i:j])
		terms = append(terms, term{words: splitWords(w), neg: neg, or: !neg && w == "OR"})
		i = j
	}

	// Group positive terms: OR joins the terms either side into one group.
	var groups [][]term
	var negs []term
	joinNext := false
	for i, t := range terms {
		if len(t.words) == 0 {
			continue
		}
		if t.or && len(groups) > 0 && !joinNext && i+1 < len(terms) && !terms[i+1].neg && len(terms[i+1].words) > 0 {
			joinNext = true
			continue
		}
		switch {
		case t.neg:
			negs = append(negs, t)
			joinNext = false
		case joinNext:
			groups[len(groups)-1] = append(groups[len(groups)-1], t)
			joinNext = false
		default:
			groups = append(groups, []term{t})
		}
	}

	var q Query
	var parts []string
	for _, g := range groups {
		alts := make([]string, len(g))
		for i, t := range g {
			alts[i] = t.expr()
			for _, w := range t.words {
				q.words = append(q.words, fold(w))
			}
		}
		if len(alts) == 1 {
			parts = append(parts, alts[0])
		} else {
			parts = append(parts, "("+strings.Join(alts, " OR ")+")")
		}
	}
	if len(negs) > 0 {
		ex := make([]string, len(negs))
		for i, t := range negs {
			ex[i] = t.expr()
		}
		q.exclude = strings.Join(ex, " OR ")
	}
	if len(parts) > 0 {
		// Explicit AND: FTS5 only allows an implicit AND between plain
		// phrases, not after a bracketed OR group.
		q.match = strings.Join(parts, " AND ")
		if q.exclude != "" {
			q.match = "(" + q.match + ") NOT (" + q.exclude + ")"
		}
	}
	return q
}

// accents maps common accented Latin letters to their base letter, matching
// what the remove_diacritics tokenizer option ignores (closely enough for
// highlighting: a miss only loses a highlight, never a result).
var accents = map[rune]rune{}

func init() {
	for base, all := range map[rune]string{
		'a': "àáâãäåāăą", 'c': "çćĉċč", 'd': "ď", 'e': "èéêëēĕėęě", 'g': "ĝğġģ", 'h': "ĥ",
		'i': "ìíîïĩīĭį", 'j': "ĵ", 'k': "ķ", 'l': "ĺļľ", 'n': "ñńņňŉ", 'o': "òóôõöøōŏő",
		'r': "ŕŗř", 's': "śŝşš", 't': "ţť", 'u': "ùúûüũūŭůűų", 'w': "ŵ", 'y': "ýÿŷ", 'z': "źżž",
	} {
		for _, r := range all {
			accents[r] = base
		}
	}
}

func fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if base, ok := accents[r]; ok {
			r = base
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Highlight escapes text and marks every word that starts with one of the
// query's words.
func (q Query) Highlight(text string) template.HTML {
	if len(q.words) == 0 {
		return template.HTML(html.EscapeString(text))
	}
	var b strings.Builder
	rs := []rune(text)
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && isWord(rs[j]) == isWord(rs[i]) {
			j++
		}
		chunk := string(rs[i:j])
		if isWord(rs[i]) && q.matchesWord(fold(chunk)) {
			b.WriteString("<mark>" + html.EscapeString(chunk) + "</mark>")
		} else {
			b.WriteString(html.EscapeString(chunk))
		}
		i = j
	}
	return template.HTML(b.String())
}

func (q Query) matchesWord(w string) bool {
	for _, qw := range q.words {
		if strings.HasPrefix(w, qw) {
			return true
		}
	}
	return false
}

// renderSnippet turns an FTS5 snippet with marker characters into safe HTML.
func renderSnippet(s string) template.HTML {
	s = strings.Join(strings.Fields(s), " ")
	s = html.EscapeString(s)
	s = strings.ReplaceAll(s, markStart, "<mark>")
	s = strings.ReplaceAll(s, markEnd, "</mark>")
	return template.HTML(s)
}
