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
	bar := strings.Index(body, `<nav class="filament-tabs"`)
	if bar < 0 || bar > strings.Index(body, `<header class="filament-topbar"`) {
		t.Error("no row of tabs over the top bar")
	}
	for _, want := range []string{`data-home="/admin"`, `data-max="7"`, `filament-tabs-count`, `id="filament-tab-icons"`} {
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
	if got["max"] != float64(20) {
		t.Errorf("on: %v", got)
	}
}
