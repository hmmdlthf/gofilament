package tables

import (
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
	if !strings.Contains(out, `data-density-toggle`) || !strings.Contains(out, `data-col="name"`) {
		t.Errorf("toolbar or column marker missing: %s", out)
	}
}
