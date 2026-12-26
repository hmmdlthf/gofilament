package tables

import (
	"net/url"
	"strings"
	"testing"
)

func TestDateRangeHasPresetsAndNumberRangeDoesNot(t *testing.T) {
	d := DateRangeFilter("created").Render("")
	for _, want := range []string{`data-range-preset`, `value="month"`, `value="lastmonth"`, `value="quarter"`, `value="clear"`} {
		if !strings.Contains(d, want) {
			t.Errorf("date range missing %q", want)
		}
	}
	if strings.Contains(NumberRangeFilter("amount").Render(""), "data-range-preset") {
		t.Error("number ranges have no date presets")
	}
}

func TestTableToolbarHasDensityToggle(t *testing.T) {
	type row struct{}
	out := New[row]().Columns(TextColumn[row]("name")).Render("/admin/x")
	if !strings.Contains(out, `data-width-toggle`) {
		t.Error("toolbar has no button for narrow columns")
	}
	if !strings.Contains(out, `data-density-toggle`) || !strings.Contains(out, `data-col="name"`) {
		t.Errorf("toolbar or column marker missing: %s", out)
	}
}

func TestAdvancedSearchChips(t *testing.T) {
	type row struct{}
	adv := `{"conjunction":"OR","rules":[{"field":"amount","operator":"greater_than","value":"500"},{"field":"city","operator":"in","values":["Kandy","Galle"]}]}`
	tbl := New[row]().Columns(TextColumn[row]("amount"), TextColumn[row]("city"))
	tbl.SetData(nil, 0, 1, 15, "", "", "", map[string]string{"_advanced_search": adv})
	out := tbl.filterChipsHTML("/admin/x")
	for _, want := range []string{`<b>Amount</b> &gt; 500`, `<b>City</b> or in Kandy, Galle`, `Clear filters`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	chips := tbl.filterChips("/admin/x")
	u, _ := url.Parse(chips[0].href) // remove the amount rule
	left := u.Query().Get("advanced_search")
	if !strings.Contains(left, `"city"`) || strings.Contains(left, `"amount"`) || !strings.Contains(left, `"OR"`) {
		t.Errorf("rest = %s", left)
	}
	u, _ = url.Parse(chips[1].href) // remove the last one: no advanced search left
	if u.Query().Has("advanced_search") && strings.Contains(u.Query().Get("advanced_search"), "city") {
		t.Errorf("last rule should keep only amount: %s", u.Query().Get("advanced_search"))
	}
	if strings.Contains(tbl.clearFiltersHref("/admin/x"), "advanced_search") {
		t.Error("clear drops the advanced search")
	}
	if !strings.Contains(tbl.Render("/admin/x"), `name="advanced_search"`) {
		t.Error("the filter form must carry the advanced search")
	}
}
