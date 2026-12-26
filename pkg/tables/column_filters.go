package tables

import (
	"encoding/json"
	"fmt"
	"html"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/golaravel/gofilament/pkg/icons"
)

// Filters in the column headings, as in a spreadsheet: a button in each
// heading opens the column's sorting and its filter. The windows are part of
// the toolbar's form, so what is chosen in one column is sent along with the
// search and the other columns. Where rows are cards, which have no headings,
// one button in the toolbar lists the columns.

// ColumnFilters puts each filter whose column the web list shows into that
// column's heading, in place of the row over the table and of the refined
// search. A RefinedFilter there loads its values and their counts when it is
// opened, so a list may have many of them.
//
// An AdvancedSearchable column without a filter gets one, named after the
// column: its Options to tick, a DateRangeFilter or NumberRangeFilter for
// dates and figures, and a TextFilter for the rest. A Report's Rows gets
// their values with the other filters; a resource's OnList gets them as rules
// of the advanced search, which it already answers.
//
// The Flutter client shows the same filters in its headings. See also
// Panel.ColumnFilters, which turns this on for every list.
func (t *Table[T]) ColumnFilters(enabled ...bool) *Table[T] {
	t.columnFilters = len(enabled) == 0 || enabled[0]
	t.columnFiltersSet = true
	return t
}

// ColumnFiltersByDefault turns ColumnFilters on unless the table has said.
func (t *Table[T]) ColumnFiltersByDefault(on bool) *Table[T] {
	if !t.columnFiltersSet {
		t.columnFilters = on
	}
	return t
}

// ListValues has the headings of these text columns list every value with how
// many rows have it, to tick, in place of a box to type a piece of text in.
// Think twice before listing a column like a name: each time its filter is
// opened, every matching record is read and as many values are sent. Give the
// resource FacetCounts, so that the database counts them, and prefer the text
// box on large tables: its button takes the text from a cell that is clicked.
//
// It needs ColumnFilters and an AdvancedSearchable column without a filter of
// its own. What is ticked reaches OnList as an "in" rule.
func (t *Table[T]) ListValues(columns ...string) *Table[T] {
	t.listed = append(t.listed, columns...)
	return t
}

// ListsValues reports whether the column is one of ListValues.
func (t *Table[T]) ListsValues(column string) bool { return slices.Contains(t.listed, column) }

// The values that are ticked are joined by commas, and a name can hold one.
const listedComma = "\u201a"

// ListedValue is a value of a ListValues column as its filter keeps it.
func ListedValue(v string) string { return strings.ReplaceAll(v, ",", listedComma) }

func listedText(v string) string { return strings.ReplaceAll(v, listedComma, ",") }

// HasColumnFilters reports whether the filters are in the headings.
func (t *Table[T]) HasColumnFilters() bool { return t.columnFilters && t.embed == nil }

// ResolveColumnFilters adds the filters that ColumnFilters gives to columns
// without one. A resource calls it once its table is built.
func (t *Table[T]) ResolveColumnFilters() *Table[T] {
	if !t.columnFilters || t.embed != nil {
		return t
	}
	t.filters = slices.Clone(t.ResolveFilters())
	names := t.GetAdvancedSearchableColumns()
	for _, c := range t.columns {
		name := c.GetName()
		n := len(t.filters)
		if !slices.Contains(names, name) || slices.ContainsFunc(t.filters, func(f FilterInterface) bool { return f.GetName() == name || f.GetColumn() == name }) {
			continue
		}
		opts := columnOptions(c)
		switch kind := columnKind(c); {
		case len(opts) > 0:
			t.filters = append(t.filters, RefinedFilter(name).Label(c.FormatLabel()).Options(opts))
		case kind == KindDate:
			t.filters = append(t.filters, DateRangeFilter(name).Label(c.FormatLabel()))
		case kind == KindNumber:
			t.filters = append(t.filters, NumberRangeFilter(name).Label(c.FormatLabel()))
		case t.ListsValues(name):
			t.filters = append(t.filters, RefinedFilter(name).Label(c.FormatLabel()).LabelUsing(listedText))
		default:
			t.filters = append(t.filters, TextFilter(name).Label(c.FormatLabel()))
		}
		if len(t.filters) > n {
			t.derived = append(t.derived, name)
		}
	}
	return t
}

// IsDerivedFilter reports whether ResolveColumnFilters made the filter.
func (t *Table[T]) IsDerivedFilter(name string) bool { return slices.Contains(t.derived, name) }

// AsksForValue reports whether the filter offers "Has a value" and "Empty":
// a range on an AdvancedSearchable column, which can answer them as a rule.
func (t *Table[T]) AsksForValue(f FilterInterface) bool {
	_, ok := f.(*RangeFilterDef)
	return ok && t.InHeading(f) && !t.refinedPanel && slices.Contains(t.GetAdvancedSearchableColumns(), f.GetColumn())
}

// DropDerivedFilters takes the filters of ResolveColumnFilters out again and
// brings the refined search back, for a list whose rules are joined by "or":
// one more rule can't narrow it.
func (t *Table[T]) DropDerivedFilters() *Table[T] {
	t.filters = slices.DeleteFunc(slices.Clone(t.filters), func(f FilterInterface) bool { return t.IsDerivedFilter(f.GetName()) })
	t.derived, t.refinedPanel = nil, true
	return t
}

// JoinedByOr reports whether the filters hold an advanced search of several
// rules of which one is enough.
func JoinedByOr(filters map[string]string) bool {
	c := GetAdvancedSearch(filters)
	return c != nil && c.Conjunction == "OR" && len(c.Rules) > 1
}

// DerivedFiltersAsRules moves the values of the filters that columns got by
// themselves into the advanced search, and so whether a declared range asks
// for a value, whose bounds stay as "from,to". Values it can't join to an "or"
// search are left where they are.
func (t *Table[T]) DerivedFiltersAsRules(filters map[string]string) map[string]string {
	if JoinedByOr(filters) {
		return filters
	}
	var rules []AdvancedSearchRule
	out := make(map[string]string, len(filters))
	for k, v := range filters {
		out[k] = v
	}
	for _, f := range t.filters {
		name := f.GetName()
		if strings.Trim(filters[name], ", ") == "" {
			continue
		}
		if !t.IsDerivedFilter(name) {
			if x, ok := f.(*RangeFilterDef); ok && x.State(filters[name]) != "" && t.AsksForValue(f) {
				rules = append(rules, x.Rules(",,"+x.State(filters[name]))...)
				if from, to := x.Bounds(filters[name]); from+to != "" {
					out[name] = from + "," + to
				} else {
					delete(out, name)
				}
			}
			continue
		}
		switch x := f.(type) {
		case *RefinedFilterDef:
			rules = append(rules, AdvancedSearchRule{Field: name, Operator: "in", Values: t.chosenValues(name, filters[name])})
		case *RangeFilterDef:
			rules = append(rules, x.Rules(filters[name])...)
		case *TextFilterDef:
			rules = append(rules, x.Rules(filters[name])...)
		}
		delete(out, name)
	}
	if len(rules) == 0 {
		return out
	}
	cond := AdvancedSearchCondition{Conjunction: "AND", Rules: rules}
	if c := GetAdvancedSearch(filters); c != nil {
		cond.Rules = append(slices.Clone(c.Rules), rules...)
	}
	b, _ := json.Marshal(cond)
	out["_advanced_search"] = string(b)
	delete(out, "advanced_search")
	return out
}

func (t *Table[T]) chosenValues(column, chosen string) []string {
	vals := splitValues(chosen)
	if t.ListsValues(column) {
		for i, v := range vals {
			vals[i] = listedText(v)
		}
	}
	return vals
}

// InHeading reports whether the filter is opened from a column's heading.
func (t *Table[T]) InHeading(f FilterInterface) bool {
	return t.columnFilters && t.embed == nil && slices.ContainsFunc(t.columns, func(c ColumnRenderer[T]) bool { return c.GetName() == f.GetColumn() })
}

// headingFilters are the filters in a column's heading.
func (t *Table[T]) headingFilters(column string) []FilterInterface {
	if !t.columnFilters || t.embed != nil {
		return nil
	}
	var out []FilterInterface
	for _, f := range t.filters {
		if f.GetColumn() == column {
			out = append(out, f)
		}
	}
	return out
}

func (t *Table[T]) isFiltered(fs []FilterInterface) bool {
	return slices.ContainsFunc(fs, func(f FilterInterface) bool { return strings.Trim(t.activeFilters[f.GetName()], ", ") != "" })
}

// columnFilterButton is the button in a heading, or nothing for a column
// with no filter.
func (t *Table[T]) columnFilterButton(c ColumnRenderer[T]) string {
	fs := t.headingFilters(c.GetName())
	if len(fs) == 0 {
		return ""
	}
	label, on := "Filter "+c.FormatLabel(), ""
	if t.isFiltered(fs) {
		label, on = label+" (filtered)", " gf-on"
	}
	return fmt.Sprintf(`<button type="button" class="gf-colf-btn%s" data-colf="%s" aria-haspopup="dialog" aria-expanded="false" title="%s" aria-label="%s">%s</button>`,
		on, html.EscapeString(c.GetName()), html.EscapeString(label), html.EscapeString(label), icons.SVG("filter_alt"))
}

// withFilterButton puts the button beside the label, so that a narrow column
// breaks the label and never drops the button below it.
func (t *Table[T]) withFilterButton(c ColumnRenderer[T], label string) string {
	b := t.columnFilterButton(c)
	if b == "" {
		return label
	}
	return `<span class="gf-colf-th"><span>` + label + `</span>` + b + `</span>`
}

// columnFilterMenu lists the columns that can be filtered, for the card
// layout.
func (t *Table[T]) columnFilterMenu() string {
	var sb strings.Builder
	n := 0
	for _, c := range t.columns {
		fs := t.headingFilters(c.GetName())
		if len(fs) == 0 {
			continue
		}
		on := ""
		if t.isFiltered(fs) {
			n++
			on = `<i class="gf-colf-dot" title="Filtered"></i>`
		}
		fmt.Fprintf(&sb, `<button type="button" data-colf="%s" aria-haspopup="dialog"><span>%s</span>%s</button>`, html.EscapeString(c.GetName()), html.EscapeString(c.FormatLabel()), on)
	}
	if sb.Len() == 0 {
		return ""
	}
	badge, on := "", ""
	if n > 0 {
		badge, on = fmt.Sprintf(`<span class="gf-adv-count">%d</span>`, n), " gf-on"
	}
	return fmt.Sprintf(`<details class="filament-dropdown gf-colf-menu"><summary class="filament-icon-btn%s" title="Filter" aria-label="Filter">%s%s</summary><div class="filament-menu"><div class="filament-menu-title">Filter by</div>%s</div></details>`,
		on, icons.SVG("filter_alt"), badge, sb.String())
}

// columnFilterWindows are the windows the buttons open. They sit in the
// toolbar's form, closed, with what is chosen now.
func (t *Table[T]) columnFilterWindows(basePath string) string {
	var sb strings.Builder
	esc := html.EscapeString
	for _, c := range t.columns {
		name, label := c.GetName(), c.FormatLabel()
		fs := t.headingFilters(name)
		if len(fs) == 0 {
			continue
		}
		fmt.Fprintf(&sb, `<div class="gf-colf-pop" data-colf-pop="%s" role="dialog" aria-label="Filter %s" hidden><div class="gf-colf-head"><b>%s</b><button type="button" class="filament-icon-btn" data-colf-close aria-label="Close">%s</button></div>`,
			esc(name), esc(label), esc(label), icons.SVG("close"))
		if t.IsSortable(name) {
			up, down := "A to Z", "Z to A"
			switch columnKind(c) {
			case KindNumber:
				up, down = "Smallest first", "Largest first"
			case KindDate:
				up, down = "Oldest first", "Newest first"
			}
			sb.WriteString(`<div class="gf-colf-sort">`)
			for _, s := range [][3]string{{"asc", up, "arrow_upward"}, {"desc", down, "arrow_downward"}} {
				current := ""
				if t.sortCol == name && t.sortDir == s[0] {
					current = ` aria-current="true"`
				}
				fmt.Fprintf(&sb, `<a href="%s"%s>%s%s</a>`, esc(t.listURLWith(basePath, "sort", name, "direction", s[0])), current, icons.SVG(s[2]), s[1])
			}
			sb.WriteString(`</div>`)
		}
		for _, f := range fs {
			if len(fs) > 1 && f.GetLabel() != label {
				fmt.Fprintf(&sb, `<div class="gf-colf-name">%s</div>`, esc(f.GetLabel()))
			}
			sb.WriteString(t.columnFilterBody(f, basePath))
		}
		sb.WriteString(`<div class="refined-actions"><button type="submit" class="btn btn-primary btn-sm">Apply</button>`)
		if t.isFiltered(fs) {
			sb.WriteString(`<button type="button" class="btn btn-secondary btn-sm" data-colf-clear>Clear</button>`)
		}
		sb.WriteString(`</div></div>`)
	}
	return sb.String()
}

// columnFilterBody is a filter as the window of a column shows it.
func (t *Table[T]) columnFilterBody(f FilterInterface, basePath string) string {
	esc := html.EscapeString
	name, label, cur := f.GetName(), f.GetLabel(), t.activeFilters[f.GetName()]
	switch x := f.(type) {
	case *RefinedFilterDef:
		// what is chosen goes with the form until the values are loaded
		chosen := *x
		chosen.order = nil
		for _, v := range splitValues(cur) {
			chosen.order = append(chosen.order, v)
		}
		chosen.counts = nil
		return fmt.Sprintf(`<div class="refined-pop-body"><input type="search" class="form-control refined-search" placeholder="Search these" aria-label="Search the values of %s" data-refined-search autocomplete="off"><div class="refined-options-list" data-colf-values="%s">%s</div></div>`,
			esc(label), esc(t.listURLWith(basePath, ValuesParam, name)), chosen.OptionsHTML(cur))
	case *RangeFilterDef:
		from, to := x.Bounds(cur)
		typ, attrs := "date", ""
		if x.kind == FilterTypeNumberRange {
			typ, attrs = "number", ` step="any" inputmode="decimal"`
		}
		input := func(suffix, words, val string) string {
			pick := "Click a value of the column for " + words
			return fmt.Sprintf(`<label><span>%s</span><span class="gf-colf-in"><input type="%s"%s name="filter_%s_%s" value="%s" class="form-control" aria-label="%s: %s"><button type="button" data-colf-pick title="%s" aria-label="%s">%s</button></span></label>`,
				words, typ, attrs, esc(name), suffix, esc(val), esc(label), strings.ToLower(words), pick, pick, pickIcon)
		}
		choices := ""
		if t.AsksForValue(f) {
			for _, o := range [][2]string{{"", "All"}, {RangeFilled, "Has a value"}, {RangeEmpty, emptyLabel(x.kind)}} {
				checked := ""
				if o[0] == x.State(cur) {
					checked = " checked"
				}
				choices += fmt.Sprintf(`<label class="refined-option"><span><input type="radio" name="filter_%s_is" value="%s"%s> %s</span></label>`, esc(name), o[0], checked, o[1])
			}
			choices = `<div class="gf-colf-is" role="radiogroup" aria-label="` + esc(label) + `">` + choices + `</div>`
		}
		out := choices + `<div class="gf-colf-range range-filter">` + input("from", "From", from) + input("to", "To", to)
		if x.kind == FilterTypeDateRange {
			out += rangePresets
		}
		return out + `</div>`
	case *TextFilterDef:
		pick := "Click a value of the column to search for it"
		return fmt.Sprintf(`<label class="gf-colf-in"><input type="search" name="filter_%s" value="%s" class="form-control" placeholder="Contains…" aria-label="%s contains" autocomplete="off"><button type="button" data-colf-pick="search" title="%s" aria-label="%s">%s</button></label>`,
			esc(name), esc(cur), esc(label), pick, pick, pickIcon)
	case *SelectFilterDef, *TernaryFilterDef:
		return fmt.Sprintf(`<div class="refined-options-list" data-colf-values="%s">%s</div>`, esc(t.listURLWith(basePath, ValuesParam, name)), choicesHTML(f, cur, nil))
	}
	return f.Render(cur)
}

// pickIcon is a target: the button that takes a bound from the column's cells.
const pickIcon = `<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="6"/><path d="M12 2v6M12 16v6M2 12h6M16 12h6"/></svg>`

// rawAttr is the cell's value as the column's from and to are written, or the
// text to search for, for choosing it by clicking a cell.
func (t *Table[T]) rawAttr(c ColumnRenderer[T], rec T, raw any) string {
	for _, f := range t.headingFilters(c.GetName()) {
		write := cellText
		switch x := f.(type) {
		case *RangeFilterDef:
			write = x.raw
		case *TextFilterDef:
		default:
			continue
		}
		if ec, ok := c.(interface{ ExportCell(T) (string, bool) }); ok {
			if v, ok := ec.ExportCell(rec); ok {
				raw = v
			}
		}
		if v := write(raw); v != "" {
			return ` data-raw="` + html.EscapeString(v) + `"`
		}
	}
	return ""
}

// cellText is what to search for to find the value: its text, and of a long
// one the beginning. Empty for lists and other values that aren't text.
func cellText(v any) string {
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer && !rv.IsNil() {
		rv = rv.Elem()
	}
	switch k := rv.Kind(); {
	case k == reflect.String, k >= reflect.Int && k <= reflect.Uint64:
	default:
		return ""
	}
	s := strings.TrimSpace(fmt.Sprint(rv.Interface()))
	s, _, _ = strings.Cut(s, "\n")
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	return strings.TrimSpace(s)
}

// choicesHTML draws a filter of which one choice can be on. The counts are
// left out when they aren't about its choices, as for "Overdue" on a date.
func choicesHTML(f FilterInterface, chosen string, counts map[string]int) string {
	esc := html.EscapeString
	var sb strings.Builder
	for _, o := range append([]FilterOption{{Label: "All"}}, CountedOptions(f, counts)...) {
		checked, count := "", ""
		if o.Value == chosen {
			checked = " checked"
		}
		if o.Value != "" && countsChoices(f, counts) {
			count = fmt.Sprintf(`<span class="badge refined-count">%s</span>`, thousands(o.Count))
		}
		fmt.Fprintf(&sb, `<label class="refined-option"><span><input type="radio" name="filter_%s" value="%s"%s> %s</span>%s</label>`, esc(f.GetName()), esc(o.Value), checked, esc(o.Label), count)
	}
	return sb.String()
}

func countsChoices(f FilterInterface, counts map[string]int) bool {
	return slices.ContainsFunc(f.GetOptions(), func(o FilterOption) bool { return counts[o.Value] > 0 })
}

// CountedOptions are the choices of a filter with one choice, counted.
func CountedOptions(f FilterInterface, counts map[string]int) []FilterOption {
	opts := f.GetOptions()
	for i := range opts {
		opts[i].Count = counts[opts[i].Value]
	}
	return opts
}

// FilterValuesHTML is what the window of a column loads (ValuesParam): the
// values of the filter with their counts.
func FilterValuesHTML(f FilterInterface, chosen string, counts map[string]int) string {
	if rf, ok := f.(*RefinedFilterDef); ok {
		if counts != nil {
			rf.ApplyFacets(counts, chosen)
		}
		return rf.OptionsHTML(chosen)
	}
	return choicesHTML(f, chosen, counts)
}

// ValueCount is one value of a filter, as the API answers ValuesParam.
// Count is nil when the values could not be counted.
type ValueCount struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count *int   `json:"count,omitempty"`
}

// FilterValueCounts is FilterValuesHTML for the API.
func FilterValueCounts(f FilterInterface, chosen string, counts map[string]int) []ValueCount {
	out := []ValueCount{}
	rf, refined := f.(*RefinedFilterDef)
	if refined && counts != nil {
		rf.ApplyFacets(counts, chosen)
	}
	counted := counts != nil && (refined || countsChoices(f, counts))
	for _, o := range f.GetOptions() {
		if refined && counted && counts[o.Value] == 0 && !slices.Contains(splitValues(chosen), o.Value) {
			continue
		}
		v := ValueCount{Value: o.Value, Label: o.Label}
		if n := counts[o.Value]; counted {
			v.Count = &n
		}
		out = append(out, v)
	}
	return out
}

// ValuesParam asks a list for the values of one filter, with their counts,
// instead of the page: as HTML from the web list, and from the API as
// {"values": [{"value", "label", "count"}]}.
const ValuesParam = "_filter_values"

// thousands writes 12345 as 12,345.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func splitValues(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// OptionsHTML draws the filter's choices as boxes to tick. Once they are
// counted (ApplyFacets), a choice with no rows is left out unless it is
// chosen.
func (f *RefinedFilterDef) OptionsHTML(chosen string) string {
	var sb strings.Builder
	on := splitValues(chosen)
	for _, k := range f.order {
		n, counted := f.counts[k]
		if counted && n == 0 && !slices.Contains(on, k) {
			continue
		}
		sb.WriteString(f.optionHTML(k, slices.Contains(on, k)))
	}
	return sb.String()
}

func (f *RefinedFilterDef) optionHTML(k string, on bool) string {
	esc := html.EscapeString
	checked, count := "", ""
	if on {
		checked = " checked"
	}
	if c, ok := f.counts[k]; ok {
		count = fmt.Sprintf(`<span class="badge refined-count">%s</span>`, thousands(c))
	}
	label := f.labelOf(k)
	return fmt.Sprintf(`<label class="refined-option" data-label="%s"><span><input type="checkbox" name="filter_%s" value="%s"%s> %s</span>%s</label>`,
		esc(strings.ToLower(label)), esc(f.name), esc(k), checked, esc(label), count)
}

// LabelUsing names the values that Options does not list, when what is
// stored is not what people read.
func (f *RefinedFilterDef) LabelUsing(fn func(value string) string) *RefinedFilterDef {
	f.labelUsing = fn
	return f
}

// labelOf is a value as people read it.
func (f *RefinedFilterDef) labelOf(v string) string {
	if l, ok := f.options[v]; ok {
		return l
	}
	if f.labelUsing != nil {
		return f.labelUsing(v)
	}
	return v
}

// FilterTypeText is the type of a TextFilter.
const FilterTypeText FilterType = "text"

// TextFilterDef filters a column by a piece of its text.
type TextFilterDef struct{ FilterDef }

// TextFilter keeps the rows whose column contains what is typed. The text
// reaches OnList as the filter's value; Rules gives it as a comparison.
func TextFilter(name string) *TextFilterDef { return &TextFilterDef{*Filter(name)} }

func (f *TextFilterDef) Label(l string) *TextFilterDef  { f.label = l; return f }
func (f *TextFilterDef) Column(c string) *TextFilterDef { f.column = c; return f }
func (f *TextFilterDef) GetType() FilterType            { return FilterTypeText }

func (f *TextFilterDef) ToDTO() FilterDTO {
	return FilterDTO{Name: f.name, Label: f.GetLabel(), Type: FilterTypeText, Column: f.column}
}

// Rules returns the filter as advanced search rules, for OnList handlers
// that already build their query from those (see BuildAdvancedSearchSQL).
func (f *TextFilterDef) Rules(value string) []AdvancedSearchRule {
	if value = strings.TrimSpace(value); value == "" {
		return nil
	}
	return []AdvancedSearchRule{{Field: f.column, Operator: "contains", Value: value}}
}
