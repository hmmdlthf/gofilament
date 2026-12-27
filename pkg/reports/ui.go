package reports

import (
	"fmt"
	"math"
	"net/url"
	"strings"
	"unicode"

	"github.com/golaravel/gofilament/pkg/icons"
)

// Tile is one headline number.
type Tile struct {
	Label string
	Value string
	// Delta is the change against a named period: "+4.2%". DeltaGood colours
	// it: +1 good, -1 bad, 0 neutral. The direction is in the text, so the
	// colour never carries it alone.
	Delta     string
	DeltaGood int
	// Caption is the small print under the value: what the delta compares
	// with, or what the number means.
	Caption string
	Spark   []float64
	URL     string
	// Hint explains the figure on hover.
	Hint string
	// Info, when set, adds an ⓘ button that opens this explanation (HTML):
	// how the figure is worked out. The button sits outside the tile's link.
	Info HTML
}

// Tiles lays stat tiles out in a row that wraps.
func Tiles(tiles ...Tile) string {
	var b strings.Builder
	b.WriteString(`<div class="rp-tiles">`)
	for _, t := range tiles {
		tag, attrs := "div", ""
		if t.URL != "" {
			tag, attrs = "a", fmt.Sprintf(` href="%s"`, esc(t.URL))
		}
		if t.Hint != "" {
			attrs += fmt.Sprintf(` title="%s"`, esc(t.Hint))
		}
		cls := "rp-tile"
		if t.Info != "" {
			// The tile becomes a box; its link (if any) holds the figures and
			// the ⓘ follows it, since a button may not sit inside a link.
			fmt.Fprintf(&b, `<div class="rp-tile rp-tile-info" data-rp-name="%s">`, esc(t.Label)) // the name is for Term.Ref
			cls = "rp-tile-link"
			if tag == "div" {
				cls = "rp-tile-body"
			}
		}
		fmt.Fprintf(&b, `<%s class="%s"%s><div class="rp-tile-label">%s</div><div class="rp-tile-row"><div class="rp-tile-value">%s</div>%s</div>`,
			tag, cls, attrs, esc(t.Label), esc(t.Value), Sparkline(t.Spark))
		if t.Delta != "" || t.Caption != "" {
			b.WriteString(`<div class="rp-tile-foot">`)
			if t.Delta != "" {
				dc := "rp-delta"
				switch {
				case t.DeltaGood > 0:
					dc += " rp-good"
				case t.DeltaGood < 0:
					dc += " rp-bad"
				}
				fmt.Fprintf(&b, `<span class="%s">%s</span> `, dc, esc(t.Delta))
			}
			b.WriteString(esc(t.Caption))
			b.WriteString(`</div>`)
		}
		fmt.Fprintf(&b, `</%s>`, tag)
		if t.Info != "" {
			b.WriteString(string(Info(t.Label, t.Info)))
			b.WriteString(`</div>`)
		}
	}
	b.WriteString(`</div>`)
	return b.String()
}

// Card wraps content in a titled card. body is markup.
func Card(title, subtitle string, body string) string {
	var b strings.Builder
	b.WriteString(`<section class="rp-card">`)
	if title != "" {
		fmt.Fprintf(&b, `<h3 class="rp-h">%s</h3>`, esc(title))
	}
	if subtitle != "" {
		fmt.Fprintf(&b, `<p class="rp-sub">%s</p>`, esc(subtitle))
	}
	b.WriteString(body)
	b.WriteString(`</section>`)
	return b.String()
}

// Grid lays items out in equal columns (1 to 4) that collapse on a narrow
// screen. Each item is markup; a chart or table is wrapped in a card.
func Grid(columns int, items ...string) string {
	if columns < 1 {
		columns = 1
	}
	if columns > 4 {
		columns = 4
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="rp-grid-%d">`, columns)
	for _, it := range items {
		b.WriteString(it)
	}
	b.WriteString(`</div>`)
	return b.String()
}

// Wide makes an item span two columns of a Grid.
func Wide(item string) string { return `<div class="rp-span-2">` + item + `</div>` }

// Option is one choice of a filter.
type Option struct{ Value, Label string }

// Filters is the row of controls above a report. It is a GET form: changing
// a control reloads the page with the choice in the address, so a filtered
// view can be bookmarked and shared, and every figure below it is computed
// for the same slice.
type Filters struct {
	action string
	parts  []string
	chips  []filterChip
	query  url.Values
	chipOn bool
	// added counts the chips the control added last, for Quiet.
	added int
}

// filterChip is an active choice shown as a removable chip.
type filterChip struct {
	keys  []string
	label string
	value string
	// reset is what removing the chip sets its keys to: "" drops them, an
	// "All" option's value keeps a page that reads a saved choice honest.
	reset string
}

// NewFilters starts a filter row that submits to action (the page's own URL).
func NewFilters(action string) *Filters { return &Filters{action: action} }

// Select adds a drop-down.
func (f *Filters) Select(name, label, current string, options ...Option) *Filters {
	f.added = 0
	var b strings.Builder
	fmt.Fprintf(&b, `<label class="rp-filter"><span>%s</span><select name="%s" data-rp-submit>`, esc(label), esc(name))
	for _, o := range options {
		sel := ""
		if o.Value == current {
			sel = " selected"
		}
		fmt.Fprintf(&b, `<option value="%s"%s>%s</option>`, esc(o.Value), sel, esc(o.Label))
	}
	b.WriteString(`</select></label>`)
	f.parts = append(f.parts, b.String())
	// The first option is the unfiltered one: choosing it shows no chip.
	if len(options) > 0 && current != options[0].Value {
		for _, o := range options {
			if o.Value == current {
				f.chips = append(f.chips, filterChip{[]string{name}, label, o.Label, options[0].Value})
				f.added++
			}
		}
	}
	return f
}

// Quiet keeps the control added last out of the chips: a month picker that
// always has a value, for one.
func (f *Filters) Quiet() *Filters {
	f.chips = f.chips[:len(f.chips)-f.added]
	f.added = 0
	return f
}

// DateRange adds a from/to pair of date boxes (values as 2006-01-02). Either
// side may be empty for an open range.
func (f *Filters) DateRange(fromName, toName, label, from, to string) *Filters {
	f.added = 0
	f.parts = append(f.parts, fmt.Sprintf(`<div class="rp-filter rp-filter-range"><span>%s</span><div class="rp-range"><input type="date" name="%s" value="%s" aria-label="%s from" data-rp-submit><i>–</i><input type="date" name="%s" value="%s" aria-label="%s to" data-rp-submit><select data-range-preset aria-label="Quick range"><option value="">Quick range</option>`+
		`<option value="today">Today</option><option value="7d">Last 7 days</option><option value="30d">Last 30 days</option>`+
		`<option value="month">This month</option><option value="lastmonth">Last month</option>`+
		`<option value="quarter">This quarter</option><option value="year">This year</option><option value="clear">Clear</option></select></div></div>`,
		esc(label), esc(fromName), esc(from), esc(label), esc(toName), esc(to), esc(label)))
	if from != "" || to != "" {
		v := from + " – " + to
		switch {
		case to == "":
			v = "from " + from
		case from == "":
			v = "until " + to
		}
		f.chips = append(f.chips, filterChip{[]string{fromName, toName}, label, v, ""})
		f.added++
	}
	return f
}

// Multi adds a drop-down of checkboxes: several values of one name, sent
// together when Apply is pressed. selected holds the chosen values.
func (f *Filters) Multi(name, label string, selected []string, options ...Option) *Filters {
	f.added = 0
	on := map[string]bool{}
	for _, v := range selected {
		on[v] = true
	}
	var b strings.Builder
	var names []string
	fmt.Fprintf(&b, `<div class="rp-filter rp-filter-multi"><span>%s</span><details class="rp-multi"><summary>`, esc(label))
	for _, o := range options {
		if on[o.Value] {
			names = append(names, o.Label)
		}
	}
	switch len(names) {
	case 0:
		b.WriteString(`All`)
	case 1:
		b.WriteString(esc(names[0]))
	default:
		fmt.Fprintf(&b, `%d selected`, len(names))
	}
	b.WriteString(`</summary><div class="rp-multi-pop">`)
	for _, o := range options {
		chk := ""
		if on[o.Value] {
			chk = " checked"
		}
		fmt.Fprintf(&b, `<label><input type="checkbox" name="%s" value="%s"%s> %s</label>`, esc(name), esc(o.Value), chk, esc(o.Label))
	}
	b.WriteString(`<button type="submit" class="rp-apply">Apply</button></div></details></div>`)
	f.parts = append(f.parts, b.String())
	if len(names) > 0 {
		f.chips = append(f.chips, filterChip{[]string{name}, label, strings.Join(names, ", "), ""})
		f.added++
	}
	return f
}

// Chips shows each active choice as a removable chip above the row, with a
// Clear all link. current is the page's query, so removing a chip keeps
// every other value.
func (f *Filters) Chips(current url.Values) *Filters {
	f.chipOn, f.query = true, current
	return f
}

func (f *Filters) chipsHTML() string {
	if !f.chipOn || len(f.chips) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<div class="rp-chips">`)
	var all []string
	for _, c := range f.chips {
		set := []string{}
		for _, k := range c.keys {
			set = append(set, k, c.reset)
			all = append(all, k, c.reset)
		}
		fmt.Fprintf(&b, `<a class="rp-chip" href="%s" title="Remove"><b>%s</b> %s <i aria-hidden="true">×</i></a>`, esc(WithQuery(f.action, f.query, set...)), esc(c.label), esc(c.value))
	}
	fmt.Fprintf(&b, `<a class="rp-chip-clear" href="%s">Clear all</a></div>`, esc(WithQuery(f.action, f.query, all...)))
	return b.String()
}

// Search adds a text box.
func (f *Filters) Search(name, placeholder, current string) *Filters {
	f.parts = append(f.parts, fmt.Sprintf(`<label class="rp-filter rp-filter-search"><span>Search</span><input type="search" name="%s" value="%s" placeholder="%s"></label>`,
		esc(name), esc(current), esc(placeholder)))
	return f
}

// Keep carries a value through the form without showing it.
func (f *Filters) Keep(name, value string) *Filters {
	if value != "" {
		f.parts = append(f.parts, fmt.Sprintf(`<input type="hidden" name="%s" value="%s">`, esc(name), esc(value)))
	}
	return f
}

// Extra adds markup at the end of the row: an export button, a note.
func (f *Filters) Extra(markup string) *Filters {
	f.parts = append(f.parts, `<div class="rp-filter-extra">`+markup+`</div>`)
	return f
}

// Render writes the filter row.
func (f *Filters) Render() string {
	return fmt.Sprintf(`<form class="rp-filters" method="get" action="%s">%s</form>%s`, esc(f.action), strings.Join(f.parts, ""), f.chipsHTML())
}

// WithQuery returns base with the given query values set, keeping the rest.
func WithQuery(base string, current url.Values, set ...string) string {
	q := url.Values{}
	for k, v := range current {
		q[k] = v
	}
	for i := 0; i+1 < len(set); i += 2 {
		if set[i+1] == "" {
			q.Del(set[i])
		} else {
			q.Set(set[i], set[i+1])
		}
	}
	if len(q) == 0 {
		return base
	}
	return base + "?" + q.Encode()
}

// Col is a table column.
type Col struct {
	Title string
	// Num right-aligns the column and sets its figures in equal widths.
	Num  bool
	Hint string
	// Wrap lets the column's text run onto more lines in a compact table,
	// whose cells otherwise stay on one line: for notes and descriptions.
	Wrap bool
	// Key names the column for Choose and Picker, and for Term.Ref. A column with no key is
	// always shown.
	Key string
	// Optional hides a keyed column unless it is chosen.
	Optional bool
}

// Row is a table row. A cell is a string (escaped) or HTML (written as is).
type Row struct {
	Cells []any
	// Href makes the whole row a link.
	Href string
	// Strong sets the row in bold: a subtotal.
	Strong bool
	// Tone tints the row: "warn", "bad", "good" or "muted".
	Tone string
}

// Table is a report table.
type Table struct {
	cols    []Col
	rows    []Row
	foot    *Row
	empty   string
	compact bool
	plain   bool
	// chosen holds the keys picked with Choose; nil shows the defaults.
	chosen map[string]bool
	picker *picker
}

// NewTable starts a table.
func NewTable(cols ...Col) *Table {
	return &Table{cols: cols, empty: "Nothing to show for this selection."}
}

// Add adds rows.
func (t *Table) Add(rows ...Row) *Table { t.rows = append(t.rows, rows...); return t }

// AddRow adds a row of cells with no link.
func (t *Table) AddRow(cells ...any) *Table { t.rows = append(t.rows, Row{Cells: cells}); return t }

// Total sets the totals row at the foot.
func (t *Table) Total(cells ...any) *Table { t.foot = &Row{Cells: cells}; return t }

// Empty sets the message shown when there are no rows.
func (t *Table) Empty(msg string) *Table { t.empty = msg; return t }

// Compact tightens the rows, for a long table.
func (t *Table) Compact() *Table { t.compact = true; return t }

// Plain leaves out the sorting and the filters in the headings, for a table
// that is only the first rows of a list or whose rows add up in order.
//
// Otherwise a table of three rows or more has them, as in a spreadsheet: a
// heading's button sorts the rows, lists the column's values with how many
// rows have each, and takes a range for figures (Col.Num). It works in the
// browser, on the rows of the table; a total that is the sum of its column
// follows. Rows marked Strong make a statement, not a list, and turn it off,
// as do rows with fields to fill in. For a list too long to send whole, see
// LiveList.
func (t *Table) Plain() *Table { t.plain = true; return t }

// tools says which columns can be sorted and filtered, or nil.
func (t *Table) tools() []bool {
	if t.plain || len(t.rows) < 3 {
		return nil
	}
	out := make([]bool, len(t.cols))
	for i, c := range t.cols {
		out[i] = c.Title != ""
	}
	for _, r := range t.rows {
		if r.Strong {
			return nil
		}
		for i, c := range r.Cells {
			h, ok := c.(HTML)
			if !ok {
				continue
			}
			if x := strings.ReplaceAll(string(h), `<input type="hidden"`, ""); strings.Contains(x, "<input") || strings.Contains(x, "<select") || strings.Contains(x, "<textarea") {
				return nil
			}
			if i < len(out) && strings.Contains(string(h), "<form") {
				out[i] = false
			}
		}
	}
	return out
}

// LiveList shows a list page (a filament.Report) inside another screen: its
// search, the filters in its headings, sorting, columns and pages, each
// answered without leaving the screen. url is the list's address with the
// filters and page size to start from. It is fetched once it is near the
// window; until then, or without scripts, first is shown, which is usually a
// Plain table of the first rows.
//
// A link with the attribute data-list-all in the same card follows the list,
// so that it opens the whole page as it is narrowed here.
func LiveList(url string, first string) string {
	return fmt.Sprintf(`<div class="gf-live-list" data-live-list="%s">%s</div>`, esc(url), first)
}

// Len reports how many rows the table has.
func (t *Table) Len() int { return len(t.rows) }

func cell(v any) string {
	switch x := v.(type) {
	case HTML:
		return string(x)
	case string:
		return esc(x)
	case nil:
		return ""
	}
	return esc(fmt.Sprint(v))
}

// Render writes the table.
func (t *Table) Render() string {
	var b strings.Builder
	cls := "rp-table"
	if t.compact {
		cls += " rp-table-compact"
	}
	// rows become cards where the columns wouldn't fit side by side: on a
	// phone from four columns, on a tablet (beside the menu) from five
	cards := t.visibleCount() >= 4
	if cards {
		cls += " rp-cards"
	}
	if t.visibleCount() >= 5 {
		cls += " rp-cards-wide"
	}
	b.WriteString(t.pickerHTML())
	tools := t.tools()
	if tools != nil && cards {
		// cards have no headings: one button over them lists the columns
		b.WriteString(`<div class="rp-tf-bar"><button type="button" data-tf-menu aria-haspopup="dialog">` + icons.SVG("filter_alt") + `Sort and filter</button></div>`)
	}
	fmt.Fprintf(&b, `<div class="rp-table-wrap"><table class="%s"><thead><tr>`, cls)
	for i, c := range t.cols {
		if !t.shown(i) {
			continue
		}
		attrs := ""
		if c.Num {
			attrs = ` class="rp-num"`
		}
		if c.Hint != "" {
			attrs += fmt.Sprintf(` title="%s"`, esc(c.Hint))
		}
		title := esc(c.Title)
		if tools != nil && tools[i] {
			title = fmt.Sprintf(`<span class="gf-colf-th"><span>%s</span><button type="button" class="gf-colf-btn" data-tf="%s" aria-haspopup="dialog" aria-expanded="false" title="Filter %s" aria-label="Filter %s">%s</button></span>`,
				title, title, title, title, icons.SVG("filter_alt"))
		}
		fmt.Fprintf(&b, `<th%s>%s</th>`, attrs, title)
	}
	b.WriteString(`</tr></thead><tbody>`)
	if len(t.rows) == 0 {
		fmt.Fprintf(&b, `<tr><td colspan="%d" class="rp-empty">%s</td></tr>`, t.visibleCount(), esc(t.empty))
	}
	writeRow := func(r Row, tag string, foot bool) {
		var cl []string
		if r.Strong {
			cl = append(cl, "rp-strong")
		}
		if r.Tone != "" {
			cl = append(cl, "rp-tone-"+r.Tone)
		}
		attrs := ""
		if r.Href != "" {
			cl = append(cl, "rp-link-row")
			attrs = fmt.Sprintf(` data-href="%s" tabindex="0"`, esc(r.Href))
		}
		if len(cl) > 0 {
			attrs += fmt.Sprintf(` class="%s"`, strings.Join(cl, " "))
		}
		fmt.Fprintf(&b, `<tr%s>`, attrs)
		first := true
		for i, c := range r.Cells {
			if !t.shown(i) {
				continue
			}
			num := ""
			if i < len(t.cols) && t.cols[i].Num {
				num = ` class="rp-num"`
			} else if i < len(t.cols) && t.cols[i].Wrap {
				num = ` class="rp-wrap"`
			}
			content := cell(c)
			if first && r.Href != "" {
				content = fmt.Sprintf(`<a href="%s">%s</a>`, esc(r.Href), content)
			}
			first = false
			if cards && i < len(t.cols) && content != "" {
				num += fmt.Sprintf(` data-label="%s"`, esc(t.cols[i].Title))
			}
			if i < len(t.cols) && t.cols[i].Key != "" {
				num += fmt.Sprintf(` data-col="%s"`, esc(t.cols[i].Key)) // for Term.Ref
			}
			if text, ok := c.(string); ok && !foot && strings.ContainsFunc(text, unicode.IsLetter) {
				key := "" // a name or a note somebody typed: not translated
				if i < len(t.cols) {
					key = t.cols[i].Key
				}
				num += fmt.Sprintf(` data-record="%s"`, esc(key))
			}
			fmt.Fprintf(&b, `<%s%s>%s</%s>`, tag, num, content, tag)
		}
		b.WriteString(`</tr>`)
	}
	for _, r := range t.rows {
		writeRow(r, "td", false)
	}
	b.WriteString(`</tbody>`)
	if t.foot != nil {
		b.WriteString(`<tfoot>`)
		writeRow(*t.foot, "td", true)
		b.WriteString(`</tfoot>`)
	}
	b.WriteString(`</table></div>`)
	return b.String()
}

// Badge is a small label. tone is "good", "warn", "bad", "info" or "" for
// neutral.
func Badge(text, tone string) HTML {
	cls := "rp-badge"
	if tone != "" {
		cls += " rp-badge-" + tone
	}
	return HTML(fmt.Sprintf(`<span class="%s">%s</span>`, cls, esc(text)))
}

// Callout is a boxed note: a finding, a warning, an explanation. tone is
// "info", "warn", "bad" or "good". body is markup.
func Callout(tone, title, body string) string {
	return fmt.Sprintf(`<div class="rp-callout rp-callout-%s"><strong>%s</strong><div>%s</div></div>`, esc(tone), esc(title), body)
}

// Tab is one tab of a Tabs row.
type Tab struct{ Label, URL string }

// Tabs writes a row of tabs as links; active is the index of the current one.
func Tabs(active int, tabs ...Tab) string {
	var b strings.Builder
	b.WriteString(`<nav class="rp-tabs">`)
	for i, t := range tabs {
		cls := ""
		if i == active {
			cls = ` class="rp-tab-on" aria-current="page"`
		}
		fmt.Fprintf(&b, `<a href="%s"%s>%s</a>`, esc(t.URL), cls, esc(t.Label))
	}
	b.WriteString(`</nav>`)
	return b.String()
}

// Pair is one line of a KeyValue list. Value is a string or HTML.
type Pair struct {
	Key   string
	Value any
}

// KeyValue writes a list of labelled values: the facts about one record.
func KeyValue(pairs ...Pair) string {
	var b strings.Builder
	b.WriteString(`<dl class="rp-kv">`)
	for _, p := range pairs {
		fmt.Fprintf(&b, `<div><dt>%s</dt><dd>%s</dd></div>`, esc(p.Key), cell(p.Value))
	}
	b.WriteString(`</dl>`)
	return b.String()
}

// Part is one part of a whole.
type Part struct {
	Name  string
	Value float64
	Slot  int    // categorical slot 1 to 8; 0 takes the position
	Tone  string // "good", "warn", "serious", "bad" or "muted": a status colour in place of a slot
	Step  int    // 1 to 5: a step of one hue, for parts that are in an order
}

func partColor(p Part, i int) string {
	switch p.Tone {
	case "good":
		return "var(--rp-good)"
	case "warn":
		return "var(--rp-warn)"
	case "serious":
		return "var(--rp-serious)"
	case "bad":
		return "var(--rp-bad)"
	case "muted":
		return "var(--rp-muted)"
	}
	if p.Step >= 1 && p.Step <= 5 {
		return fmt.Sprintf("var(--rp-o%d)", p.Step)
	}
	if p.Slot >= 1 && p.Slot <= 8 {
		return fmt.Sprintf("var(--rp-s%d)", p.Slot)
	}
	return fmt.Sprintf("var(--rp-s%d)", i%8+1)
}

// Segmented draws one whole split into parts as a single bar with a legend
// that carries each part's amount and share.
func Segmented(format func(float64) string, parts ...Part) string {
	total := 0.0
	for _, p := range parts {
		total += math.Max(p.Value, 0)
	}
	var b strings.Builder
	b.WriteString(`<div class="rp-seg-wrap"><div class="rp-seg">`)
	if total > 0 {
		for i, p := range parts {
			if p.Value <= 0 {
				continue
			}
			fmt.Fprintf(&b, `<i style="flex:%s;--c:%s" class="rp-hit" tabindex="0" data-tip="%s"></i>`, f1(p.Value/total*1000), partColor(p, i),
				tipAttr(tip{T: p.Name, R: []tipRow{{C: partColor(p, i), N: Percent(p.Value / total), V: format(p.Value)}}}))
		}
	}
	b.WriteString(`</div><div class="rp-seg-legend">`)
	for i, p := range parts {
		share := ""
		if total > 0 {
			share = Percent(math.Max(p.Value, 0) / total)
		}
		fmt.Fprintf(&b, `<div><i class="rp-key" style="--c:%s"></i><span>%s</span><b>%s</b><em>%s</em></div>`, partColor(p, i), esc(p.Name), esc(format(p.Value)), share)
	}
	b.WriteString(`</div></div>`)
	return b.String()
}

// BarRow is one row of a BarList.
type BarRow struct {
	Label string
	Value float64
	// Parts splits the bar (a stacked row). Their sum is the row's value.
	Parts []Part
	// Note is small print after the label.
	Note string
	Href string
	// Text replaces the formatted value at the end of the bar.
	Text string
}

// BarList draws ranked horizontal bars, one per row: the form for comparing
// named things (programmes, campuses, cashiers). All bars take one colour
// unless a row has Parts.
func BarList(format func(float64) string, rows ...BarRow) string {
	max := 0.0
	for _, r := range rows {
		max = math.Max(max, r.Value)
	}
	var b strings.Builder
	b.WriteString(`<div class="rp-bars">`)
	if len(rows) == 0 {
		b.WriteString(`<div class="rp-empty">Nothing to show for this selection.</div>`)
	}
	for _, r := range rows {
		tag, attrs := "div", ""
		if r.Href != "" {
			tag, attrs = "a", fmt.Sprintf(` href="%s"`, esc(r.Href))
		}
		text := r.Text
		if text == "" {
			text = format(r.Value)
		}
		note := ""
		if r.Note != "" {
			note = fmt.Sprintf(` <small>%s</small>`, esc(r.Note))
		}
		fmt.Fprintf(&b, `<%s class="rp-bar-row"%s><span class="rp-bar-label">%s%s</span><span class="rp-bar-track">`, tag, attrs, esc(r.Label), note)
		w := 0.0
		if max > 0 {
			w = math.Max(r.Value, 0) / max * 100
		}
		if len(r.Parts) > 0 && r.Value > 0 {
			fmt.Fprintf(&b, `<span class="rp-bar-stack" style="width:%s%%">`, f1(w))
			for i, p := range r.Parts {
				if p.Value <= 0 {
					continue
				}
				fmt.Fprintf(&b, `<i style="flex:%s;--c:%s" class="rp-hit" data-tip="%s"></i>`, f1(p.Value/r.Value*1000), partColor(p, i),
					tipAttr(tip{T: r.Label, R: []tipRow{{C: partColor(p, i), N: p.Name, V: format(p.Value)}}}))
			}
			b.WriteString(`</span>`)
		} else {
			fmt.Fprintf(&b, `<i class="rp-bar-fill" style="width:%s%%"></i>`, f1(w))
		}
		fmt.Fprintf(&b, `</span><span class="rp-bar-value">%s</span></%s>`, esc(text), tag)
	}
	b.WriteString(`</div>`)
	return b.String()
}

// Legend writes a legend for parts used across several rows of a BarList.
func Legend(parts ...Part) string {
	var b strings.Builder
	b.WriteString(`<div class="rp-legend">`)
	for i, p := range parts {
		fmt.Fprintf(&b, `<span><i class="rp-key" style="--c:%s"></i>%s</span>`, partColor(p, i), esc(p.Name))
	}
	b.WriteString(`</div>`)
	return b.String()
}

// Stage is one stage of a funnel.
type Stage struct {
	Name  string
	Count float64
	Note  string
	Href  string
}

// Funnel draws the stages of a pipeline as bars on one baseline, each with
// its count and the share that came through from the stage before. The
// stages are in order, so they take one colour stepping from light to dark.
func Funnel(stages ...Stage) string {
	var b strings.Builder
	b.WriteString(`<div class="rp-funnel">`)
	max := 0.0
	for _, s := range stages {
		max = math.Max(max, s.Count)
	}
	for i, s := range stages {
		w := 0.0
		if max > 0 {
			w = s.Count / max * 100
		}
		conv := ""
		if i > 0 && stages[i-1].Count > 0 {
			conv = Percent(s.Count/stages[i-1].Count) + " of " + strings.ToLower(stages[i-1].Name)
		}
		tag, attrs := "div", ""
		if s.Href != "" {
			tag, attrs = "a", fmt.Sprintf(` href="%s"`, esc(s.Href))
		}
		step := i
		if step > 4 {
			step = 4
		}
		fmt.Fprintf(&b, `<%s class="rp-funnel-row"%s><span class="rp-bar-label">%s</span><span class="rp-bar-track"><i class="rp-bar-fill rp-ord-%d" style="width:%s%%"></i></span><span class="rp-bar-value">%s</span><span class="rp-funnel-conv">%s</span></%s>`,
			tag, attrs, esc(s.Name), step+1, f1(w), esc(Number(s.Count)), esc(conv), tag)
		if s.Note != "" {
			fmt.Fprintf(&b, `<div class="rp-funnel-note">%s</div>`, esc(s.Note))
		}
	}
	b.WriteString(`</div>`)
	return b.String()
}

// Meter draws one ratio against its limit: seats filled, budget used.
func Meter(ratio float64, tone string) HTML {
	if ratio < 0 {
		ratio = 0
	}
	w := math.Min(ratio, 1) * 100
	cls := "rp-meter"
	if tone != "" {
		cls += " rp-meter-" + tone
	}
	return HTML(fmt.Sprintf(`<span class="%s" role="meter" aria-valuenow="%s" aria-valuemin="0" aria-valuemax="100"><i style="width:%s%%"></i></span>`, cls, f1(ratio*100), f1(w)))
}
