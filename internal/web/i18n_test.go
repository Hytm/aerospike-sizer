package web

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/Hytm/aerospike-sizer/internal/sizing"
)

// The page is English. static/i18n/fr.json translates its texts, static/i18n/en.json holds the
// texts the script composes and fr.json their French, and the server's messages are worded in
// French from their codes (T32). The dictionaries must be complete, and hold nothing else.
func TestTranslationsAreComplete(t *testing.T) {
	page := readText(t, "index.html")
	script := readText(t, "static/app.js")
	en := readDict(t, "static/i18n/en.json")
	fr := readDict(t, "static/i18n/fr.json")
	expected := map[string]bool{} // every key fr.json must hold

	// The page's own texts: the content of every [data-i18n] element and the attributes named by
	// data-i18n-<attribute>, each with a French of the same shape (the same tags, in order), and
	// no control inside, which the translation would replace.
	for key, english := range pageTexts(t, page) {
		expected[key] = true
		french, ok := fr[key]
		if !ok {
			t.Errorf("fr.json lacks the page's %s", key)
			continue
		}
		if a, b := tags(english), tags(french); a != b {
			t.Errorf("%s: the page has the tags %q, its French %q", key, a, b)
		}
		if strings.Contains(english, "<input") || strings.Contains(english, "<select") || strings.Contains(english, `class="seg"`) {
			t.Errorf("%s: a control sits inside a translated element", key)
		}
	}

	// The texts of the script: every key of en.json has its French with the same placeholders
	// and the same tags, and is used by the script; every key the script asks for exists.
	completed := []string{"binding.none"} // the keys the script completes at run time
	for _, c := range []sizing.Constraint{sizing.ByStorage, sizing.ByRAM, sizing.ByCPU, sizing.ByIOPS} {
		completed = append(completed, "resource."+string(c), "binding."+string(c))
	}
	completed = append(completed, "binding."+string(sizing.ByTopology), "binding."+string(sizing.ByRacks))
	for _, s := range []sizing.Status{sizing.OK, sizing.Tight, sizing.Short} {
		completed = append(completed, "fit."+string(s))
	}
	for _, p := range regexp.MustCompile(`"([a-z_]+)"`).FindAllStringSubmatch(block(t, script, "var PARTS = {", "};"), -1) {
		completed = append(completed, "kpi.part."+p[1])
	}
	for _, key := range completed {
		if _, ok := en[key]; !ok {
			t.Errorf("en.json lacks %s, which the script completes at run time", key)
		}
	}
	for key, english := range en {
		expected[key] = true
		french, ok := fr[key]
		if !ok {
			t.Errorf("fr.json lacks the script's %s", key)
			continue
		}
		if a, b := placeholders(english), placeholders(french); a != b {
			t.Errorf("%s: the English has the placeholders %q, the French %q", key, a, b)
		}
		if a, b := tags(english), tags(french); a != b {
			t.Errorf("%s: the English has the tags %q, the French %q", key, a, b)
		}
		if !strings.Contains(script, `"`+key+`"`) && !hasPrefix(key, []string{"binding.", "fit.", "resource.", "kpi.part."}) {
			t.Errorf("en.json: no text of the script uses %s", key)
		}
	}
	for _, call := range regexp.MustCompile(`\bt\(([^)]*)`).FindAllStringSubmatch(script, -1) {
		for _, key := range regexp.MustCompile(`"([a-z0-9_]+(?:\.[a-z0-9_]+)+)"`).FindAllStringSubmatch(call[1], -1) {
			if _, ok := en[key[1]]; !ok {
				t.Errorf("app.js asks for %s, which en.json lacks", key[1])
			}
		}
	}

	// The messages of the server: a French wording for every code, quoting only the arguments
	// the code carries (and its parts), each written by the script as the server writes it; a
	// name absent from the script's kinds is written as is.
	kinds := map[string]string{}
	for _, m := range regexp.MustCompile(`(\w+): "(\w+)"`).FindAllStringSubmatch(block(t, script, "var KINDS = {", "};"), -1) {
		kinds[m[1]] = m[2]
	}
	for code, args := range sizing.Codes() {
		key := "msg." + code
		expected[key] = true
		french, ok := fr[key]
		if !ok {
			t.Errorf("fr.json lacks %s", key)
			continue
		}
		allowed := map[string]bool{"parts": true}
		for _, a := range args {
			allowed[a.Name] = true
			if kind, known := kinds[a.Name]; kind != string(a.Kind) && (known || a.Kind != sizing.KindName) {
				t.Errorf("app.js writes %s as %q, the server as %q", a.Name, kind, a.Kind)
			}
		}
		for _, p := range strings.Fields(placeholders(french)) {
			if !allowed[p] {
				t.Errorf("%s: the French quotes {%s}, which the code does not carry", key, p)
			}
		}
	}
	for _, c := range []sizing.Constraint{sizing.ByStorage, sizing.ByRAM, sizing.ByCPU, sizing.ByIOPS} {
		expected["msg.resource."+string(c)] = true
		if _, ok := fr["msg.resource."+string(c)]; !ok {
			t.Errorf("fr.json lacks msg.resource.%s", c)
		}
	}

	// The notes of the inputs moved into their bounds name their field: a label for every
	// bounded field of the page, and for the rate inputs the script builds.
	fields := []string{"network.rates", "network.region_rates"}
	for _, m := range regexp.MustCompile(`<input type="(?:number|range)"[^>]*data-path="([^"]+)"`).FindAllStringSubmatch(page, -1) {
		fields = append(fields, m[1])
	}
	for _, m := range regexp.MustCompile(`<div class="seg"[^>]*data-path="([^"]+)"[^>]*data-type="int"`).FindAllStringSubmatch(page, -1) {
		fields = append(fields, m[1])
	}
	for _, f := range fields {
		expected["field."+f] = true
		if _, ok := fr["field."+f]; !ok {
			t.Errorf("fr.json lacks field.%s, the label of a bounded field", f)
		}
	}

	// Nothing else, and only the tags the page uses for its texts.
	allowedTag := regexp.MustCompile(`^</?(strong|span|output|a)(\s[^>]*)?>$`)
	for key, french := range fr {
		if !expected[key] {
			t.Errorf("fr.json: %s translates nothing", key)
		}
		for _, tag := range regexp.MustCompile(`<[^>]+>`).FindAllString(french, -1) {
			if !allowedTag.MatchString(tag) {
				t.Errorf("%s: the French holds the tag %s", key, tag)
			}
		}
	}
}

func readText(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func readDict(t *testing.T, name string) map[string]string {
	t.Helper()
	var d map[string]string
	if err := json.Unmarshal([]byte(readText(t, name)), &d); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return d
}

// pageTexts returns the English of the page by key: the content of each [data-i18n] element, the
// attribute of each element that names a key for one. A key used twice must word the same English.
func pageTexts(t *testing.T, page string) map[string]string {
	t.Helper()
	out := map[string]string{}
	tagRe := regexp.MustCompile(`<([a-z0-9]+)((?:\s+[a-z0-9-]+(?:="[^"]*")?)*)\s*>`)
	attrRe := regexp.MustCompile(`data-i18n(-[a-z-]+)?="([^"]+)"`)
	for _, loc := range tagRe.FindAllStringSubmatchIndex(page, -1) {
		tag, attrs := page[loc[2]:loc[3]], page[loc[4]:loc[5]]
		for _, a := range attrRe.FindAllStringSubmatch(attrs, -1) {
			suffix, key := a[1], a[2]
			var english string
			if suffix == "" {
				english = inner(t, page, loc[1], tag)
			} else if v := regexp.MustCompile(`\s` + suffix[1:] + `="([^"]*)"`).FindStringSubmatch(attrs); v != nil {
				english = v[1]
			} else {
				t.Errorf("%s: no %s attribute to translate", key, suffix[1:])
				continue
			}
			if prior, dup := out[key]; dup && prior != english {
				t.Errorf("%s words %q and %q", key, prior, english)
			}
			out[key] = english
		}
	}
	return out
}

// inner returns the content of the element whose opening tag ends at from, counting the openings
// and the closings of its own tag inside it.
func inner(t *testing.T, page string, from int, tag string) string {
	t.Helper()
	open, closing := regexp.MustCompile(`<`+tag+`[\s>]`), "</"+tag+">"
	for depth, i := 1, from; ; {
		c := strings.Index(page[i:], closing)
		if c < 0 {
			t.Fatalf("no %s for the element at %d", closing, from)
		}
		if o := open.FindStringIndex(page[i:]); o != nil && o[0] < c {
			depth++
			i += o[1]
			continue
		}
		if depth--; depth == 0 {
			return page[from : i+c]
		}
		i += c + len(closing)
	}
}

// block returns the text of the script between a start and the end that follows it.
func block(t *testing.T, script, start, end string) string {
	t.Helper()
	i := strings.Index(script, start)
	if i < 0 {
		t.Fatalf("app.js: no %s", start)
	}
	rest := script[i+len(start):]
	j := strings.Index(rest, end)
	if j < 0 {
		t.Fatalf("app.js: no %s after %s", end, start)
	}
	return rest[:j]
}

// tags lists the tags of a text, in order.
func tags(s string) string {
	return strings.Join(regexp.MustCompile(`<[^>]+>`).FindAllString(s, -1), " ")
}

// placeholders lists the {names} of a text, each once, sorted.
func placeholders(s string) string {
	seen := map[string]bool{}
	var names []string
	for _, m := range regexp.MustCompile(`\{([a-z_]+)\}`).FindAllStringSubmatch(s, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			names = append(names, m[1])
		}
	}
	sort.Strings(names)
	return strings.Join(names, " ")
}

func hasPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
