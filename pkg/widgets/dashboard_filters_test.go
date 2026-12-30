package widgets_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/widgets"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func TestDashboardFilters(t *testing.T) {
	asked := 0
	p := filament.NewPanel("shop").Path("/shop").DashboardFilters(func(*filament.Context) []filament.DashboardFilter {
		asked++
		return []filament.DashboardFilter{
			{Name: "branch", Label: "Branch", Default: "2", Options: []filament.DashboardOption{{Value: "1", Label: "Galle"}, {Value: "2", Label: "Kandy <b>"}}},
			{Name: "till", Label: "Till", Options: []filament.DashboardOption{{Value: "a", Label: "Only one"}}},
			{Name: "none", Label: "Nothing"},
		}
	})
	p.Widget(widgets.NewStatsOverviewWidget(func(ctx *filament.Context) []widgets.Stat {
		return []widgets.Stat{*widgets.NewStat("Branch", "branch "+filament.DashboardChoice(ctx, "branch")+filament.DashboardChoice(ctx, "till")+filament.DashboardChoice(ctx, "none")+filament.DashboardChoice(ctx, "other"))}
	}))
	p.Widget(widgets.NewChartWidget("Sales", widgets.ChartTypeBar).WidgetID("sales").Description("not this").DescriptionUsing(func(ctx *filament.Context) string {
		return "about " + filament.DashboardChoice(ctx, "branch")
	}).Data(func(ctx *filament.Context) widgets.ChartData {
		return widgets.ChartData{Labels: []string{"of " + filament.DashboardChoice(ctx, "branch")}}
	}))
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	get := func(path string) string {
		t.Helper()
		asked = 0
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", "/shop"+path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		if asked != 1 {
			t.Errorf("%s: asked for the filters %d times", path, asked)
		}
		return w.Body.String()
	}
	for query, want := range map[string]string{"": "branch 2a", "?filter_branch=1": "branch 1a", "?filter_branch=9&filter_till=9": "branch 2a"} {
		body := get("/api/widgets" + query)
		if !strings.Contains(body, want) || !strings.Contains(body, `"description":"about `+want[7:8]+`"`) {
			t.Errorf("%q: no %q in %s", query, want, body)
		}
		var got struct {
			Filters []struct {
				Name, Label, Value string
				Options            []filament.DashboardOption
			}
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Filters) != 1 || got.Filters[0].Value != want[7:8] || len(got.Filters[0].Options) != 2 {
			t.Errorf("%q: %+v", query, got.Filters)
		}
	}
	if body := get("/api/widgets/sales/data?filter=30d&filter_branch=1"); !strings.Contains(body, "of 1") {
		t.Errorf("the chart does not know the choice: %s", body)
	}
	if body := get("/api/schema"); !strings.Contains(body, `"dashboard_filters":[{`) {
		t.Error("the schema has no filters")
	}
	if body := get("?filter_branch=1"); !strings.Contains(body, `<option value="1" selected>Galle</option>`) || !strings.Contains(body, "Kandy &lt;b&gt;") || strings.Contains(body, "Only one") {
		t.Error("the web dashboard has the wrong filters")
	}
}

func TestBreakdownLinksAndTableColors(t *testing.T) {
	b := widgets.NewBreakdownWidget("Orders").Items(func(*filament.Context) []widgets.BreakdownItem {
		return []widgets.BreakdownItem{{Label: "Paid", Value: 3, URL: "/shop/orders?filter_status=paid&x=1"}, {Label: "Open", Value: 1}}
	})
	if html := b.Render(nil); !strings.Contains(html, `<a href="/shop/orders?filter_status=paid&amp;x=1">Paid</a>`) || strings.Contains(html, ">Open</a>") {
		t.Error(html)
	}
	w := widgets.NewTableWidget("Orders").Columns(widgets.TableWidgetColumn{Name: "status", Label: "Status", Wrap: true, Colors: map[string]string{"Paid": "success"}}, widgets.TableWidgetColumn{Name: "no"}).
		Rows(func(*filament.Context) []map[string]any {
			return []map[string]any{{"status": "Paid"}, {"status": "Open"}}
		})
	cols := w.ToWidgetDTO(nil)["columns"].([]map[string]any)
	if cols[0]["wrap"] != true || cols[0]["colors"].(map[string]string)["Paid"] != "success" || cols[1]["wrap"] != nil || cols[1]["colors"] != nil {
		t.Errorf("%v", cols)
	}
	if html := w.Render(nil); !strings.Contains(html, `<span class="badge badge-success">Paid</span>`) || strings.Contains(html, `badge-success">Open`) {
		t.Error(html)
	}
}
