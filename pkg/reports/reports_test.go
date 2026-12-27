package reports

import (
	"strings"
	"testing"
)

func TestCompact(t *testing.T) {
	for in, want := range map[float64]string{0: "0", 1284: "1,284", 12900: "12.9K", 4.2e6: "4.2M", 3.14e9: "3.14B", -2.5e6: "-2.5M", 260.5e6: "260.5M"} {
		if got := Compact(in); got != want {
			t.Errorf("Compact(%v) = %q, want %q", in, got, want)
		}
	}
	if got := Number(-1234567.4); got != "-1,234,567" {
		t.Errorf("Number = %q", got)
	}
	if got := Percent(0.584); got != "58.4%" {
		t.Errorf("Percent = %q", got)
	}
}

func TestNiceScale(t *testing.T) {
	min, max, step := niceScale(0, 389e6, 4)
	if min != 0 || max != 400e6 || step != 100e6 {
		t.Errorf("niceScale = %v %v %v", min, max, step)
	}
	if min, _, _ := niceScale(-30, 90, 4); min > -30 {
		t.Errorf("scale does not cover the negative values: min %v", min)
	}
}

func TestChartEscapesAndHasTableView(t *testing.T) {
	out := NewBarChart(`Revenue <script>`).Labels("Jan", `<b>Feb</b>`).
		Add(Series{Name: `A & "B"`, Values: []float64{1, 2}}, Series{Name: "C", Values: []float64{3, 4}, Line: true}).
		Links("/a", "").Render()
	for _, bad := range []string{"<script>", "<b>Feb"} {
		if strings.Contains(out, bad) {
			t.Errorf("chart wrote %q unescaped", bad)
		}
	}
	for _, want := range []string{`class="rp-legend"`, `class="rp-tableview"`, `data-href="/a"`, `data-rp-toggle`, `A &amp; &#34;B&#34;`} {
		if !strings.Contains(out, want) {
			t.Errorf("chart is missing %q", want)
		}
	}
	if one := NewLineChart("One").Labels("a", "b").Add(Series{Name: "Only", Values: []float64{1, 2}}).Render(); strings.Contains(one, `class="rp-legend"`) {
		t.Error("a single series needs no legend")
	}
	if empty := NewBarChart("Empty").Render(); !strings.Contains(empty, "Nothing to show") {
		t.Error("an empty chart should say so")
	}
}

func TestStackedBarsAddUp(t *testing.T) {
	// The scale must cover the stack, not just the largest single value.
	out := NewBarChart("S").Labels("x").Stacked().Add(Series{Name: "a", Values: []float64{60}}, Series{Name: "b", Values: []float64{70}}).Render()
	if !strings.Contains(out, ">150<") && !strings.Contains(out, ">200<") {
		t.Errorf("axis does not reach the stack total of 130:\n%s", out)
	}
}

func TestTableRowsAndTotals(t *testing.T) {
	out := NewTable(Col{Title: "Name"}, Col{Title: "Amount", Num: true}).
		Add(Row{Cells: []any{"<i>x</i>", HTML("<b>1</b>")}, Href: "/r/1", Tone: "warn"}).Total("Total", "1").Render()
	for _, want := range []string{"&lt;i&gt;x", "<b>1</b>", `data-href="/r/1"`, "rp-tone-warn", "<tfoot>", `class="rp-num"`} {
		if !strings.Contains(out, want) {
			t.Errorf("table is missing %q", want)
		}
	}
	if empty := NewTable(Col{Title: "A"}).Empty("No rows").Render(); !strings.Contains(empty, "No rows") {
		t.Error("empty table should show its message")
	}
}

func TestFiltersKeepState(t *testing.T) {
	out := NewFilters("/admin/revenue").Select("campus", "Campus", "2", Option{"", "All"}, Option{"2", "Kandy"}).Keep("period", "2026-11").Render()
	for _, want := range []string{`method="get"`, `action="/admin/revenue"`, `<option value="2" selected>Kandy`, `name="period" value="2026-11"`, "data-rp-submit"} {
		if !strings.Contains(out, want) {
			t.Errorf("filters are missing %q", want)
		}
	}
	if got := WithQuery("/x", map[string][]string{"a": {"1"}}, "b", "2", "a", ""); got != "/x?b=2" {
		t.Errorf("WithQuery = %q", got)
	}
}

func TestFiltersRangeMultiChips(t *testing.T) {
	q := map[string][]string{"campus": {"2"}, "from": {"2026-01-01"}, "fac": {"a", "b"}}
	out := NewFilters("/r").
		Select("campus", "Campus", "2", Option{"", "All"}, Option{"2", "Kandy"}).
		DateRange("from", "to", "Dates", "2026-01-01", "").
		Multi("fac", "Faculty", []string{"a", "b"}, Option{"a", "Arts"}, Option{"b", "Biz"}, Option{"c", "Law"}).
		Chips(q).Render()
	for _, want := range []string{`type="date" name="from" value="2026-01-01"`, `data-range-preset`, `value="lastmonth"`, `<input type="checkbox" name="fac" value="a" checked>`, `2 selected`, `class="rp-chip"`, `from 2026-01-01`, `Arts, Biz`, `Clear all`, `href="/r?fac=a&amp;fac=b&amp;from=2026-01-01"`} {
		if !strings.Contains(out, want) {
			t.Errorf("filters are missing %q in %s", want, out)
		}
	}
	if strings.Contains(NewFilters("/r").Select("a", "A", "", Option{"", "All"}).Chips(nil).Render(), "rp-chips") {
		t.Error("no chips without an active choice")
	}
}

func TestChipsSkipDefaultAndReset(t *testing.T) {
	q := map[string][]string{"campus": {"2"}, "period": {"2026-11"}}
	out := NewFilters("/r").
		Select("period", "Month", "2026-11", Option{"2026-11", "Nov"}, Option{"2026-10", "Oct"}).Quiet().
		Select("campus", "Campus", "2", Option{"0", "All campuses"}, Option{"2", "Kandy"}).
		Select("faculty", "Faculty", "0", Option{"0", "All faculties"}, Option{"1", "Arts"}).
		Chips(q).Render()
	if strings.Contains(out, "All faculties</a>") || strings.Contains(out, "<b>Month</b>") {
		t.Errorf("default and quiet choices must not be chips: %s", out)
	}
	if !strings.Contains(out, `<b>Campus</b> Kandy`) || !strings.Contains(out, `campus=0`) {
		t.Errorf("campus chip should reset to its All value: %s", out)
	}
}

func TestWaterfallRunsATotal(t *testing.T) {
	out := Waterfall("W", "", Compact, Step{Label: "Open", Value: 100, Total: true}, Step{Label: "Less", Value: -30}, Step{Label: "Close", Value: 70, Total: true})
	if !strings.Contains(out, "var(--rp-down)") || !strings.Contains(out, "var(--rp-total)") {
		t.Error("waterfall should colour totals and decreases apart")
	}
}

func TestTableExport(t *testing.T) {
	tb := NewTable(Col{Title: "Programme"}, Col{Title: "Earned", Num: true}).
		Add(Row{Cells: []any{HTML(`<a href="/x">BSc &amp; MSc</a>`), "1,234,567"}}, Row{Cells: []any{"Law", "–"}}).
		Total("Total", "−1,200.50")
	h, rows := tb.Records()
	if len(h) != 2 || len(rows) != 3 {
		t.Fatalf("records: %v %v", h, rows)
	}
	if rows[0][0] != "BSc & MSc" || rows[0][1] != "1234567" || rows[1][1] != "" || rows[2][1] != "-1200.50" {
		t.Fatalf("cells: %v", rows)
	}
	if !strings.Contains(string(tb.CSV()), "Law,") {
		t.Fatal("csv has no rows")
	}
	book, err := tb.XLSX("Revenue by programme, a name that is far too long")
	if err != nil || len(book) < 4 || string(book[:2]) != "PK" {
		t.Fatalf("xlsx: %v", err)
	}
}

func TestTableWrapColumn(t *testing.T) {
	out := NewTable(Col{Title: "Receipt"}, Col{Title: "Note", Wrap: true}, Col{Title: "Amount", Num: true}).Compact().
		AddRow("R-1", "a long note", "100").Render()
	if !strings.Contains(out, `<td class="rp-wrap" data-record="">a long note</td>`) || !strings.Contains(out, `<td class="rp-num">100</td>`) {
		t.Fatalf("wrap column not marked: %s", out)
	}
}

func TestTableBecomesCards(t *testing.T) {
	table := func(n int) string {
		cols, cells := make([]Col, n), make([]any, n)
		for i := range cols {
			cols[i], cells[i] = Col{Title: "Col <" + string(rune('A'+i))}, "x"
		}
		return NewTable(cols...).Add(Row{Cells: cells}).Render()
	}
	if s := table(3); strings.Contains(s, "rp-cards") {
		t.Error("three columns fit on a phone")
	}
	if s := table(4); !strings.Contains(s, "rp-cards") || strings.Contains(s, "rp-cards-wide") || !strings.Contains(s, `data-label="Col &lt;B"`) {
		t.Errorf("four columns: %s", s)
	}
	if s := table(5); !strings.Contains(s, "rp-cards-wide") {
		t.Error("five columns don't fit beside the menu on a tablet")
	}
}
