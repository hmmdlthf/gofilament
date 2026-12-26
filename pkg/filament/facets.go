package filament

import (
	"fmt"
	"net/http"

	"github.com/golaravel/gofilament/pkg/tables"
)

// Live counts for refined (faceted) filters.
//
// Every resource list response (GET /api/resources/{slug}) carries
// "facets": {column: {value: count}} for the table's RefinedFilters. A
// column's counts apply the search and every other active filter but not the
// column's own filter, so each option shows how many records choosing it
// would add. Options a filter does not list come from these counts.

// FacetCountsFunc counts the values of column among the records matching
// search and filters (the column's own filter is already left out). Use it
// for large tables, for example with a SQL GROUP BY.
type FacetCountsFunc func(ctx *Context, column, search string, filters map[string]string) (map[string]int, error)

// MaxFacetScan is how many records the built-in counter reads per refined
// filter through OnList. When more records match, that column's counts are
// left out; register FacetCounts to count large tables.
const MaxFacetScan = 5000

// FacetCounts counts refined filter values with fn instead of reading the
// matching records through OnList.
func (r *BaseResource[T]) FacetCounts(fn FacetCountsFunc) *BaseResource[T] {
	r.facetCounts = fn
	return r
}

// ListFacets returns the live counts of each refined filter: column ->
// value -> count (used by the API's list response).
func (r *BaseResource[T]) ListFacets(ctx *Context, search string, filters map[string]string) map[string]map[string]int {
	if r.tableBuilder == nil {
		return nil
	}
	tbl := r.resolveFilters(r.table(ctx))
	var out map[string]map[string]int
	for _, f := range tbl.GetFilters() {
		// what a column got by itself is counted when it is opened
		if f.GetType() != tables.FilterTypeRefined || tbl.IsDerivedFilter(f.GetName()) {
			continue
		}
		col := f.GetColumn()
		counts, ok := r.countFilter(ctx, tbl, f, search, filters)
		if !ok {
			continue
		}
		if out == nil {
			out = map[string]map[string]int{}
		}
		out[col] = counts
	}
	return out
}

// countFilter counts the values of a filter's column without the filter.
func (r *BaseResource[T]) countFilter(ctx *Context, tbl *tables.Table[T], f tables.FilterInterface, search string, filters map[string]string) (map[string]int, bool) {
	others := make(map[string]string, len(filters))
	for k, v := range filters {
		if k != f.GetColumn() && k != f.GetName() {
			others[k] = v
		}
	}
	return r.countFacet(ctx, tbl, f.GetColumn(), search, others)
}

func (r *BaseResource[T]) countFacet(ctx *Context, tbl *tables.Table[T], col, search string, filters map[string]string) (map[string]int, bool) {
	filters = r.listFilters(ctx, filters)
	if r.facetCounts != nil {
		counts, err := r.facetCounts(ctx, col, search, filters)
		if err == nil && tbl.ListsValues(col) {
			counts = listedCounts(counts)
		}
		return counts, err == nil
	}
	if r.onList == nil {
		return nil, false
	}
	if tbl.ListsValues(col) {
		return r.countListed(ctx, tbl, col, search, filters)
	}
	rows, total, err := r.onList(ctx, search, "", "", 1, MaxFacetScan, filters)
	if err != nil || total > MaxFacetScan {
		return nil, false
	}
	counts := map[string]int{}
	for _, rec := range rows {
		addFacetValue(counts, tbl.ExtractFieldValue(rec, col))
	}
	return counts, true
}

// countListed counts a Table.ListValues column among all the matching
// records, however many, a page at a time.
func (r *BaseResource[T]) countListed(ctx *Context, tbl *tables.Table[T], col, search string, filters map[string]string) (map[string]int, bool) {
	counts := map[string]int{}
	for page, seen := 1, 0; ; page++ {
		rows, total, err := r.onList(ctx, search, "", "", page, MaxFacetScan, filters)
		if err != nil {
			return nil, false
		}
		for _, rec := range rows {
			addFacetValue(counts, tbl.ExtractFieldValue(rec, col))
		}
		if seen += len(rows); len(rows) == 0 || seen >= total {
			return listedCounts(counts), true
		}
	}
}

func listedCounts(counts map[string]int) map[string]int {
	out := make(map[string]int, len(counts))
	for v, n := range counts {
		out[tables.ListedValue(v)] += n
	}
	return out
}

// addFacetValue counts one record's value; list values count each element.
func addFacetValue(counts map[string]int, v any) {
	switch x := v.(type) {
	case nil:
	case []string:
		for _, s := range x {
			addFacetValue(counts, s)
		}
	case []any:
		for _, s := range x {
			addFacetValue(counts, s)
		}
	default:
		if s := fmt.Sprint(x); s != "" {
			counts[s]++
		}
	}
}

// applyWebFacets gives the refined filters of the web list their live
// counts (the same ones the API sends as "facets"). A filter whose column
// could not be counted keeps the counts it was built with.
func (r *BaseResource[T]) applyWebFacets(ctx *Context, tbl *tables.Table[T], search string, filters map[string]string) {
	for _, f := range tbl.GetFilters() {
		// those in the headings are counted when one is opened
		rf, ok := f.(*tables.RefinedFilterDef)
		if !ok || tbl.InHeading(f) {
			continue
		}
		if counts, ok := r.countFilter(ctx, tbl, f, search, filters); ok {
			rf.ApplyFacets(counts, filters[rf.GetName()])
		}
	}
}

// filterValues answers the values of one filter as the window of its column
// shows them.
func (r *BaseResource[T]) filterValues(ctx *Context, tbl *tables.Table[T], name, search string, filters map[string]string) error {
	f, counts := r.countNamed(ctx, tbl, name, search, filters)
	if f == nil {
		return ctx.String(http.StatusNotFound, "Not found")
	}
	return ctx.HTML(http.StatusOK, tables.FilterValuesHTML(f, filters[name], counts))
}

// FilterValues is filterValues for the API: nil for a filter that has no
// values to choose from.
func (r *BaseResource[T]) FilterValues(ctx *Context, name, search string, filters map[string]string) ([]tables.ValueCount, error) {
	if !r.CanViewAnyRecords(ctx) {
		return nil, ErrForbidden
	}
	if r.tableBuilder == nil {
		return nil, nil
	}
	f, counts := r.countNamed(ctx, r.resolveFilters(r.table(ctx)), name, search, filters)
	if f == nil {
		return nil, nil
	}
	return tables.FilterValueCounts(f, filters[name], counts), nil
}

func (r *BaseResource[T]) countNamed(ctx *Context, tbl *tables.Table[T], name, search string, filters map[string]string) (tables.FilterInterface, map[string]int) {
	for _, f := range tbl.GetFilters() {
		if f.GetName() != name {
			continue
		}
		switch f.(type) {
		case *tables.RefinedFilterDef, *tables.SelectFilterDef, *tables.TernaryFilterDef:
			counts, _ := r.countFilter(ctx, tbl, f, search, filters)
			return f, counts
		}
	}
	return nil, nil
}
