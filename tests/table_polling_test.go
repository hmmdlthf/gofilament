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

func newPollingApp(t *testing.T, poll string) *golaravel.Engine {
	t.Helper()
	res := filament.NewResource[*actDoc]("docs")
	res.ModelName("Doc").PluralModelName("Docs")
	res.RecordID(func(d *actDoc) string { return fmt.Sprint(d.ID) })
	res.Table(func(tb *tables.Table[*actDoc]) *tables.Table[*actDoc] {
		tb.Columns(tables.TextColumn[*actDoc]("number"))
		if poll != "" {
			tb.Poll(poll)
		}
		return tb
	})
	res.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*actDoc, int, error) {
		return []*actDoc{{ID: 1, Number: "PUR-1"}}, 1, nil
	})
	app := golaravel.New()
	if err := filament.NewPanel("admin").Path("/admin").Resource(res).Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestTablePolling(t *testing.T) {
	app := newPollingApp(t, "10s")
	w := newWebClient(t, app)

	rec := w.do("GET", "/admin/docs?tab=open&search=pur", nil)
	page := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(page, `hx-trigger="every 10s"`) {
		t.Fatalf("polled list should carry the trigger: %d\n%s", rec.Code, page)
	}
	start := strings.Index(page, `hx-get="`)
	if start < 0 {
		t.Fatalf("no poll URL:\n%s", page)
	}
	pollURL := page[start+len(`hx-get="`):]
	pollURL = pollURL[:strings.Index(pollURL, `"`)]
	if !strings.HasPrefix(pollURL, "/admin/docs?") || !strings.Contains(pollURL, "tab=open") || !strings.Contains(pollURL, "search=pur") {
		t.Fatalf("poll URL should be the current list URL, got %q", pollURL)
	}
	if !strings.Contains(page, `hx-select=".filament-table-wrapper"`) {
		t.Errorf("polling should swap only the table:\n%s", page)
	}

	code, out := relDo(t, app, "GET", "/admin/api/resources/docs", "", nil)
	if code != http.StatusOK || out["poll"] != "10s" {
		t.Fatalf("API list should say how often to poll: %d %v", code, out)
	}

	// Without Poll neither appears.
	plain := newPollingApp(t, "")
	if page := newWebClient(t, plain).do("GET", "/admin/docs", nil).Body.String(); strings.Contains(page, "hx-trigger") || strings.Contains(page, "hx-get") {
		t.Errorf("an unpolled list must not poll:\n%s", page)
	}
	if _, out := relDo(t, plain, "GET", "/admin/api/resources/docs", "", nil); out["poll"] != nil {
		t.Errorf("an unpolled list must not send poll: %v", out)
	}
}
