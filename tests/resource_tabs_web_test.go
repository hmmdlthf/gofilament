package tests

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

// newTabsApp has a resource with two tabs (the second filters on state)
// and a polling table. got records the filters and search each list call
// saw.
func newTabsApp(t *testing.T, withTabs bool, got *[]string) *golaravel.Engine {
	t.Helper()
	res := filament.NewResource[*actDoc]("docs")
	res.ModelName("Doc").PluralModelName("Docs")
	res.RecordID(func(d *actDoc) string { return fmt.Sprint(d.ID) })
	res.Table(func(tb *tables.Table[*actDoc]) *tables.Table[*actDoc] {
		return tb.Columns(tables.TextColumn[*actDoc]("number")).Poll("10s")
	})
	if withTabs {
		res.Tabs(
			filament.Tab("First <b>one</b>").KeyName("first"),
			filament.Tab("Second").KeyName("second").QueryParam("state", "done").TabBadge("<i>3</i>"),
		)
	}
	res.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*actDoc, int, error) {
		*got = append(*got, fmt.Sprintf("state=%s search=%s", filters["state"], search))
		return []*actDoc{{ID: 1, Number: "PUR-1"}}, 1, nil
	})
	app := golaravel.New()
	if err := filament.NewPanel("admin").Path("/admin").Resource(res).Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestResourceTabsWeb(t *testing.T) {
	var got []string
	app := newTabsApp(t, true, &got)
	w := newWebClient(t, app)

	page := w.do("GET", "/admin/docs?search=pur&page=3", nil).Body.String()
	first := `<a href="/admin/docs?search=pur&amp;tab=first" class="filament-resource-tab active" aria-current="page" data-guide="list.docs.tab.first">First &lt;b&gt;one&lt;/b&gt;</a>`
	second := `<a href="/admin/docs?search=pur&amp;tab=second" class="filament-resource-tab" data-guide="list.docs.tab.second">Second <span class="filament-resource-tab-badge">&lt;i&gt;3&lt;/i&gt;</span></a>`
	if !strings.Contains(page, first) || !strings.Contains(page, second) {
		t.Fatalf("tab bar: the first tab active by default, links keep search and drop page, labels escaped:\n%s", page)
	}
	if strings.Contains(page, "<b>one</b>") || strings.Contains(page, "<i>3</i>") {
		t.Errorf("tab label and badge must be escaped")
	}
	if got[len(got)-1] != "state= search=pur" {
		t.Errorf("first tab: OnList saw %q", got[len(got)-1])
	}

	page = w.do("GET", "/admin/docs?tab=second&search=pur", nil).Body.String()
	if !strings.Contains(page, `class="filament-resource-tab active" aria-current="page" data-guide="list.docs.tab.second">Second`) || strings.Contains(page, `active" aria-current="page" data-guide="list.docs.tab.first">First`) {
		t.Errorf("?tab=second should mark Second active:\n%s", page)
	}
	if got[len(got)-1] != "state=done search=pur" {
		t.Errorf("second tab: OnList saw %q, want its Query as filters", got[len(got)-1])
	}
	// The API list sees the same when the client sends the tab's Query as
	// filters (filter_state=done), as the Flutter client does.
	if code, _ := relDo(t, app, "GET", "/admin/api/resources/docs?filter_state=done&search=pur", "", nil); code != http.StatusOK {
		t.Fatalf("API list: %d", code)
	}
	if got[len(got)-1] != "state=done search=pur" {
		t.Errorf("API: OnList saw %q", got[len(got)-1])
	}
	// Polling refreshes the tab it is on.
	if !strings.Contains(page, `hx-get="/admin/docs?tab=second&amp;search=pur"`) {
		t.Errorf("the poll URL should keep tab=:\n%s", page)
	}

	// An unknown tab falls back to the first.
	if page := w.do("GET", "/admin/docs?tab=nope", nil).Body.String(); !strings.Contains(page, `active" aria-current="page" data-guide="list.docs.tab.first">First`) {
		t.Errorf("unknown tab should show the first")
	}

	var none []string
	if page := newWebClient(t, newTabsApp(t, false, &none)).do("GET", "/admin/docs", nil).Body.String(); strings.Contains(page, "filament-resource-tabs") {
		t.Errorf("a resource without tabs has no tab bar")
	}
}
