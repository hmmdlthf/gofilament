package tests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

func newPagePanel(t *testing.T, pages ...filament.PageInterface) *webClient {
	t.Helper()
	app := golaravel.New()
	p := filament.NewPanel("admin").Path("/admin").Login().AuthValidator(loginValidator).Pages(pages...)
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return newWebClient(t, app)
}

func TestPageNeedsSignIn(t *testing.T) {
	ran := false
	pg := filament.NewPage("revenue", "Revenue").
		Content(func(ctx *filament.Context) (string, error) { ran = true; return "<p>body</p>", nil }).
		Get("/:id", func(ctx *filament.Context) error { ran = true; return ctx.String(http.StatusOK, "detail") }).
		Post("/save", func(ctx *filament.Context) error { ran = true; return ctx.String(http.StatusOK, "saved") })
	w := newPagePanel(t, pg)

	for _, path := range []string{"/admin/revenue", "/admin/revenue/7"} {
		if rec := w.do("GET", path, nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/login" {
			t.Fatalf("GET %s signed out: %d %q", path, rec.Code, rec.Header().Get("Location"))
		}
	}
	if rec := w.do("POST", "/admin/revenue/save", url.Values{}); rec.Code == http.StatusOK {
		t.Fatalf("POST signed out: %d", rec.Code)
	}
	if ran {
		t.Fatal("page code ran for a signed-out visitor")
	}
}

func TestPageRendersInPanelLayout(t *testing.T) {
	pg := filament.NewPage("revenue", "Revenue").Description("Earned by month").Group("Reports").
		HeaderActions(func(ctx *filament.Context) string { return `<a class="btn" href="#x">Export</a>` }).
		Content(func(ctx *filament.Context) (string, error) {
			return `<p id="body">from=` + ctx.Query("from") + `</p>`, nil
		})
	pg.Get("/:id", func(ctx *filament.Context) error {
		return pg.Render(ctx, "Student "+ctx.Param("id"), "<p>detail</p>")
	})
	w := newPagePanel(t, pg, filament.NewPage("revenue-bridge", "Bridge"))
	webLogin(t, w)

	body := w.do("GET", "/admin/revenue?from=2026-01-01", nil).Body.String()
	for _, want := range []string{
		`<h1 class="filament-title">Revenue</h1>`, `Earned by month`, `from=2026-01-01`,
		`href="#x">Export</a>`, `filament-shell`, `/admin/assets/filament.css`, `Reports`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("page is missing %q:\n%s", want, body)
		}
	}
	detail := w.do("GET", "/admin/revenue/42", nil).Body.String()
	if !strings.Contains(detail, `<h1 class="filament-title">Student 42</h1>`) || !strings.Contains(detail, "filament-shell") {
		t.Fatalf("sub route did not render in the layout:\n%s", detail)
	}
}

func TestPagePostChecksCSRF(t *testing.T) {
	saved := ""
	pg := filament.NewPage("rules", "Rules")
	pg.Content(func(ctx *filament.Context) (string, error) {
		return `<form method="POST" action="/admin/rules/save">` + ctx.Panel().CSRFField(ctx) + `</form>`, nil
	}).Post("/save", func(ctx *filament.Context) error {
		saved = ctx.FormValue("v")
		return ctx.Redirect(http.StatusSeeOther, pg.URL(ctx.Panel()))
	})
	w := newPagePanel(t, pg)
	webLogin(t, w)

	if rec := w.do("POST", "/admin/rules/save", url.Values{"v": {"a"}}); rec.Code != http.StatusForbidden || saved != "" {
		t.Fatalf("POST without a token: %d saved=%q", rec.Code, saved)
	}
	token := w.csrfFrom(w.do("GET", "/admin/rules", nil).Body.String())
	if rec := w.do("POST", "/admin/rules/save", url.Values{"v": {"a"}, "_token": {token}}); rec.Code != http.StatusSeeOther || saved != "a" {
		t.Fatalf("POST with a token: %d saved=%q", rec.Code, saved)
	}
}

func TestPageCanAccessAndNavigation(t *testing.T) {
	open := filament.NewPage("open", "Open page")
	closed := filament.NewPage("closed", "Closed page").CanAccess(func(ctx *filament.Context) bool { return false })
	hidden := filament.NewPage("hidden", "Hidden page").HiddenFromNavigation()
	w := newPagePanel(t, open, closed, hidden)
	webLogin(t, w)

	if rec := w.do("GET", "/admin/closed", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("closed page: %d", rec.Code)
	}
	if rec := w.do("GET", "/admin/hidden", nil); rec.Code != http.StatusOK {
		t.Fatalf("hidden page: %d", rec.Code)
	}
	body := w.do("GET", "/admin/open", nil).Body.String()
	if !strings.Contains(body, "Open page") || strings.Contains(body, "Closed page") || strings.Contains(body, `href="/admin/hidden"`) {
		t.Fatalf("sidebar should list only the open page:\n%s", body)
	}
}

func TestNavigationActiveOnPathBoundary(t *testing.T) {
	w := newPagePanel(t, filament.NewPage("revenue", "Revenue"), filament.NewPage("revenue-bridge", "Bridge"))
	webLogin(t, w)
	body := w.do("GET", "/admin/revenue-bridge", nil).Body.String()
	if !strings.Contains(body, `<a href="/admin/revenue-bridge" class="nav-link active" data-guide="nav.pages.revenue-bridge">`) {
		t.Fatalf("the open page is not marked active:\n%s", body)
	}
	if !strings.Contains(body, `<a href="/admin/revenue" class="nav-link " data-guide="nav.pages.revenue">`) {
		t.Fatalf("/admin/revenue must not be active on /admin/revenue-bridge:\n%s", body)
	}
}

func webLogin(t *testing.T, w *webClient) {
	t.Helper()
	token := w.csrfFrom(w.do("GET", "/admin/login", nil).Body.String())
	rec := w.do("POST", "/admin/login", url.Values{"_token": {token}, "email": {"admin@example.com"}, "password": {"secret"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login: %d", rec.Code)
	}
}
