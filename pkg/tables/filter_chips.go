package tables

import (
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
			from, to, _ := strings.Cut(cur, ",")
			from, to = strings.TrimSpace(from), strings.TrimSpace(to)
			if from == "" && to == "" {
				continue
			}
			v := from + " – " + to
			switch {
			case to == "":
				v = "from " + from
			case from == "":
				v = "until " + to
			}
			chips = append(chips, tableChip{label, v, t.chipHref(basePath, name, nil)})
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
	return chips
}

// chipHref is the list URL with the filter set to keep (none: dropped),
// every other filter, the search, sort, grouping and page size kept, and
// the page back at the first.
func (t *Table[T]) chipHref(basePath, drop string, keep []string) string {
	q := url.Values{}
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
			from, to, _ := strings.Cut(cur, ",")
			if from = strings.TrimSpace(from); from != "" {
				q.Set("filter_"+name+"_from", from)
			}
			if to = strings.TrimSpace(to); to != "" {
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
	if len(q) == 0 {
		return basePath
	}
	return basePath + "?" + q.Encode()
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
