package web

import (
	"regexp"
	"strings"
	"testing"
)

// The help panel (T33) describes every panel of the screen, in both languages alike, from
// static/help/{en,fr}.html: the same sections in the same order, one for every "?" button of the
// page, written with the tags the panel styles.
func TestHelpDescribesEveryPanel(t *testing.T) {
	page := readText(t, "index.html")
	help := map[string]string{"en": readText(t, "static/help/en.html"), "fr": readText(t, "static/help/fr.html")}
	sections := func(s string) string {
		var out []string
		for _, m := range regexp.MustCompile(`<section data-section="([a-z]+)">`).FindAllStringSubmatch(s, -1) {
			out = append(out, m[1])
		}
		return strings.Join(out, " ")
	}
	if a, b := sections(help["en"]), sections(help["fr"]); a == "" || a != b {
		t.Errorf("the help has the sections %q in English, %q in French", a, b)
	}
	for _, m := range regexp.MustCompile(`data-help-of="([a-z]+)"`).FindAllStringSubmatch(page, -1) {
		if !strings.Contains(help["en"], `<section data-section="`+m[1]+`">`) {
			t.Errorf("the %s panel has a help button but no help section", m[1])
		}
	}
	for _, want := range []string{`<details class="help-panel" id="help">`, `id="helpText"`, `id="helpDocs"`, `id="helpClose"`, `data-i18n="help.toggle"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	allowed := regexp.MustCompile(`^</?(section|h3|p|ul|li|strong|em|code)(\s[^>]*)?>$`)
	for lang, s := range help {
		for _, tag := range regexp.MustCompile(`<[^>]+>`).FindAllString(s, -1) {
			if !allowed.MatchString(tag) {
				t.Errorf("the %s help holds the tag %s", lang, tag)
			}
		}
		if _, err := staticFS.ReadFile("static/help/" + lang + ".html"); err != nil {
			t.Errorf("the %s help is not embedded: %v", lang, err)
		}
	}
}
