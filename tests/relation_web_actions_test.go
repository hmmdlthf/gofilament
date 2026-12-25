package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/golaravel"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

type relActApp struct {
	*golaravel.Engine
	ran     []string
	rows    []string
	mayEdit bool
	// openActions lets the row actions run on parents nobody may edit
	openActions func()
	cookies     map[string]*http.Cookie
}

func newRelActApp(t *testing.T) *relActApp {
	t.Helper()
	type row struct{ ID, Name string }
	a := &relActApp{mayEdit: true, rows: []string{"1", "2", "3"}, cookies: map[string]*http.Cookie{}}
	id := func(r row) string { return r.ID }
	rel := filament.NewRelationManager[row]("parts", "Parts").RecordID(id).
		Table(func(tb *tables.Table[row]) *tables.Table[row] {
			return tb.Columns(tables.TextColumn[row]("name")).
				Actions(
					tables.Action[row]("price").Label("Set price").
						Visible(func(r row) bool { return id(r) != "3" }).
						Form(func(f *forms.Form) *forms.Form {
							return f.Schema(forms.TextInput("net").Required().Live().AfterStateUpdated(func(state any, f *forms.Form) {
								f.SetState("gross", fmt.Sprint(state, "+tax"))
							}), forms.TextInput("gross"))
						}).
						Handle(func(_ context.Context, r row, data map[string]any) error {
							if data["net"] == "bad" {
								return errors.New("no such price")
							}
							a.ran = append(a.ran, fmt.Sprint("price ", id(r), " ", data["net"]))
							return nil
						}).SuccessMessage("Price set"),
					tables.Action[row]("site").Label("Site").URL(func(r row) string { return "https://x.test/" + id(r) }),
					tables.EditAction[row]().Label("Change").Visible(func(r row) bool { return id(r) != "2" }),
				).
				HeaderActions(tables.ExportAction[row]()).
				BulkActions(tables.DeleteBulkAction(), tables.ExportBulkAction(), tables.EditBulkAction())
		}).
		HeaderActions(filament.NewRelationAction("count_all").RequiresConfirmation().
			Handle(func(_ *filament.Context, parent string) (string, error) {
				a.ran = append(a.ran, "count "+parent)
				return "3 counted", nil
			})).
		Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("name")) }).
		OnList(func(*filament.Context, string, string, string, string, int, int) ([]row, int, error) {
			var out []row
			for _, r := range a.rows {
				out = append(out, row{r, "Part " + r})
			}
			return out, len(out), nil
		}).
		OnUpdate(func(*filament.Context, string, string, map[string]any) error { return nil }).
		OnDelete(func(_ *filament.Context, parent, child string) error {
			if child == "3" {
				return errors.New("part 3 is in use")
			}
			a.ran = append(a.ran, "delete "+parent+"/"+child)
			return nil
		})
	a.openActions = func() { rel.ActionsOnReadOnlyParents() }
	res := filament.NewResource[row]("items").RecordID(id).
		OnFind(func(*filament.Context, string) (row, error) { return row{ID: "1"}, nil }).
		CanEdit(func(*filament.Context, row) bool { return a.mayEdit })
	res.Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("name")) })
	res.Relations(rel)
	a.Engine = golaravel.New()
	if err := filament.NewPanel("relact").Path("/admin").Resource(res).Register(a.Engine); err != nil {
		t.Fatal(err)
	}
	return a
}

// do sends a request with the cookies so far, as a browser would.
func (a *relActApp) do(method, path string, form url.Values, live bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if live {
		req.Header.Set("X-Filament-Live", "true")
	}
	for _, c := range a.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		a.cookies[c.Name] = c
	}
	return rec
}

func (a *relActApp) token(t *testing.T, page string) string {
	t.Helper()
	m := regexp.MustCompile(`name="_token" value="([^"]+)"`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("no CSRF token in the page")
	}
	return m[1]
}

func TestRelationTableShowsItsOwnActions(t *testing.T) {
	a := newRelActApp(t)
	body := a.do("GET", "/admin/items/1?rel_parts_sort=name", nil, false).Body.String()
	const p, q = "/admin/items/1/relations/parts", "?from=view&amp;rel_parts_sort=name"
	for _, want := range []string{
		p + "/1/actions/price" + q, "https://x.test/3", p + "/1/edit" + q, p + "/3/delete" + q,
		p + "/actions/count_all" + q, `action="` + p + "/bulk" + q + `"`, `value="delete_bulk"`, `value="export_bulk"`, ">Count all<",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, not := range []string{"/3/actions/price", `href="` + p + "/2/edit", `value="edit_bulk"`, p + "/export"} {
		if strings.Contains(body, not) {
			t.Errorf("the page has %s", not)
		}
	}
	a.mayEdit = false
	body = a.do("GET", "/admin/items/1", nil, false).Body.String()
	if strings.Contains(body, "/actions/") || strings.Contains(body, `value="delete_bulk"`) || !strings.Contains(body, "https://x.test/1") || !strings.Contains(body, `value="export_bulk"`) {
		t.Error("someone who may only see the record should get links and the export alone")
	}
}

func TestRelationRowAndHeaderActionsRunOnTheWeb(t *testing.T) {
	a := newRelActApp(t)
	const price = "/admin/items/1/relations/parts/1/actions/price?from=view&rel_parts_sort=name"
	page := a.do("GET", price, nil, false)
	tok := a.token(t, page.Body.String())
	if body := page.Body.String(); page.Code != 200 || !strings.Contains(body, `name="net"`) || !strings.Contains(body, `href="/admin/items/1?rel_parts_sort=name"`) {
		t.Fatalf("the action's page: %d", page.Code)
	}

	// typing recalculates and does not run it
	live := a.do("POST", price, url.Values{"_token": {tok}, "net": {"5"}, "gross": {""}, "_live_field": {"net"}}, true)
	if live.Code != 200 || !strings.Contains(live.Body.String(), `name="gross" value="5+tax"`) || len(a.ran) > 0 {
		t.Fatalf("live: %d, ran %v", live.Code, a.ran)
	}

	if rec := a.do("POST", price, url.Values{"net": {"5"}}, false); rec.Code != 403 {
		t.Errorf("without a token: %d", rec.Code)
	}
	for _, net := range []string{"", "bad"} {
		if rec := a.do("POST", price, url.Values{"_token": {tok}, "net": {net}, "gross": {"kept"}}, false); rec.Code != 422 || !strings.Contains(rec.Body.String(), `value="kept"`) {
			t.Errorf("net %q: %d", net, rec.Code)
		}
	}
	if rec := a.do("POST", strings.Replace(price, "/1/actions", "/3/actions", 1), url.Values{"_token": {tok}, "net": {"5"}}, false); rec.Code != 422 {
		t.Errorf("an action hidden for the record: %d", rec.Code)
	}
	if len(a.ran) > 0 {
		t.Fatalf("ran: %v", a.ran)
	}
	rec := a.do("POST", price, url.Values{"_token": {tok}, "net": {"5"}}, false)
	if loc := rec.Header().Get("Location"); rec.Code != 303 || loc != "/admin/items/1?rel_parts_sort=name" {
		t.Errorf("run: %d %s", rec.Code, loc)
	}
	if !strings.Contains(a.do("GET", "/admin/items/1", nil, false).Body.String(), "Price set") {
		t.Error("the message is not shown")
	}

	const count = "/admin/items/1/relations/parts/actions/count_all"
	if rec := a.do("GET", count, nil, false); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Run “Count all”?") {
		t.Errorf("header action page: %d", rec.Code)
	}
	if rec := a.do("POST", count, url.Values{"_token": {tok}}, false); rec.Code != 303 || rec.Header().Get("Location") != "/admin/items/1/edit" {
		t.Errorf("header action: %d", rec.Code)
	}
	if got := strings.Join(a.ran, ","); got != "price 1 5,count 1" {
		t.Errorf("ran %s", got)
	}

	a.mayEdit = false
	for _, u := range []string{price, count} {
		for _, m := range []string{"GET", "POST"} {
			if rec := a.do(m, u, url.Values{"_token": {tok}, "net": {"5"}}, false); rec.Code != 403 {
				t.Errorf("%s %s without the right to edit: %d", m, u, rec.Code)
			}
		}
	}
}

func TestRelationRowActionsOnReadOnlyParents(t *testing.T) {
	a := newRelActApp(t)
	a.mayEdit = false
	const web, api = "/admin/items/1/relations/parts", "/admin/api/resources/items/1/relations/parts"
	if rec := a.do("POST", api+"/1/actions/price", url.Values{"net": {"5"}}, false); rec.Code != 403 {
		t.Fatalf("without the option: %d", rec.Code)
	}
	a.openActions()
	body := a.do("GET", "/admin/items/1", nil, false).Body.String()
	if !strings.Contains(body, web+"/1/actions/price") {
		t.Error("the row action is not shown")
	}
	for _, not := range []string{web + "/actions/count_all", web + "/1/edit", web + "/1/delete", web + "/create", `value="delete_bulk"`} {
		if strings.Contains(body, not) {
			t.Errorf("the page has %s", not)
		}
	}
	page := a.do("GET", web+"/1/actions/price", nil, false)
	tok := a.token(t, page.Body.String())
	if rec := a.do("POST", web+"/1/actions/price", url.Values{"_token": {tok}, "net": {"5"}}, false); rec.Code != 303 {
		t.Errorf("the action on the web: %d", rec.Code)
	}
	if rec := a.do("GET", api+"/1/actions/price/form", nil, false); rec.Code != 200 {
		t.Errorf("the action's form over the API: %d", rec.Code)
	}
	if rec := a.do("POST", api+"/2/actions/price", url.Values{"net": {"6"}}, false); rec.Code != 200 {
		t.Errorf("the action over the API: %d %s", rec.Code, rec.Body)
	}
	// everything else still needs the right to edit the parent
	for _, u := range []string{web + "/actions/count_all", web + "/1/edit", web + "/1/delete", api + "/actions/count_all", api + "/1/delete"} {
		if rec := a.do("POST", u, url.Values{"_token": {tok}, "name": {"x"}}, false); rec.Code != 403 {
			t.Errorf("POST %s: %d", u, rec.Code)
		}
	}
	if got := strings.Join(a.ran, ","); got != "price 1 5,price 2 6" {
		t.Errorf("ran %s", got)
	}
}

func TestRelationBulkActionsRunOnTheWeb(t *testing.T) {
	a := newRelActApp(t)
	const bulk = "/admin/items/1/relations/parts/bulk"
	rec := a.do("POST", bulk, url.Values{"bulk_action": {"export_bulk"}, "selected_ids[]": {"1", "3"}}, false)
	if body := rec.Body.String(); rec.Code != 200 || body != "Name\nPart 1\nPart 3\n" {
		t.Errorf("export: %d %q", rec.Code, body)
	}
	rec = a.do("POST", bulk+"?from=view", url.Values{"bulk_action": {"delete_bulk"}, "selected_ids[]": {"1", "2", "3"}}, false)
	if got := strings.Join(a.ran, ","); rec.Code != 303 || rec.Header().Get("Location") != "/admin/items/1" || got != "delete 1/1,delete 1/2" {
		t.Errorf("delete: %d %s", rec.Code, got)
	}
	if !strings.Contains(a.do("GET", "/admin/items/1", nil, false).Body.String(), "2 of 3 deleted. part 3 is in use") {
		t.Error("the failed deletion is not reported")
	}
	for _, name := range []string{"edit_bulk", "nope"} {
		if rec := a.do("POST", bulk, url.Values{"bulk_action": {name}, "selected_ids[]": {"1"}}, false); rec.Code != 404 {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	if rec := a.do("POST", bulk, url.Values{"bulk_action": {"export_bulk"}}, false); rec.Code != 303 {
		t.Errorf("an export of nothing: %d", rec.Code)
	}
	a.mayEdit, a.ran = false, nil
	if rec := a.do("POST", bulk, url.Values{"bulk_action": {"delete_bulk"}, "selected_ids[]": {"1"}}, false); rec.Code != 403 || len(a.ran) > 0 {
		t.Errorf("delete without the right to edit: %d", rec.Code)
	}
}
