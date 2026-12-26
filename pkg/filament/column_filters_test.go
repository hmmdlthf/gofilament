package filament

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/tables"
	golaravel "github.com/hmmdlthf/golaravel"
)

type parcel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	City   string `json:"city"`
	Status string `json:"status"`
	Weight int    `json:"weight"`
}

// parcelApp has a list without a word about column filters; the panel turns
// them on.
func parcelApp(t *testing.T, allowed bool) (*golaravel.Engine, *map[string]string) {
	t.Helper()
	all := []parcel{{"1", "Lamp", "galle", "sent", 5}, {"2", "Lamp shade", "kandy", "sent", 9}, {"3", "Chair", "galle", "lost", 20}}
	asked := map[string]string{}
	res := NewResource[parcel]("parcels").
		CanViewAny(func(*Context) bool { return allowed }).
		Table(func(tb *tables.Table[parcel]) *tables.Table[parcel] {
			return tb.Columns(
				tables.TextColumn[parcel]("name").Sortable(),
				tables.BadgeColumn[parcel]("city").Labels(map[string]string{"galle": "Galle", "kandy": "Kandy", "jaffna": "Jaffna"}),
				tables.TextColumn[parcel]("status"),
				tables.TextColumn[parcel]("weight").Money("LKR"),
			).AdvancedSearchable("name", "city", "weight").
				Filters(tables.SelectFilter("status").Options(map[string]string{"sent": "Sent", "lost": "Lost"}))
		}).
		OnList(func(ctx *Context, search, sort, dir string, page, perPage int, filters map[string]string) ([]parcel, int, error) {
			for k := range asked {
				delete(asked, k)
			}
			for k, v := range filters {
				asked[k] = v
			}
			var out []parcel
			for _, p := range all {
				if s := filters["status"]; s != "" && s != p.Status {
					continue
				}
				if strings.Contains(filters["_advanced_search"], `"galle"`) && p.City != "galle" {
					continue
				}
				out = append(out, p)
			}
			return out, len(out), nil
		})
	app := golaravel.New()
	if err := NewPanel("admin").Path("/admin").ColumnFilters().Resources(res).Register(app); err != nil {
		t.Fatal(err)
	}
	return app, &asked
}

func rulesOf(t *testing.T, filters map[string]string) []tables.AdvancedSearchRule {
	t.Helper()
	var c tables.AdvancedSearchCondition
	if err := json.Unmarshal([]byte(filters["_advanced_search"]), &c); err != nil {
		t.Fatalf("no rules in %v", filters)
	}
	return c.Rules
}

func TestColumnFiltersOfAResource(t *testing.T) {
	app, asked := parcelApp(t, true)
	body := reportGet(t, app, "/admin/parcels?filter_city=galle&filter_name=lam&filter_weight_from=5&filter_status=sent")
	for _, want := range []string{`data-colf="name"`, `data-colf="city"`, `data-colf="status"`, `data-colf="weight"`, `data-colf-pop="city"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the list lacks %s", want)
		}
	}
	if strings.Contains(body, "data-adv-fields") {
		t.Error("the refined search is still over the table")
	}
	// the list gets the columns' own filters as the rules it already knows
	if (*asked)["status"] != "sent" || (*asked)["city"] != "" || (*asked)["name"] != "" {
		t.Errorf("asked for %v", *asked)
	}
	got := map[string]string{}
	for _, r := range rulesOf(t, *asked) {
		got[r.Field] = r.Operator + " " + r.Value + strings.Join(r.Values, ",")
	}
	if got["city"] != "in galle" || got["name"] != "contains lam" || !strings.HasSuffix(got["weight"], " 5") {
		t.Errorf("rules %v", got)
	}

	// rules of a saved link stay, and one more is added
	reportGet(t, app, "/admin/parcels?filter_city=galle&advanced_search="+url.QueryEscape(`{"conjunction":"AND","rules":[{"field":"name","operator":"starts_with","value":"L"}]}`))
	if r := rulesOf(t, *asked); len(r) != 2 || r[0].Operator != "starts_with" || r[1].Field != "city" {
		t.Errorf("rules %v", r)
	}
	// rules of which one is enough can't be narrowed: they stay as they were
	body = reportGet(t, app, "/admin/parcels?advanced_search="+url.QueryEscape(`{"conjunction":"OR","rules":[{"field":"name","operator":"contains","value":"a"},{"field":"city","operator":"contains","value":"b"}]}`))
	if !strings.Contains(body, "data-adv-fields") || strings.Contains(body, `data-colf="city"`) || !strings.Contains(body, `data-colf="status"`) {
		t.Error("an either-or search should keep the refined search and the declared filters")
	}
}

func TestColumnFilterValues(t *testing.T) {
	app, _ := parcelApp(t, true)
	// the values of one column count the rows the other filters leave
	body := reportGet(t, app, "/admin/parcels?filter_status=sent&_filter_values=city")
	if !strings.Contains(body, "Galle") || !strings.Contains(body, "Kandy") || strings.Contains(body, "Jaffna") || strings.Contains(body, "<table") {
		t.Errorf("values: %s", body)
	}
	body = reportGet(t, app, "/admin/parcels?filter_status=sent&_filter_values=status")
	if !strings.Contains(body, `type="radio"`) || !strings.Contains(body, `refined-count">2<`) || !strings.Contains(body, `refined-count">1<`) {
		t.Errorf("a filter with one choice: %s", body)
	}

	var api struct{ Values []tables.ValueCount }
	if err := json.Unmarshal([]byte(reportGet(t, app, "/admin/api/resources/parcels?filter_status=lost&_filter_values=city")), &api); err != nil {
		t.Fatal(err)
	}
	if len(api.Values) != 1 || api.Values[0].Label != "Galle" || api.Values[0].Count == nil || *api.Values[0].Count != 1 {
		t.Errorf("api values %+v", api.Values)
	}

	schema := reportGet(t, app, "/admin/api/schema")
	for _, want := range []string{`"column_filters":true`, `"derived":true`, `"type":"text"`} {
		if !strings.Contains(schema, want) {
			t.Errorf("the schema lacks %s", want)
		}
	}
	for path, code := range map[string]int{"/admin/api/resources/parcels?_filter_values=nope": 404, "/admin/parcels?_filter_values=nope": 404} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != code {
			t.Errorf("%s = %d, want %d", path, w.Code, code)
		}
	}
	closed, _ := parcelApp(t, false)
	for _, path := range []string{"/admin/api/resources/parcels?_filter_values=city", "/admin/parcels?_filter_values=city"} {
		w := httptest.NewRecorder()
		closed.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 403 {
			t.Errorf("%s for someone who may not list = %d", path, w.Code)
		}
	}
}

func TestEmbeddedListIsOnlyTheTable(t *testing.T) {
	app, _ := reportApp(t)
	body := reportGet(t, app, "/admin/reports/who-owes?period=2026-11&perPage=10&_embed=1")
	if strings.Contains(body, "<html") || strings.Contains(body, `id="above"`) || !strings.Contains(body, `data-colf="status"`) || !strings.Contains(body, "Student 01") {
		t.Errorf("embedded: %.300s", body)
	}
}

func TestColumnFilterAsksForAValue(t *testing.T) {
	app, asked := parcelApp(t, true)
	body := reportGet(t, app, "/admin/parcels?filter_weight_is=filled&filter_weight_to=9")
	for _, want := range []string{`name="filter_weight_is" value="filled" checked`, "Empty or 0", "data-colf-pick", `data-raw="5"`, "until 9, has a value"} {
		if !strings.Contains(body, want) {
			t.Errorf("the list lacks %s", want)
		}
	}
	if r := rulesOf(t, *asked); len(r) != 2 || r[0].Operator != "has_value" || r[0].Field != "weight" || r[1].Operator != "less_or_equal" {
		t.Errorf("rules %v", r)
	}
	if body = reportGet(t, app, "/admin/parcels?filter_weight_is=empty"); !strings.Contains(body, "empty or 0") {
		t.Error("no chip for the empty ones")
	}
	reportGet(t, app, "/admin/api/resources/parcels?filter_weight=,,empty")
	if r := rulesOf(t, *asked); len(r) != 1 || r[0].Operator != "no_value" {
		t.Errorf("rules %v", r)
	}
	if schema := reportGet(t, app, "/admin/api/schema"); !strings.Contains(schema, `"has_value":true`) {
		t.Error("the schema doesn't say that the range asks for a value")
	}
}

func TestDeclaredRangeKeepsItsBounds(t *testing.T) {
	tb := tables.New[parcel]().Columns(tables.TextColumn[parcel]("weight").Money("LKR")).AdvancedSearchable("weight").
		Filters(tables.NumberRangeFilter("heavy").Column("weight")).ColumnFilters().ResolveColumnFilters()
	got := tb.DerivedFiltersAsRules(map[string]string{"heavy": "3,,filled"})
	if got["heavy"] != "3," || !strings.Contains(got["_advanced_search"], "has_value") {
		t.Errorf("%v", got)
	}
}

func TestTextFilterTakesACell(t *testing.T) {
	app, _ := parcelApp(t, true)
	body := reportGet(t, app, "/admin/parcels")
	for _, want := range []string{`data-colf-pick="search"`, `data-raw="Lamp shade"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the list lacks %s", want)
		}
	}
	if strings.Contains(body, `data-raw="galle"`) {
		t.Error("a column with values to tick has nothing to pick")
	}
}

func TestListValues(t *testing.T) {
	all := make([]parcel, MaxFacetScan+7)
	for i := range all {
		all[i] = parcel{ID: fmt.Sprint(i), Name: "Perera, A"}
	}
	all[0].Name = "Silva"
	var asked map[string]string
	res := NewResource[parcel]("parcels").
		CanViewAny(func(*Context) bool { return true }).
		Table(func(tb *tables.Table[parcel]) *tables.Table[parcel] {
			return tb.Columns(tables.TextColumn[parcel]("name")).AdvancedSearchable("name").ListValues("name")
		}).
		// a list that gives no more than 1,000 rows whatever it is asked for
		OnList(func(ctx *Context, search, sort, dir string, page, perPage int, filters map[string]string) ([]parcel, int, error) {
			asked = filters
			from := min((page-1)*min(perPage, 1000), len(all))
			return all[from:min(from+min(perPage, 1000), len(all))], len(all), nil
		})
	app := golaravel.New()
	if err := NewPanel("admin").Path("/admin").ColumnFilters().Resources(res).Register(app); err != nil {
		t.Fatal(err)
	}
	var api struct{ Values []tables.ValueCount }
	if err := json.Unmarshal([]byte(reportGet(t, app, "/admin/api/resources/parcels?_filter_values=name")), &api); err != nil {
		t.Fatal(err)
	}
	if len(api.Values) != 2 || api.Values[0].Label != "Perera, A" || *api.Values[0].Count != MaxFacetScan+6 || *api.Values[1].Count != 1 {
		t.Fatalf("values %+v", api.Values)
	}
	// a value with a comma stays one value
	body := reportGet(t, app, "/admin/parcels?filter_name="+url.QueryEscape(api.Values[0].Value))
	if r := rulesOf(t, asked); len(r) != 1 || r[0].Operator != "in" || len(r[0].Values) != 1 || r[0].Values[0] != "Perera, A" {
		t.Errorf("rules %+v", r)
	}
	if !strings.Contains(body, "Perera, A") || strings.Contains(body, "Contains…") {
		t.Error("the heading should list the values")
	}
}
