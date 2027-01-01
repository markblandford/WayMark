package web

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The pairs WayMark's stylesheet uses: a foreground role on a background
// role, with the WCAG 2.2 minimum (4.5 for text, 3 for UI parts).
var contrastPairs = []struct {
	fg, bg string
	min    float64
}{
	{"text", "bg", 4.5}, {"text", "surface", 4.5},
	{"muted", "bg", 4.5}, {"muted", "surface", 4.5},
	{"link", "bg", 4.5}, {"link", "surface", 4.5},
	{"on-accent", "accent", 4.5},
	{"on-mark", "mark", 4.5}, // <mark> always sets its own text colour
	{"border", "bg", 3}, {"border", "surface", 3},
	{"focus", "bg", 3}, {"focus", "surface", 3},
	{"accent", "bg", 3}, {"accent", "surface", 3}, // the button's shape
	{"stripe", "bg", 3}, {"stripe", "surface", 3}, // the trail stripe is visible
}

// The mark (waymark.svg, waymark-small.svg): the arrows on the ribbon, and
// the ribbon's outline.
var markPairs = []struct{ a, b string }{{"orange-5", "cyan-11"}, {"gray-0", "cyan-11"}}

var (
	tokenRe = regexp.MustCompile(`--([a-z]+-\d+):\s*(#[0-9a-fA-F]{6})`)
	roleRe  = regexp.MustCompile(`--wm-([a-z-]+):\s*([^;]+);`)
	useRe   = regexp.MustCompile(`(?m)(?:^|[;{\s])color:\s*var\(--wm-([a-z-]+)\)`)
)

// parseTokens reads Open Props colour tokens (name -> #rrggbb).
func parseTokens(css string) map[string]string {
	out := map[string]string{}
	for _, m := range tokenRe.FindAllStringSubmatch(css, -1) {
		out[m[1]] = strings.ToLower(m[2])
	}
	return out
}

// parseRoles reads the light (:root) and dark (prefers-color-scheme) role
// blocks of waymark.css, resolving var(--token) to hex.
func parseRoles(css string, tokens map[string]string) (light, dark map[string]string, err error) {
	i := strings.Index(css, "@media (prefers-color-scheme: dark)")
	if i < 0 {
		return nil, nil, fmt.Errorf("no dark block")
	}
	resolve := func(block string) (map[string]string, error) {
		out := map[string]string{}
		for _, m := range roleRe.FindAllStringSubmatch(block, -1) {
			v := strings.TrimSpace(m[2])
			if strings.HasPrefix(v, "var(--") {
				name := strings.TrimSuffix(strings.TrimPrefix(v, "var(--"), ")")
				hex, ok := tokens[name]
				if !ok {
					return nil, fmt.Errorf("--wm-%s uses unknown token %s", m[1], name)
				}
				v = hex
			}
			if !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(v) {
				return nil, fmt.Errorf("--wm-%s: %q is not a token or #rrggbb", m[1], v)
			}
			out[m[1]] = strings.ToLower(v)
		}
		return out, nil
	}
	if light, err = resolve(css[:i]); err != nil {
		return nil, nil, err
	}
	dark, err = resolve(css[i:])
	return light, dark, err
}

func luminance(hex string) float64 {
	ch := func(s string) float64 {
		v, _ := strconv.ParseUint(s, 16, 8)
		c := float64(v) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(hex[1:3]) + 0.7152*ch(hex[3:5]) + 0.0722*ch(hex[5:7])
}

// contrast is the WCAG 2.2 contrast ratio of two colours.
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// checkContrast returns a problem for each pair below its minimum, and for
// each colour role used as text that no pair checks.
func checkContrast(tokensCSS, rolesCSS string) []string {
	tokens := parseTokens(tokensCSS)
	light, dark, err := parseRoles(rolesCSS, tokens)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	for mode, roles := range map[string]map[string]string{"light": light, "dark": dark} {
		for _, p := range contrastPairs {
			fg, okf := roles[p.fg]
			bg, okb := roles[p.bg]
			if !okf || !okb {
				problems = append(problems, fmt.Sprintf("%s: --wm-%s or --wm-%s is not defined", mode, p.fg, p.bg))
				continue
			}
			if r := contrast(fg, bg); r < p.min {
				problems = append(problems, fmt.Sprintf("%s: --wm-%s on --wm-%s is %.2f:1 (%s on %s), needs %.1f:1", mode, p.fg, p.bg, r, fg, bg, p.min))
			}
		}
	}
	checked := map[string]bool{}
	for _, p := range contrastPairs {
		checked[p.fg] = true
	}
	for _, m := range useRe.FindAllStringSubmatch(rolesCSS, -1) {
		if !checked[m[1]] {
			problems = append(problems, fmt.Sprintf("unchecked colour role: color: var(--wm-%s) has no contrast pair", m[1]))
		}
	}
	for _, p := range markPairs {
		if r := contrast(tokens[p.a], tokens[p.b]); r < 3 {
			problems = append(problems, fmt.Sprintf("mark: %s on %s is %.2f:1, needs 3.0:1", p.a, p.b, r))
		}
	}
	return problems
}

func TestContrast(t *testing.T) {
	t.Parallel()
	tokens, err := os.ReadFile("static/open-props.css")
	if err != nil {
		t.Fatal(err)
	}
	roles, err := os.ReadFile("static/waymark.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range checkContrast(string(tokens), string(roles)) {
		t.Error(p)
	}
	// The extension's own stylesheet may only use checked roles, and no raw colours.
	ext, err := os.ReadFile("../../extension/src/ui.css")
	if err != nil {
		t.Fatal(err)
	}
	checked := map[string]bool{}
	for _, p := range contrastPairs {
		checked[p.fg] = true
	}
	for _, m := range useRe.FindAllStringSubmatch(string(ext), -1) {
		if !checked[m[1]] {
			t.Errorf("extension ui.css: color: var(--wm-%s) has no contrast pair", m[1])
		}
	}
	if raw := regexp.MustCompile(`#[0-9a-fA-F]{3,6}\b|rgb\(|hsl\(|[:\s](green|red|blue|white|black)\s*[;})]`).FindString(string(ext)); raw != "" {
		t.Errorf("extension ui.css uses a raw colour %q: use a --wm-* role", raw)
	}
}

// markColours returns a problem for each fill or stroke colour in a drawing
// of the mark that isn't one of the mark's checked colours (markPairs).
func markColours(name, svg string, tokens map[string]string) []string {
	allowed := map[string]bool{}
	for _, p := range markPairs {
		allowed[tokens[p.a]], allowed[tokens[p.b]] = true, true
	}
	var problems []string
	for _, m := range regexp.MustCompile(`(?:fill|stroke)="([^"]+)"`).FindAllStringSubmatch(svg, -1) {
		if v := strings.ToLower(m[1]); v != "none" && !allowed[v] {
			problems = append(problems, fmt.Sprintf("%s uses %s, which isn't one of the mark's checked colours", name, m[1]))
		}
	}
	return problems
}

// Both drawings of the mark use only its checked colours (specs/look-and-feel).
func TestContrast_MarkColours(t *testing.T) {
	t.Parallel()
	css, err := os.ReadFile("static/open-props.css")
	if err != nil {
		t.Fatal(err)
	}
	tokens := parseTokens(string(css))
	for _, f := range []string{"static/waymark.svg", "static/waymark-small.svg"} {
		svg, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range markColours(f, string(svg), tokens) {
			t.Error(p)
		}
	}
	bad := markColours("bad.svg", `<svg><path fill="#074652"/><path stroke="#ff0000" fill="none"/></svg>`, tokens)
	if len(bad) != 1 || !strings.Contains(bad[0], "bad.svg uses #ff0000") {
		t.Errorf("a colour outside the palette: %v", bad)
	}
}

func TestContrast_FailsBelowAA(t *testing.T) {
	t.Parallel()
	tokens := ":where(html){--gray-0:#f8f9fa;--gray-1:#f1f3f5;--orange-5:#ff922b;--cyan-11:#074652}"
	bad := `:root { --wm-text: #aaaaaa; --wm-bg: #ffffff; }
@media (prefers-color-scheme: dark) { :root { --wm-text: #ffffff; --wm-bg: #000000; } }
.x { color: var(--wm-sparkle); }`
	got := strings.Join(checkContrast(tokens, bad), "\n")
	for _, want := range []string{
		"light: --wm-text on --wm-bg is 2.32:1 (#aaaaaa on #ffffff), needs 4.5:1",
		"unchecked colour role: color: var(--wm-sparkle)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if contrast("#000000", "#ffffff") < 20.99 || contrast("#777777", "#777777") != 1 {
		t.Error("contrast formula")
	}
}
