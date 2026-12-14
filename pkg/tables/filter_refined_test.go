package tables

import (
	"strconv"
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

func TestRefinedApplyFacets(t *testing.T) {
	f := RefinedFilter("city").Options(map[string]string{"colombo": "Colombo", "galle": "Galle"})
	f.ApplyFacets(map[string]int{"colombo": 4, "kandy": 9, "jaffna": 9}, "matara")
	var got []string
	for _, o := range f.GetOptions() {
		got = append(got, o.Value+":"+strconv.Itoa(o.Count))
	}
	want := "colombo:4 galle:0 jaffna:9 kandy:9 matara:0"
	if strings.Join(got, " ") != want {
		t.Errorf("got %q, want %q", strings.Join(got, " "), want)
	}
	if !strings.Contains(f.Render("matara"), `value="matara" checked`) {
		t.Error("a chosen value with no matches stays tickable")
	}
}
