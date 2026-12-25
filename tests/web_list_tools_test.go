package tests

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

type toolItem struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Price int    `json:"price"`
}

type listCall struct {
	perPage int
	filters map[string]string
}

func newToolsApp(t *testing.T, store filament.ColumnStore) (*golaravel.Engine, *[]listCall) {
	t.Helper()
	var calls []listCall
	res := filament.NewResource[*toolItem]("goods").PluralModelName("Goods")
	res.Table(func(tb *tables.Table[*toolItem]) *tables.Table[*toolItem] {
		return tb.Columns(
			tables.TextColumn[*toolItem]("name").Sortable().AdvancedSearchable(),
			tables.TextColumn[*toolItem]("price").Money("LKR").Sortable().AdvancedSearchable().Toggleable(),
		).PerPage(25).PerPageOptions(10, 25, 50)
	})
	res.OnList(func(ctx *filament.Context, search, sort, dir string, page, perPage int, filters map[string]string) ([]*toolItem, int, error) {
		calls = append(calls, listCall{perPage, filters})
		return []*toolItem{{1, "Pen", 100}, {2, "Ink", 200}}, 90, nil
	})
	p := filament.NewPanel("admin").Path("/admin").
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "" {
				return nil, errors.New("no token")
			}
			return &filament.PanelUser{ID: token, Login: token}, nil
		}).
		SavedViews(nil).RememberColumns(store).Resource(res)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app, &calls
}

func toolsGet(app http.Handler, user, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "http://example.com"+target, nil)
	req.Header.Set("Authorization", "Bearer "+user)
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	return rec
}

func TestWebListRefinedSearchAndPageSize(t *testing.T) {
	app, calls := newToolsApp(t, nil)
	adv := `{"conjunction":"AND","rules":[{"field":"price","operator":"between","values":["50","150"]}]}`
	body := toolsGet(app, "ann", "/admin/goods?search=pe&perPage=10&advanced_search="+url.QueryEscape(adv)).Body.String()
	last := (*calls)[len(*calls)-1]
	if last.perPage != 10 || last.filters["_advanced_search"] == "" {
		t.Errorf("asked for %+v", last)
	}
	for _, want := range []string{"data-adv-fields", "gf-adv-count", "gf-per-page", "gf-sort-menu", "between 50 – 150"} {
		if !strings.Contains(body, want) {
			t.Errorf("the list lacks %q", want)
		}
	}
	n := 0
	for _, l := range regexp.MustCompile(`href="(/admin/goods\?[^"]*)"`).FindAllStringSubmatch(body, -1) {
		u, _ := url.Parse(html.UnescapeString(l[1]))
		if u.Query().Get("sort") != "price" {
			continue
		}
		if n++; u.Query().Get("advanced_search") == "" || u.Query().Get("search") != "pe" || u.Query().Get("perPage") != "10" {
			t.Errorf("sorting loses the list's state: %s", l[1])
		}
	}
	if n == 0 {
		t.Error("no link sorts by price")
	}
	toolsGet(app, "ann", "/admin/goods")
	if got := (*calls)[len(*calls)-1].perPage; got != 25 {
		t.Errorf("the table's own page size is 25, asked for %d", got)
	}
	toolsGet(app, "ann", "/admin/goods?perPage=1000000&page=-3")
	if got := (*calls)[len(*calls)-1].perPage; got != 500 {
		t.Errorf("a page of a million rows asked for %d", got)
	}
}

func TestWebListRemembersColumns(t *testing.T) {
	store := filament.NewMemoryColumnStore()
	app, _ := newToolsApp(t, store)
	first := toolsGet(app, "ann", "/admin/goods")
	m := regexp.MustCompile(`name="_token" value="([^"]+)"`).FindStringSubmatch(first.Body.String())
	if m == nil {
		t.Fatal("no token on the page")
	}
	post := func(columns, token string) int {
		form := url.Values{"columns": {columns}, "_token": {token}}
		req := httptest.NewRequest("POST", "http://example.com/admin/goods/columns", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Bearer ann")
		for _, c := range first.Result().Cookies() {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := post("name", "wrong"); code != http.StatusForbidden {
		t.Errorf("without the page's token: %d", code)
	}
	if code := post("name,secret", m[1]); code != http.StatusOK {
		t.Fatalf("save: %d", code)
	}
	if got, _ := store.Columns(t.Context(), "ann", "goods"); fmt.Sprint(got) != "[name]" {
		t.Errorf("kept %v", got)
	}
	header := func(user string) string {
		return strings.SplitN(toolsGet(app, user, "/admin/goods/export?format=csv").Body.String(), "\n", 2)[0]
	}
	if h := strings.TrimSpace(header("ann")); h != "Name" {
		t.Errorf("ann's download has %q", h)
	}
	if h := strings.TrimSpace(header("bob")); h != "Name,Price" {
		t.Errorf("bob's download has %q", h)
	}
	if code := post("nothing", m[1]); code != http.StatusUnprocessableEntity {
		t.Errorf("no known column: %d", code)
	}
	if code := post("", m[1]); code != http.StatusOK {
		t.Errorf("reset: %d", code)
	}
	if got, _ := store.Columns(t.Context(), "ann", "goods"); got != nil {
		t.Errorf("after a reset %v", got)
	}
}
