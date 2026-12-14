package tables

import (
	"net/url"
	"strings"
	"testing"
)

func TestFilterChips(t *testing.T) {
	type row struct{}
	vals := FilterValues(url.Values{
		"filter_status":       {"open"},
		"filter_city":         {"colombo", "kandy"},
		"filter_created_from": {"2026-01-01"},
		"filter_paid":         {"true"},
	})
	tbl := New[row]().Filters(
		SelectFilter("status").Label("Status").Options(map[string]string{"open": "Open", "closed": "Closed"}),
		RefinedFilter("city").Label("City").Options(map[string]string{"colombo": "Colombo", "kandy": "Kandy"}),
		DateRangeFilter("created").Label("Created"),
		TernaryFilter("paid").Label("Paid").TrueLabel("Yes"),
	)
	tbl.SetData(nil, 0, 1, 15, "fee", "name", "desc", vals)
	out := tbl.filterChipsHTML("/admin/x")
	for _, want := range []string{
		`<b>Status</b> Open`, `<b>City</b> Colombo`, `<b>City</b> Kandy`,
		`<b>Created</b> from 2026-01-01`, `<b>Paid</b> Yes`, `Clear filters`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	// Removing Colombo keeps Kandy and every other filter, plus search and sort.
	chips := tbl.filterChips("/admin/x")
	var href string
	for _, c := range chips {
		if c.value == "Colombo" {
			href = c.href
		}
	}
	u, _ := url.Parse(href)
	q := u.Query()
	if got := q["filter_city"]; len(got) != 1 || got[0] != "kandy" {
		t.Errorf("city = %v", got)
	}
	if q.Get("filter_status") != "open" || q.Get("filter_created_from") != "2026-01-01" || q.Get("search") != "fee" || q.Get("sort") != "name" {
		t.Errorf("other state lost: %s", href)
	}
	if strings.Contains(tbl.clearFiltersHref("/admin/x"), "filter_") || !strings.Contains(tbl.clearFiltersHref("/admin/x"), "search=fee") {
		t.Errorf("clear = %s", tbl.clearFiltersHref("/admin/x"))
	}
	SetEmpty := New[row]().Filters(SelectFilter("s"))
	if SetEmpty.filterChipsHTML("/x") != "" {
		t.Error("no chips without active filters")
	}
}
