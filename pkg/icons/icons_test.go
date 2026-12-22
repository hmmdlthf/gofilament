package icons

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestEveryAliasHasAnIcon(t *testing.T) {
	for k, v := range aliases {
		if material[v] == "" {
			t.Errorf("%s points at %s, which has no picture", k, v)
		}
	}
}

// A name the Flutter admin knows is known here too, so one Icon() call
// gives both engines a picture.
func TestCoversTheFlutterNames(t *testing.T) {
	src, err := os.ReadFile("../../flutter/gofilament_admin/lib/src/icons.dart")
	if err != nil {
		t.Skip("no Flutter client in this checkout")
	}
	names := regexp.MustCompile(`'([a-z0-9-]+)': Icons\.`).FindAllStringSubmatch(string(src), -1)
	if len(names) < 100 {
		t.Fatalf("read only %d names", len(names))
	}
	for _, m := range names {
		if !Has("heroicon-o-" + m[1]) {
			t.Errorf("no icon for %s", m[1])
		}
	}
}

func TestSVG(t *testing.T) {
	for _, name := range []string{"heroicon-o-users", "heroicons-users", "users"} {
		if m, ok := Name(name); !ok || m != "groups" {
			t.Errorf("%s = %s, %v", name, m, ok)
		}
	}
	if m, ok := Name("point-of-sale"); !ok || m != "point_of_sale" {
		t.Errorf("Material names: %s, %v", m, ok)
	}
	if SVG("no-such-icon") != SVG(Fallback) || !strings.Contains(SVG(""), material[Fallback]) {
		t.Error("unknown names should get the fallback")
	}
	if raw := `<svg><path d="M0 0"/></svg>`; SVG(raw) != raw {
		t.Error("SVG markup should pass through")
	}
}
