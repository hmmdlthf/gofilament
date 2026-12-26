package tables

import (
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"
	"time"
)

// Range filter types.
const (
	FilterTypeDateRange   FilterType = "date_range"
	FilterTypeNumberRange FilterType = "number_range"
)

// What a range filter's value can say after its bounds.
const (
	RangeFilled = "filled" // the column has a value; for figures, one other than zero
	RangeEmpty  = "empty"  // it has none; for figures, or zero
)

// RangeFilterDef filters a date or number column between two bounds. Its
// value is "from,to" (either side may be empty: "2026-01-01," is "on or
// after"). Dates are YYYY-MM-DD and the end date is inclusive. A third part
// asks whether there is a value at all: ",,filled" or ",,empty".
type RangeFilterDef struct {
	name   string
	label  string
	column string
	kind   FilterType
}

// DateRangeFilter filters a date or datetime column between two dates.
func DateRangeFilter(name string) *RangeFilterDef {
	return &RangeFilterDef{name: name, column: name, kind: FilterTypeDateRange}
}

// NumberRangeFilter filters a numeric column between a minimum and maximum.
func NumberRangeFilter(name string) *RangeFilterDef {
	return &RangeFilterDef{name: name, column: name, kind: FilterTypeNumberRange}
}

func (f *RangeFilterDef) Label(l string) *RangeFilterDef  { f.label = l; return f }
func (f *RangeFilterDef) Column(c string) *RangeFilterDef { f.column = c; return f }

func (f *RangeFilterDef) GetName() string            { return f.name }
func (f *RangeFilterDef) GetType() FilterType        { return f.kind }
func (f *RangeFilterDef) GetColumn() string          { return f.column }
func (f *RangeFilterDef) IsMultiple() bool           { return false }
func (f *RangeFilterDef) GetOptions() []FilterOption { return nil }
func (f *RangeFilterDef) GetLabel() string {
	if f.label != "" {
		return f.label
	}
	return humanizeName(f.name)
}

func (f *RangeFilterDef) ToDTO() FilterDTO {
	return FilterDTO{Name: f.name, Label: f.GetLabel(), Type: f.kind, Column: f.column}
}

const rangePresets = `<select class="form-control range-presets" data-range-preset aria-label="Quick range"><option value="">Quick range</option>` +
	`<option value="today">Today</option><option value="7d">Last 7 days</option><option value="30d">Last 30 days</option>` +
	`<option value="month">This month</option><option value="lastmonth">Last month</option>` +
	`<option value="quarter">This quarter</option><option value="year">This year</option><option value="clear">Clear</option></select>`

// Render draws two inputs, filter_<name>_from and filter_<name>_to; the
// panel joins them into the "from,to" value.
func (f *RangeFilterDef) Render(currentValue string) string {
	from, to := f.Bounds(currentValue)
	typ, step := "date", ""
	if f.kind == FilterTypeNumberRange {
		typ, step = "number", ` step="any"`
	}
	input := func(suffix, val, ph string) string {
		return fmt.Sprintf(`<input type="%s"%s name="filter_%s_%s" value="%s" placeholder="%s" aria-label="%s %s" class="form-control" onchange="this.form.submit()" />`,
			typ, step, html.EscapeString(f.name), suffix, html.EscapeString(val), ph, html.EscapeString(f.GetLabel()), ph)
	}
	presets := ""
	if f.kind == FilterTypeDateRange {
		presets = rangePresets
	}
	return fmt.Sprintf(`<div class="range-filter %s"><span class="form-label">%s</span>%s<span>–</span>%s%s</div>`,
		filterClass(from+to), html.EscapeString(f.GetLabel()), input("from", from, "from"), input("to", to, "to"), presets)
}

func splitRange(value string) (from, to, state string) {
	parts := append(strings.SplitN(value, ",", 3), "", "")
	if state = strings.TrimSpace(parts[2]); state != RangeFilled && state != RangeEmpty {
		state = ""
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), state
}

// emptyLabel names RangeEmpty: the figures it finds include zeros.
func emptyLabel(kind FilterType) string {
	if kind == FilterTypeNumberRange {
		return "Empty or 0"
	}
	return "Empty"
}

// State is what the value asks beside the bounds: RangeFilled, RangeEmpty or
// "" for neither.
func (f *RangeFilterDef) State(value string) string {
	_, _, state := splitRange(value)
	return state
}

// Bounds returns the valid from / to of a "from,to" value ("" for a
// missing or malformed side). Rows without a value have no bounds.
func (f *RangeFilterDef) Bounds(value string) (from, to string) {
	from, to, state := splitRange(value)
	if state == RangeEmpty {
		return "", ""
	}
	valid := func(s string) bool {
		if s == "" {
			return false
		}
		if f.kind == FilterTypeDateRange {
			_, err := time.Parse("2006-01-02", s)
			return err == nil
		}
		_, err := strconv.ParseFloat(s, 64)
		return err == nil
	}
	if !valid(from) {
		from = ""
	}
	if !valid(to) {
		to = ""
	}
	return from, to
}

// Rules turns the filter's value into advanced-search rules on its column,
// ready for BuildAdvancedSearchSQLFor (map the column name to its SQL
// expression). The end date is inclusive: "to" becomes "before the next
// day", so datetime columns include the whole last day.
func (f *RangeFilterDef) Rules(value string) []AdvancedSearchRule {
	from, to := f.Bounds(value)
	var rules []AdvancedSearchRule
	ops := map[string]string{RangeFilled: "has_value", RangeEmpty: "no_value"}
	if f.kind == FilterTypeDateRange {
		ops = map[string]string{RangeFilled: "is_not_empty", RangeEmpty: "is_empty"}
	}
	if op := ops[f.State(value)]; op != "" {
		rules = append(rules, AdvancedSearchRule{Field: f.column, Operator: op})
	}
	if from != "" {
		rules = append(rules, AdvancedSearchRule{Field: f.column, Operator: "greater_or_equal", Value: from})
	}
	if to != "" {
		if f.kind == FilterTypeDateRange {
			d, _ := time.Parse("2006-01-02", to)
			rules = append(rules, AdvancedSearchRule{Field: f.column, Operator: "less_than", Value: d.AddDate(0, 0, 1).Format("2006-01-02")})
		} else {
			rules = append(rules, AdvancedSearchRule{Field: f.column, Operator: "less_or_equal", Value: to})
		}
	}
	return rules
}

// Condition is Rules wrapped in an AND condition (nil when the value is
// empty or invalid).
func (f *RangeFilterDef) Condition(value string) *AdvancedSearchCondition {
	rules := f.Rules(value)
	if len(rules) == 0 {
		return nil
	}
	return &AdvancedSearchCondition{Conjunction: "AND", Rules: rules}
}

// Matches reports whether v (a time.Time, a "2006-01-02..." string or a
// number) is inside the range, for in-memory lists.
func (f *RangeFilterDef) Matches(value string, v any) bool {
	from, to := f.Bounds(value)
	if state := f.State(value); state != "" && f.isFilled(v) != (state == RangeFilled) {
		return false
	}
	if from == "" && to == "" {
		return true
	}
	if f.kind == FilterTypeDateRange {
		var day string
		switch t := v.(type) {
		case time.Time:
			day = t.Format("2006-01-02")
		case string:
			if len(t) < 10 {
				return false
			}
			day = t[:10]
		default:
			return false
		}
		return (from == "" || day >= from) && (to == "" || day <= to)
	}
	n, ok := toFloat(v)
	if !ok {
		return false
	}
	lo, _ := strconv.ParseFloat(from, 64)
	hi, _ := strconv.ParseFloat(to, 64)
	return (from == "" || n >= lo) && (to == "" || n <= hi)
}

// isFilled reports whether v counts as a value: a date, or a figure other
// than zero.
func (f *RangeFilterDef) isFilled(v any) bool {
	raw := f.raw(v)
	return raw != "" && (f.kind == FilterTypeDateRange || raw != "0")
}

// raw writes v as the filter's own bounds are written, "" for none.
func (f *RangeFilterDef) raw(v any) string {
	if v == nil {
		return ""
	}
	if f.kind == FilterTypeNumberRange {
		n, ok := toFloat(v)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			return ""
		}
		return strconv.FormatFloat(n+0, 'f', -1, 64)
	}
	switch t := v.(type) {
	case time.Time:
		if !t.IsZero() {
			return t.Format("2006-01-02")
		}
	case *time.Time:
		if t != nil {
			return f.raw(*t)
		}
	case string:
		if len(t) >= 10 {
			if _, err := time.Parse("2006-01-02", t[:10]); err == nil {
				return t[:10]
			}
		}
	}
	return ""
}
