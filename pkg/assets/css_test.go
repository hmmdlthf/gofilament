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
