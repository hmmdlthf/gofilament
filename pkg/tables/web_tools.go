package tables

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	neturl "net/url"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/golaravel/gofilament/pkg/icons"
)

// The web list's tools beside search and filters: the refined search, the
// sort menu of the card layout, the page size, and what a list keeps in its
// address while it is searched, sorted, filtered and paged.

// KeepQuery holds further parameters of the page's address, such as a
// report's month. Every link and form of the list carries them.
func (t *Table[T]) KeepQuery(q neturl.Values) *Table[T] {
	t.keep = q
	return t
}

// RowURL makes each row a link to fn's address ("" for none).
func (t *Table[T]) RowURL(fn func(record T) string) *Table[T] {
	t.rowURL = fn
	return t
}

// RowClass adds a class to each row, such as a tint.
func (t *Table[T]) RowClass(fn func(record T) string) *Table[T] {
	t.rowClass = fn
	return t
}

// SearchPlaceholder says what the search box looks in.
func (t *Table[T]) SearchPlaceholder(s string) *Table[T] {
	t.searchHint = s
	return t
}

// TotalRow adds a last row with the totals of every matching record, by
// column name, already formatted.
func (t *Table[T]) TotalRow(label string, cells map[string]string) *Table[T] {
	t.totalLabel, t.totalRow = label, cells
	return t
}

// FoldCards shows the first n filled columns on a card and the rest behind
// "More". 0, the default, shows them all.
func (t *Table[T]) FoldCards(n int) *Table[T] {
	t.foldCards = n
	return t
}

// RememberColumns gives the table the columns its user chose before (nil:
// the defaults) and the address the browser posts a new choice to, with
// token as its CSRF token.
func (t *Table[T]) RememberColumns(saveURL, token string, chosen []string) *Table[T] {
	t.columnsURL, t.columnsToken = saveURL, token
	t.chosenColumns = chosen
	return t
}

// VisibleColumns names the columns shown: the user's choice or the defaults,
// with the columns that can't be hidden.
func (t *Table[T]) VisibleColumns() []string {
	t.applyGates()
	on := t.chosenColumns
	if !slices.ContainsFunc(t.columns, func(c ColumnRenderer[T]) bool { return slices.Contains(on, c.GetName()) }) {
		on = t.GetDefaultColumns()
	}
	var out []string
	for _, c := range t.columns {
		if slices.Contains(on, c.GetName()) || t.columnsURL != "" && !t.canHide(c) {
			out = append(out, c.GetName())
		}
	}
	return out
}

// canHide reports whether the Columns menu offers the column.
func (t *Table[T]) canHide(c ColumnRenderer[T]) bool {
	if !slices.Contains(t.GetSelectableColumns(), c.GetName()) {
		return false
	}
	ct, ok := c.(ColumnToggleable)
	return !ok || ct.IsToggleable()
}

// IsSortable reports whether the web list may be sorted by a column. A table
// that marks no column as sortable sorts by any.
func (t *Table[T]) IsSortable(name string) bool {
	marked := false
	for _, c := range t.columns {
		s, ok := c.(interface{ IsSortable() bool })
		if ok && s.IsSortable() {
			if c.GetName() == name {
				return true
			}
			marked = true
		}
	}
	return !marked
}

// listURLWith is the list's address with its whole state (search, sort,
// filters, group, page size, kept parameters) and some parameters changed;
// an empty value drops one. It goes back to the first page.
func (t *Table[T]) listURLWith(basePath string, kv ...string) string {
	q := t.listQuery()
	if t.perPage > 0 && t.perPageSet {
		q.Set("perPage", strconv.Itoa(t.perPage))
	}
	if len(t.groups) > 0 {
		q.Set("group", t.activeGroup)
		if t.activeGroup == "" {
			q.Set("group", "none")
		}
	}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "" {
			q.Del(kv[i])
		} else {
			q.Set(kv[i], kv[i+1])
		}
	}
	if len(q) == 0 {
		return basePath
	}
	return basePath + "?" + q.Encode()
}

// PerPageSet says that the page size was asked for in the address, so the
// list's links keep it.
func (t *Table[T]) PerPageSet(on bool) *Table[T] {
	t.perPageSet = on
	return t
}

// stateInputs keeps the sort, page size and kept parameters through the
// toolbar's form, which holds only the search and the filters.
func (t *Table[T]) stateInputs() string {
	if t.embed != nil {
		return ""
	}
	q := neturl.Values{}
	for k, vs := range t.keep {
		q[k] = vs
	}
	if t.sortCol != "" && t.sortCol != t.activeGroup {
		q.Set("sort", t.sortCol)
		q.Set("direction", t.sortDir)
	}
	if t.perPageSet {
		q.Set("perPage", strconv.Itoa(t.perPage))
	}
	names := make([]string, 0, len(q))
	for k := range q {
		names = append(names, k)
	}
	sort.Strings(names)
	var sb strings.Builder
	for _, k := range names {
		for _, v := range q[k] {
			fmt.Fprintf(&sb, `<input type="hidden" name="%s" value="%s" />`, html.EscapeString(k), html.EscapeString(v))
		}
	}
	return sb.String()
}

// advField is a column the refined search offers, as the browser reads it.
type advField struct {
	Name    string         `json:"name"`
	Label   string         `json:"label"`
	Kind    string         `json:"kind"`
	Options []FilterOption `json:"options,omitempty"`
}

func (t *Table[T]) advFields() []advField {
	var out []advField
	names := t.GetAdvancedSearchableColumns()
	for _, c := range t.columns {
		if !slices.Contains(names, c.GetName()) {
			continue
		}
		f := advField{Name: c.GetName(), Label: c.FormatLabel(), Kind: columnKind(c)}
		for v, l := range columnOptions(c) {
			f.Options = append(f.Options, FilterOption{Value: v, Label: l})
		}
		sort.Slice(f.Options, func(i, j int) bool { return f.Options[i].Label < f.Options[j].Label })
		out = append(out, f)
	}
	return out
}

// columnOptions are the values a column can hold, with their names.
func columnOptions[T any](c ColumnRenderer[T]) map[string]string {
	if o, ok := c.(interface{ GetFilterOptions() map[string]string }); ok && len(o.GetFilterOptions()) > 0 {
		return o.GetFilterOptions()
	}
	if b, ok := c.(*BadgeColumnDef[T]); ok {
		return b.labels
	}
	return nil
}

func columnKind[T any](c ColumnRenderer[T]) string {
	if k, ok := c.(interface{ ValueKind() string }); ok {
		return k.ValueKind()
	}
	if tc, ok := c.(*TextColumnDef[T]); ok {
		switch {
		case tc.isDateTime:
			return KindDate
		case tc.isMoney:
			return KindNumber
		}
	}
	return KindText
}

// refinedSearchHTML is the button and panel of the refined search: rules on
// any column, joined by and / or. The browser script draws the rules from
// data-adv-fields and submits them as advanced_search.
func (t *Table[T]) refinedSearchHTML() string {
	if t.embed != nil {
		return ""
	}
	adv := t.activeFilters["_advanced_search"]
	hidden := fmt.Sprintf(`<input type="hidden" name="advanced_search" value="%s"%s />`, html.EscapeString(adv), map[bool]string{true: " disabled"}[adv == ""])
	fields := t.advFields()
	if len(fields) == 0 || t.columnFilters && !t.refinedPanel {
		if adv == "" {
			return ""
		}
		return hidden // a saved view's rules are kept through the form
	}
	n := 0
	if c := GetAdvancedSearch(t.activeFilters); c != nil {
		n = len(c.Rules)
	}
	badge, on := "", ""
	if n > 0 {
		badge, on = fmt.Sprintf(`<span class="gf-adv-count">%d</span>`, n), " gf-on"
	}
	b, _ := json.Marshal(fields)
	return hidden + fmt.Sprintf(`<details class="filament-dropdown gf-adv" data-adv-fields="%s"><summary class="filament-icon-btn%s" title="Refined search" aria-label="Refined search">%s%s</summary><div class="filament-menu gf-adv-pop" role="group" aria-label="Refined search"></div></details>`,
		html.EscapeString(string(b)), on, icons.SVG("tune"), badge)
}

// sortMenuHTML lists the sortable columns for the card layout, which has no
// headings to press.
func (t *Table[T]) sortMenuHTML(basePath string) string {
	var sb strings.Builder
	for _, c := range t.columns {
		name := c.GetName()
		if !t.IsSortable(name) {
			continue
		}
		arrow, current := "", ""
		if t.sortCol == name {
			arrow, current = icons.SVG("arrow_downward"), ` aria-current="true"`
			if t.sortDir == "asc" {
				arrow = icons.SVG("arrow_upward")
			}
		}
		fmt.Fprintf(&sb, `<a href="%s"%s><span>%s</span>%s</a>`, t.sortURL(basePath, name), current, html.EscapeString(c.FormatLabel()), arrow)
	}
	if sb.Len() == 0 {
		return ""
	}
	return `<details class="filament-dropdown gf-sort-menu"><summary class="filament-icon-btn" title="Sort" aria-label="Sort">` + icons.SVG("swap_vert") +
		`</summary><div class="filament-menu"><div class="filament-menu-title">Sort by</div>` + sb.String() + `</div></details>`
}

// perPageHTML is the page size select beside the pagination.
func (t *Table[T]) perPageHTML(basePath string) string {
	if t.embed != nil || t.totalCount == 0 {
		return ""
	}
	sizes := append([]int{}, t.GetPerPageOptions()...)
	if !slices.Contains(sizes, t.perPage) {
		sizes = append(sizes, t.perPage)
	}
	sort.Ints(sizes)
	if t.totalCount <= sizes[0] {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(`<select class="gf-per-page" aria-label="Rows per page" data-go>`)
	for _, n := range sizes {
		sel := ""
		if n == t.perPage {
			sel = " selected"
		}
		fmt.Fprintf(&sb, `<option value="%s"%s>%d / page</option>`, html.EscapeString(t.listURLWith(basePath, "perPage", strconv.Itoa(n))), sel, n)
	}
	sb.WriteString(`</select>`)
	return sb.String()
}

// totalRowHTML is TotalRow's row; empty cells are left out of the card.
func (t *Table[T]) totalRowHTML(lead, trail int) string {
	if t.totalRow == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(`<tr class="summary-row summary-row-total gf-total-row">` + strings.Repeat(`<td></td>`, lead))
	for i, c := range t.columns {
		cell := t.totalRow[c.GetName()]
		if i == 0 {
			cell = t.totalLabel
		}
		fmt.Fprintf(&sb, `<td data-col="%s" data-label="%s"%s><span class="table-cell-value">%s</span></td>`,
			html.EscapeString(c.GetName()), html.EscapeString(c.FormatLabel()), t.cellAttrs(c), html.EscapeString(cell))
	}
	sb.WriteString(strings.Repeat(`<td></td>`, trail) + `</tr>`)
	return sb.String()
}

// cellAttrs is the class and visibility every cell of a column shares.
func (t *Table[T]) cellAttrs(c ColumnRenderer[T]) string {
	out := ""
	if a, ok := c.(interface{ GetAlign() string }); ok && a.GetAlign() == "right" {
		out = ` class="gf-num"`
	} else if columnKind(c) == KindDate {
		out = ` class="gf-date"`
	}
	if t.toggleable {
		out += fmt.Sprintf(` :style="!visibleCols['%s'] ? 'display: none;' : ''"`, c.GetName())
		if t.columnsURL != "" && !t.shownCols[c.GetName()] {
			out += ` style="display: none"`
		}
	}
	return out
}

// rowGroup is the group a row is in: what its heading says, and whether those
// words are the panel's and not the record's (see recordMark).
type rowGroup struct {
	text string
	ours bool
}

// groupOf is the group of a record: what the column shows for it, as text.
func (t *Table[T]) groupOf(rec T) rowGroup {
	raw := t.extractFieldValue(rec, t.activeGroup)
	i := slices.IndexFunc(t.columns, func(c ColumnRenderer[T]) bool { return c.GetName() == t.activeGroup })
	if i < 0 {
		return rowGroup{text: groupKey(plain(raw))}
	}
	col := t.columns[i]
	if rc, ok := col.(*ReportColumnDef[T]); ok {
		if v, ok := rc.ExportCell(rec); ok {
			return rowGroup{text: v}
		}
	}
	if ec, ok := col.(interface {
		EvalContextValue(context.Context, T) (any, bool)
	}); ok {
		if v, ok := ec.EvalContextValue(t.ctxOrBg(), rec); ok {
			raw = v
		}
	}
	raw = plain(shownValue(col, rec, raw))
	if o, ok := col.(interface{ ValueLabels() map[string]string }); ok {
		if l := o.ValueLabels()[groupKey(raw)]; l != "" {
			return rowGroup{l, true}
		}
	}
	switch v := raw.(type) {
	case bool:
		if v {
			return rowGroup{"Yes", true}
		}
		return rowGroup{"No", true}
	case time.Time:
		if tc, ok := col.(*TextColumnDef[T]); ok && tc.isDateTime {
			return rowGroup{v.Format(tc.dateTimeFmt), true}
		}
	}
	return rowGroup{groupKey(raw), !typed(raw)}
}

// plain is what a pointer points to, and nil for a nil pointer.
func plain(raw any) any {
	v := reflect.ValueOf(raw)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if !v.IsValid() {
		return nil
	}
	return v.Interface()
}
