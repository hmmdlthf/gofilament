package icons

import (
	"html"
	"regexp"
	"strings"
)

var heroPrefix = regexp.MustCompile(`^heroicons?-(?:[osm]-)?`)

// Fallback is drawn for a name nobody knows, like in the Flutter admin.
const Fallback = "table_rows"

// Name returns the Material icon behind an icon name: a Heroicons-style name
// ("heroicon-o-users", "users") or a Material name ("payments",
// "point-of-sale"). ok is false when there is none.
func Name(name string) (materialName string, ok bool) {
	key := heroPrefix.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "")
	if m, found := aliases[strings.ReplaceAll(key, "_", "-")]; found {
		return m, true
	}
	key = strings.ReplaceAll(key, "-", "_")
	_, found := material[key]
	return key, found
}

// Has reports whether name selects an icon.
func Has(name string) bool {
	_, ok := Name(name)
	return ok
}

// SVG returns the icon as inline SVG that takes the text's colour and is
// hidden from screen readers; put the label beside it. Unknown and empty
// names get the fallback icon. A name that already is SVG markup is
// returned as it is.
func SVG(name string, class ...string) string {
	if strings.HasPrefix(strings.TrimSpace(name), "<svg") {
		return name
	}
	m, ok := Name(name)
	if !ok {
		m = Fallback
	}
	cls := "gf-icon"
	if len(class) > 0 {
		cls += " " + html.EscapeString(strings.Join(class, " "))
	}
	return `<svg class="` + cls + `" viewBox="0 0 24 24" width="20" height="20" fill="currentColor" aria-hidden="true">` + material[m] + `</svg>`
}
