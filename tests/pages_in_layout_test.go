package tests

import (
	"encoding/json"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
)

func TestPagesInLayout(t *testing.T) {
	for name, c := range map[string]struct {
		p    *filament.Panel
		want bool
	}{
		"off unless asked for": {filament.NewPanel("admin"), false},
		"on":                   {filament.NewPanel("admin").PagesInLayout(), true},
		"turned off again":     {filament.NewPanel("admin").PagesInLayout().PagesInLayout(false), false},
		"tabs include it":      {filament.NewPanel("admin").BrowserTabs(), true},
	} {
		var schema map[string]any
		if err := json.Unmarshal([]byte(browserTabsGet(t, c.p, "/admin/api/schema")), &schema); err != nil {
			t.Fatal(err)
		}
		if schema["pages_in_layout"] != c.want {
			t.Errorf("%s: %v", name, schema["pages_in_layout"])
		}
	}
}
