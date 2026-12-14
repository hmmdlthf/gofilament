package tables

import (
	"strings"
	"testing"
)

func TestRefinedFilterPopover(t *testing.T) {
	f := RefinedFilter("city").Label("City").Options(map[string]string{"colombo": "Colombo", "kandy": "Kandy"}).Counts(map[string]int{"colombo": 4})
	out := f.Render("kandy")
	for _, want := range []string{`<summary class="form-control refined-summary">Kandy</summary>`, `name="filter_city" value="kandy" checked`, `refined-count">4<`, `type="submit"`, `data-refined-clear`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if strings.Contains(out, "onchange") || strings.Contains(out, "data-refined-search") {
		t.Errorf("no auto-submit, and no search box for two options: %s", out)
	}
	many := map[string]string{}
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		many[k] = strings.ToUpper(k)
	}
	if got := RefinedFilter("x").Options(many).Render("a,b"); !strings.Contains(got, "2 selected") || !strings.Contains(got, "data-refined-search") {
		t.Errorf("summary or search missing: %s", got)
	}
}
