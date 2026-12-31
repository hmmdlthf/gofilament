package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func browserTabsGet(t *testing.T, p *filament.Panel, path string) string {
	t.Helper()
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: %d", path, w.Code)
	}
	return w.Body.String()
}

func TestBrowserTabsAreOffUnlessAskedFor(t *testing.T) {
	p := filament.NewPanel("admin")
	if p.HasBrowserTabs() {
		t.Fatal("on without being asked for")
	}
	if body := browserTabsGet(t, p, "/admin"); strings.Contains(body, "filament-tabs") {
		t.Error("the page has a row of tabs")
	}
}

func TestBrowserTabsOnTheWeb(t *testing.T) {
	p := filament.NewPanel("admin").BrowserTabs(filament.BrowserTabs{Max: 7})
	body := browserTabsGet(t, p, "/admin")
	// one line: the menu button, the tabs, the other buttons
	at := 0
	for _, part := range []string{`<header class="filament-topbar"`, `filament-mobile-menu-btn`, `<nav class="filament-tabs"`, `<div class="filament-topbar-end"`, `</header>`} {
		i := strings.Index(body[at:], part)
		if i < 0 {
			t.Fatalf("%s is missing or not in its place in the top bar", part)
		}
		at += i
	}
	for _, want := range []string{`data-home="/admin"`, `data-max="7"`, `data-split="true"`, `gf-ti-split`, `filament-tabs-count`, `id="filament-tab-icons"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestBrowserTabsInTheSchema(t *testing.T) {
	tabs := func(p *filament.Panel) any {
		var schema map[string]any
		if err := json.Unmarshal([]byte(browserTabsGet(t, p, "/admin/api/schema")), &schema); err != nil {
			t.Fatal(err)
		}
		return schema["browser_tabs"]
	}
	if got := tabs(filament.NewPanel("admin")); got != nil {
		t.Errorf("off: %v", got)
	}
	got, _ := tabs(filament.NewPanel("admin").BrowserTabs()).(map[string]any)
	if got["max"] != float64(20) || got["split"] != true {
		t.Errorf("on: %v", got)
	}
	got, _ = tabs(filament.NewPanel("admin").BrowserTabs(filament.BrowserTabs{NoSplit: true})).(map[string]any)
	if got["split"] != false {
		t.Errorf("without split view: %v", got)
	}
}
