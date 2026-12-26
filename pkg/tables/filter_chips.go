package tables

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strings"
)

// Active filters show as removable chips under the filter bar, so what a
// list is narrowed to is readable at a glance and one choice can be dropped
// without reopening its control.

type tableChip struct {
	label, value string
	href         string
}

// filterChips lists one chip per active choice: one per value of a
// multiple-choice filter, one per range.
func (t *Table[T]) filterChips(basePath string) []tableChip {
	var chips []tableChip
	for _, f := range t.filters {
		name := f.GetName()
		cur := strings.TrimSpace(t.activeFilters[name])
		if cur == "" {
			continue
		}
		label := f.GetLabel()
		labelOf := func(v string) string {
			for _, o := range f.GetOptions() {
				if o.Value == v {
					return o.Label
				}
			}
			if rf, ok := f.(*RefinedFilterDef); ok {
				return rf.labelOf(v)
			}
			if tf, ok := f.(*TernaryFilterDef); ok {
				switch v {
				case "true":
					return tf.trueLabel
				case "false":
					return tf.falseLabel
				}
			}
			return v
		}
		switch f.GetType() {
		case FilterTypeDateRange, FilterTypeNumberRange:
			from, to, state := splitRange(cur)
			v := from + " – " + to
			switch {
			case state == RangeEmpty:
				v = strings.ToLower(emptyLabel(f.GetType()))
			case from == "" && to == "" && state == RangeFilled:
				v = "has a value"
			case from == "" && to == "":
				continue
			case to == "":
				v = "from " + from
			case from == "":
				v = "until " + to
			}
			if state == RangeFilled && from+to != "" {
				v += ", has a value"
			}
			chips = append(chips, tableChip{label, v, t.chipHref(basePath, name, nil)})
		case FilterTypeText:
			chips = append(chips, tableChip{label, "contains " + cur, t.chipHref(basePath, name, nil)})
		default:
			vals := []string{cur}
			if f.IsMultiple() || f.GetType() == FilterTypeRefined {
				vals = nil
				for _, v := range strings.Split(cur, ",") {
					if v = strings.TrimSpace(v); v != "" {
						vals = append(vals, v)
					}
				}
			}
			for i, v := range vals {
				rest := append(append([]string{}, vals[:i]...), vals[i+1:]...)
				chips = append(chips, tableChip{label, labelOf(v), t.chipHref(basePath, name, rest)})
			}
		}
	}
	return append(chips, t.advancedRuleChips(basePath)...)
}

// chipHref is the list URL with the filter set to keep (none: dropped),
// every other filter, the search, sort, grouping and page size kept, and
// the page back at the first.
func (t *Table[T]) chipHref(basePath, drop string, keep []string) string {
	return t.chipHrefAdv(basePath, drop, keep, t.activeFilters["_advanced_search"])
}

// chipHrefAdv is chipHref with the advanced search set to adv ("" drops it).
func (t *Table[T]) chipHrefAdv(basePath, drop string, keep []string, adv string) string {
	q := url.Values{}
	for k, vs := range t.keep {
		q[k] = vs
	}
	if t.searchQuery != "" {
		q.Set("search", t.searchQuery)
	}
	if t.sortCol != "" {
		q.Set("sort", t.sortCol)
		if t.sortDir != "" {
			q.Set("direction", t.sortDir)
		}
	}
	if t.activeGroup != "" {
		q.Set("group", t.activeGroup)
	}
	if t.perPage > 0 && t.perPageOptions != nil {
		q.Set("perPage", fmt.Sprint(t.perPage))
	}
	for _, f := range t.filters {
		name := f.GetName()
		if name == drop {
			for _, v := range keep {
				q.Add("filter_"+name, v)
			}
			continue
		}
		cur := strings.TrimSpace(t.activeFilters[name])
		if cur == "" {
			continue
		}
		switch f.GetType() {
		case FilterTypeDateRange, FilterTypeNumberRange:
			from, to, state := splitRange(cur)
			if state != "" {
				q.Set("filter_"+name+"_is", state)
			}
			if from != "" {
				q.Set("filter_"+name+"_from", from)
			}
			if to != "" {
				q.Set("filter_"+name+"_to", to)
			}
		default:
			if f.IsMultiple() || f.GetType() == FilterTypeRefined {
				for _, v := range strings.Split(cur, ",") {
					if v = strings.TrimSpace(v); v != "" {
						q.Add("filter_"+name, v)
					}
				}
			} else {
				q.Set("filter_"+name, cur)
			}
		}
	}
	if adv != "" {
		q.Set("advanced_search", adv)
	}
	if len(q) == 0 {
		return basePath
	}
	return basePath + "?" + q.Encode()
}

// advancedRuleChips is one chip per rule of the advanced search; removing
// one keeps the others (and the AND/OR between them).
func (t *Table[T]) advancedRuleChips(basePath string) []tableChip {
	cond := GetAdvancedSearch(t.activeFilters)
	if cond == nil {
		return nil
	}
	var chips []tableChip
	fields := t.advFields()
	for i, r := range cond.Rules {
		rest := *cond
		rest.Rules = append(append([]AdvancedSearchRule{}, cond.Rules[:i]...), cond.Rules[i+1:]...)
		adv := ""
		if len(rest.Rules) > 0 {
			if b, err := json.Marshal(rest); err == nil {
				adv = string(b)
			}
		}
		v := ruleText(ruleLabels(fields, r))
		if i > 0 && cond.Conjunction == "OR" {
			v = "or " + v
		}
		chips = append(chips, tableChip{t.columnLabel(r.Field), v, t.chipHrefAdv(basePath, "", nil, adv)})
	}
	return chips
}

var ruleOperators = map[string]string{
	"contains": "contains", "not_contains": "doesn't contain", "equals": "=", "not_equals": "≠",
	"starts_with": "starts with", "ends_with": "ends with", "greater_than": ">", "greater_or_equal": "≥",
	"less_than": "<", "less_or_equal": "≤", "between": "between", "is_empty": "is empty",
	"is_not_empty": "is not empty", "has_value": "has a value", "no_value": "is empty or 0", "in": "in", "not_in": "not in",
}

// ruleLabels is the rule with its values as a reader knows them: an
// option's label in place of what is stored.
func ruleLabels(fields []advField, r AdvancedSearchRule) AdvancedSearchRule {
	for _, f := range fields {
		if f.Name != r.Field {
			continue
		}
		label := func(v string) string {
			for _, o := range f.Options {
				if o.Value == v {
					return o.Label
				}
			}
			return v
		}
		r.Value = label(r.Value)
		vals := make([]string, len(r.Values))
		for i, v := range r.Values {
			vals[i] = label(v)
		}
		r.Values = vals
	}
	return r
}

func ruleText(r AdvancedSearchRule) string {
	op := ruleOperators[r.Operator]
	if op == "" {
		op = r.Operator
	}
	val := r.Value
	if len(r.Values) > 0 {
		sep := ", "
		if r.Operator == "between" {
			sep = " – "
		}
		val = strings.Join(r.Values, sep)
	}
	text := strings.TrimSpace(op + " " + val)
	if r.Not {
		text = "not " + text
	}
	return text
}

// filterChipsHTML renders the chips, or nothing when no filter is active.
func (t *Table[T]) filterChipsHTML(basePath string) string {
	chips := t.filterChips(basePath)
	if len(chips) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<div class="filament-chips">`)
	for _, c := range chips {
		fmt.Fprintf(&b, `<a class="filament-chip" href="%s" title="Remove"><b>%s</b> %s <i aria-hidden="true">×</i></a>`,
			html.EscapeString(c.href), html.EscapeString(c.label), html.EscapeString(c.value))
	}
	fmt.Fprintf(&b, `<a class="filament-chip-clear" href="%s">Clear filters</a></div>`, html.EscapeString(t.clearFiltersHref(basePath)))
	return b.String()
}

func (t *Table[T]) clearFiltersHref(basePath string) string {
	saved := t.activeFilters
	t.activeFilters = nil
	defer func() { t.activeFilters = saved }()
	return t.chipHref(basePath, "", nil)
}
