package filament

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/tables"
	golaravel "github.com/hmmdlthf/golaravel"
)

type debtor struct {
	ID, Name, Status string
	Owes             int
}

func reportApp(t *testing.T) (*golaravel.Engine, *[]ReportQuery) {
	t.Helper()
	var asked []ReportQuery
	rows := func() []debtor {
		var out []debtor
		for i := 1; i <= 60; i++ {
			out = append(out, debtor{fmt.Sprint(i), fmt.Sprintf("Student %02d <b>", i), []string{"active", "left"}[i%2], i * 1000})
		}
		return out
	}()
	p := NewPanel("admin").Path("/admin").RememberColumns(nil).SavedViews(nil)
	p.Page(NewReport[debtor]("reports/who-owes", "Who owes").Description("Everyone with a balance.").
		Keep("period").DefaultSort("owes", "desc").
		RecordID(func(d debtor) string { return d.ID }).
		Table(func(ctx *Context, tb *tables.Table[debtor]) *tables.Table[debtor] {
			return tb.Columns(
				tables.ReportColumn("name", "Student", func(d debtor) string { return html.EscapeString(d.Name) }).Fixed(),
				tables.ReportColumn("status", "Status", func(d debtor) string { return d.Status }).Options(map[string]string{"active": "Active", "left": "Left"}),
				tables.ReportColumn("owes", "Owes", func(d debtor) string { return fmt.Sprintf("%d,000", d.Owes/1000) }).Number().Export(func(d debtor) string { return fmt.Sprint(d.Owes) }),
				tables.ReportColumn("note", "Note", func(d debtor) string { return "n" + d.ID }).Optional().Sortable(false),
			).Filters(tables.RefinedFilter("status").Options(map[string]string{"active": "Active", "left": "Left"})).
				RowURL(func(d debtor) string { return "/admin/students/" + d.ID })
		}).
		Rows(func(ctx *Context, q ReportQuery) ([]debtor, int, error) {
			asked = append(asked, q)
			from := min((q.Page-1)*q.PerPage, len(rows))
			return rows[from:min(from+q.PerPage, len(rows))], len(rows), nil
		}).
		Totals(func(ctx *Context, q ReportQuery) (map[string]string, error) {
			return map[string]string{"owes": "1,830,000"}, nil
		}).
		FacetCounts(func(ctx *Context, col string, q ReportQuery) (map[string]int, error) {
			return map[string]int{"active": 30, "left": 30}, nil
		}).
		Above(func(ctx *Context) (string, error) { return `<p id="above"></p>`, nil }))
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app, &asked
}

func reportGet(t *testing.T, app http.Handler, target string) string {
	t.Helper()
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
	if w.Code != 200 {
		t.Fatalf("GET %s = %d: %s", target, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func TestReportPage(t *testing.T) {
	app, asked := reportApp(t)
	body := reportGet(t, app, "/admin/reports/who-owes?period=2026-11&search=stu&filter_status=active&perPage=10")
	for _, want := range []string{
		"Everyone with a balance.", `id="above"`, "Student 01 &lt;b&gt;", `data-href="/admin/students/1"`, "1,830,000",
		`data-fold-cards="6"`, `class="gf-num"`, "1–10 of 60", `data-colf="status"`, `data-colf="owes"`, "gf-sort-menu", "gf-per-page",
		`<input type="hidden" name="period" value="2026-11" />`, `<input type="hidden" name="perPage" value="10" />`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the report lacks %q", want)
		}
	}
	if strings.Contains(body, "/create") {
		t.Error("a report offers New")
	}
	q := (*asked)[0]
	if q.Search != "stu" || q.Sort != "owes" || q.Direction != "desc" || q.PerPage != 10 || q.Filters["status"] != "active" {
		t.Errorf("asked %+v", q)
	}
	// every link of the list keeps the month, the search and the filter
	links := regexp.MustCompile(`href="(/admin/reports/who-owes\?[^"]*)"`).FindAllStringSubmatch(body, -1)
	sorts := 0
	for _, l := range links {
		u, _ := url.Parse(html.UnescapeString(l[1]))
		if u.Query().Get("period") != "2026-11" {
			t.Errorf("%s lost the month", l[1])
		}
		if u.Query().Get("sort") == "name" {
			sorts++
			if u.Query().Get("search") != "stu" || u.Query().Get("filter_status") != "active" || u.Query().Get("perPage") != "10" {
				t.Errorf("sorting loses the list's state: %s", l[1])
			}
		}
		if u.Query().Get("sort") == "note" {
			t.Error("a column that can't be sorted has a sort link")
		}
	}
	if sorts != 4 { // heading, phone menu, and both ways in the heading's window
		t.Errorf("%d sort links for the name, want 4", sorts)
	}
}

func TestReportExportHasEveryRowAndPlainFigures(t *testing.T) {
	app, _ := reportApp(t)
	csv := reportGet(t, app, "/admin/reports/who-owes/export?format=csv")
	lines := strings.Split(strings.TrimSpace(csv), "\n")
	if len(lines) != 61 || strings.TrimSpace(lines[0]) != "Student,Status,Owes" || strings.TrimSpace(lines[1]) != "Student 01 <b>,left,1000" {
		t.Errorf("%d lines, %q, %q", len(lines), lines[0], lines[1])
	}
	csv = reportGet(t, app, "/admin/reports/who-owes/export?format=csv&columns=name,note")
	if !strings.HasPrefix(csv, "Student,Note") {
		t.Errorf("columns asked for: %.40q", csv)
	}
}

func TestReportRefusesWithoutAccess(t *testing.T) {
	p := NewPanel("admin").Path("/admin").Page(NewReport[debtor]("r", "R").
		CanAccess(func(*Context) bool { return false }).
		Rows(func(*Context, ReportQuery) ([]debtor, int, error) { t.Error("rows were read"); return nil, 0, nil }))
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"/admin/r", "/admin/r/export"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", u, nil))
		if w.Code != http.StatusForbidden {
			t.Errorf("%s = %d", u, w.Code)
		}
	}
}

func TestMemoryColumnStore(t *testing.T) {
	s, ctx := NewMemoryColumnStore(), t.Context()
	_ = s.SaveColumns(ctx, "1", "orders", []string{"a", "b"})
	if got, _ := s.Columns(ctx, "1", "orders"); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("got %v", got)
	}
	if got, _ := s.Columns(ctx, "2", "orders"); got != nil {
		t.Errorf("another user got %v", got)
	}
	_ = s.SaveColumns(ctx, "1", "orders", nil)
	if got, _ := s.Columns(ctx, "1", "orders"); got != nil {
		t.Errorf("after a reset %v", got)
	}
}
