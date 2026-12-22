package assets

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every responsive grid class the Go code emits has a rule in filament.css:
// a missing one silently squeezes the layout (md:col-span-3 once shrank
// full-width dashboard widgets to one column).
func TestResponsiveGridClassesExist(t *testing.T) {
	css, err := fs.ReadFile(DistFS(), "filament.css")
	if err != nil {
		t.Fatal(err)
	}
	used := regexp.MustCompile(`\b(sm|md|lg):(col-span|grid-cols)-\d+\b`)
	seen := map[string]bool{}
	_ = filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, _ := os.ReadFile(path)
		for _, m := range used.FindAllString(string(b), -1) {
			seen[m] = true
		}
		return nil
	})
	if len(seen) == 0 {
		t.Fatal("found no grid classes in the Go code")
	}
	for class := range seen {
		rule := "." + strings.Replace(class, ":", `\:`, 1) + " "
		if !strings.Contains(string(css), rule) {
			t.Errorf("filament.css has no rule for %s", class)
		}
	}
}

// The web list's tab bar stays readable in dark mode: the light theme's
// gray-900 hover would be dark text on a dark page.
func TestResourceTabsReadableInDarkMode(t *testing.T) {
	css, err := fs.ReadFile(DistFS(), "filament.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		".dark .filament-resource-tab {",
		".dark .filament-resource-tab:hover {",
		".dark .filament-resource-tab.active {",
	} {
		if !strings.Contains(string(css), rule) {
			t.Errorf("filament.css has no %s rule", rule)
		}
	}
}

// The popover's classes have rules, and filament.js drives them.
func TestPopoverClassesHaveRules(t *testing.T) {
	css, err := fs.ReadFile(DistFS(), "filament.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, sel := range []string{".rp-info", ".rp-pop", ".rp-pop-title", ".rp-pop-trigger", ".rp-tile-info", ".rp-tile-link", ".rp-pop-error"} {
		if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(sel) + `[\s{,:.\[]`).Match(css) {
			t.Errorf("filament.css has no rule for %s", sel)
		}
	}
	js, err := fs.ReadFile(DistFS(), "filament.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), "data-rp-pop-src") {
		t.Error("filament.js does not fetch popover content")
	}
}

// Infolist text and timelines are readable in dark mode.
func TestInfolistTextHasDarkRules(t *testing.T) {
	css, err := fs.ReadFile(DistFS(), "filament.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{".filament-entry-value", ".dark .filament-entry-value", ".filament-timeline-title", ".dark .filament-timeline-title", ".filament-timeline-body", ".dark .filament-timeline-body"} {
		if !strings.Contains(string(css), rule+" {") && !strings.Contains(string(css), rule+",") {
			t.Errorf("filament.css has no rule for %s", rule)
		}
	}
}

// Boosted navigation swaps the page body, but the help chat's widget.js
// binds its element once: the swap keeps that element (it stays open and
// connected), and while a guide walk runs pages load in full, since the
// guide picks a walk up only on a page load.
func TestBoostKeepsTheHelpChat(t *testing.T) {
	js, err := fs.ReadFile(DistFS(), "filament.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	for _, want := range []string{
		`getElementById('gl-support')`, // kept across the swap
		`'gl-guide:'`,                  // the guide's walk key in sessionStorage
	} {
		if !strings.Contains(src, want) {
			t.Errorf("filament.js boost lacks %s", want)
		}
	}
}

// A printed page keeps its title: the top bar that shows it on screen is
// left out of print.
func TestPrintKeepsThePageTitle(t *testing.T) {
	b, err := fs.ReadFile(DistFS(), "filament.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	at := strings.Index(css, "@media print {\n  .filament-sidebar")
	if at < 0 || !strings.Contains(css[at:], ".filament-title { position: static;") {
		t.Error("print must show the page's own heading")
	}
}
