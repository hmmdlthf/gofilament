package reports

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// picker is where a table's Columns control sends its choice.
type picker struct {
	path, param string
	query       url.Values
}

// Choose shows the keyed columns named in keys, in the table's own column
// order; unknown keys are ignored. With nil, or no known keys, it shows
// every column that is not Optional (or every column, if all are Optional).
// A column with no key is always shown.
func (t *Table) Choose(keys []string) *Table {
	known := map[string]bool{}
	for _, c := range t.cols {
		if c.Key != "" {
			known[c.Key] = true
		}
	}
	var chosen map[string]bool
	for _, k := range keys {
		if known[k] {
			if chosen == nil {
				chosen = map[string]bool{}
			}
			chosen[k] = true
		}
	}
	t.chosen = chosen
	return t
}

// shown reports whether column i is shown.
func (t *Table) shown(i int) bool {
	if i >= len(t.cols) {
		return true // a cell past the last column is written as before
	}
	c := t.cols[i]
	switch {
	case c.Key == "":
		return true
	case t.chosen == nil:
		return !c.Optional || t.allOptional()
	}
	return t.chosen[c.Key]
}

// allOptional reports whether every column is keyed and Optional: the
// defaults would show nothing, so every column is shown instead.
func (t *Table) allOptional() bool {
	for _, c := range t.cols {
		if c.Key == "" || !c.Optional {
			return false
		}
	}
	return true
}

// Visible returns the keys of the keyed columns shown, in column order.
func (t *Table) Visible() []string {
	var keys []string
	for i, c := range t.cols {
		if c.Key != "" && t.shown(i) {
			keys = append(keys, c.Key)
		}
	}
	return keys
}

// visibleCount is how many columns are shown.
func (t *Table) visibleCount() int {
	n := 0
	for i := range t.cols {
		if t.shown(i) {
			n++
		}
	}
	return n
}

// Picker adds a Columns control above the table: a GET form to path with a
// checkbox (named param) for each keyed column. It carries every other value
// of q except param and export, so the page keeps its filters and a download
// is not triggered; Reset sets param to "default". An empty hidden param goes
// first, so a submit with every box unchecked still sends param (empty: the
// defaults, and the choice is forgotten).
func (t *Table) Picker(path, param string, q url.Values) *Table {
	t.picker = &picker{path: path, param: param, query: q}
	return t
}

func (t *Table) pickerHTML() string {
	p := t.picker
	if p == nil {
		return ""
	}
	keep := url.Values{}
	for k, v := range p.query {
		if k != p.param && k != "export" {
			keep[k] = v
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="rp-colpick-bar"><details class="rp-colpick"><summary>Columns</summary><form method="get" action="%s" class="rp-colpick-pop">`, esc(p.path))
	names := make([]string, 0, len(keep))
	for k := range keep {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		for _, v := range keep[k] {
			fmt.Fprintf(&b, `<input type="hidden" name="%s" value="%s">`, esc(k), esc(v))
		}
	}
	fmt.Fprintf(&b, `<input type="hidden" name="%s" value="">`, esc(p.param))
	for i, c := range t.cols {
		if c.Key == "" {
			continue
		}
		chk := ""
		if t.shown(i) {
			chk = " checked"
		}
		fmt.Fprintf(&b, `<label><input type="checkbox" name="%s" value="%s"%s> %s</label>`, esc(p.param), esc(c.Key), chk, esc(c.Title))
	}
	fmt.Fprintf(&b, `<div class="rp-colpick-actions"><button type="submit" class="rp-apply">Show</button><a class="rp-colpick-reset" href="%s">Reset</a></div></form></details></div>`,
		esc(WithQuery(p.path, keep, p.param, "default")))
	return b.String()
}

// ParseCols reads a column choice from q: repeated values and comma lists
// both work, and empty values are skipped. set reports whether param is
// present at all; the value "default", or no keys (cols=), gives nil, true:
// show the defaults and forget the choice.
func ParseCols(q url.Values, param string) (keys []string, set bool) {
	vals, set := q[param]
	if !set {
		return nil, false
	}
	for _, v := range vals {
		for _, k := range strings.Split(v, ",") {
			k = strings.TrimSpace(k)
			if k == "default" {
				return nil, true
			}
			if k != "" {
				keys = append(keys, k)
			}
		}
	}
	return keys, true
}
