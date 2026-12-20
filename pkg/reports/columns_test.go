package reports

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
)

// keyless is a table built the way every table was before keyed columns.
func keyless() *Table {
	return NewTable(Col{Title: "Name"}, Col{Title: "Amount", Num: true}, Col{Title: "Note", Wrap: true}).
		Add(Row{Cells: []any{"Ann", "1,200", "x"}, Href: "/a", Tone: "warn"}).
		AddRow("Bo", "–", HTML("<b>y</b>")).
		Total("Total", "1,200", "")
}

func keyed() *Table {
	return NewTable(Col{Title: "A", Key: "a"}, Col{Title: "B", Key: "b", Optional: true, Num: true}, Col{Title: "C", Key: "c"}).
		Add(Row{Cells: []any{"a1", "1,000", "c1"}, Href: "/r1"}).
		AddRow("a2", "2,000", "c2").
		Total("Total", "3,000", "")
}

func TestTableWithoutKeysUnchanged(t *testing.T) {
	before := keyless().Render()
	tb := keyless().Choose(nil)
	if after := tb.Render(); after != before {
		t.Errorf("Choose(nil) changed a table without keys:\n%s\n%s", before, after)
	}
	h0, r0 := keyless().Records()
	h1, r1 := tb.Records()
	if !reflect.DeepEqual(h0, h1) || !reflect.DeepEqual(r0, r1) {
		t.Errorf("Choose(nil) changed the records")
	}
	if got := keyless().Choose([]string{"zzz"}).Render(); got != before {
		t.Errorf("Choose with unknown keys changed a table without keys")
	}
}

func TestChooseShowsDefaultsAndChosen(t *testing.T) {
	if got := keyed().Visible(); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Errorf("without Choose, Visible = %v, want [a c]", got)
	}
	if got := keyed().Choose(nil).Visible(); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Errorf("Choose(nil).Visible = %v, want [a c]", got)
	}
	tb := keyed().Choose([]string{"b"})
	if got := tb.Visible(); !reflect.DeepEqual(got, []string{"b"}) {
		t.Errorf("Choose(b).Visible = %v, want [b]", got)
	}
	// The table's own order wins over the order asked for.
	if got := keyed().Choose([]string{"c", "b", "a"}).Visible(); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("Visible = %v, want [a b c]", got)
	}
	// A column with no key is always shown.
	mixed := NewTable(Col{Title: "Plain"}, Col{Title: "A", Key: "a"}, Col{Title: "B", Key: "b", Optional: true}).
		AddRow("p", "x", "y").Choose([]string{"b"})
	h, rows := mixed.Records()
	if !reflect.DeepEqual(h, []string{"Plain", "B"}) || !reflect.DeepEqual(rows[0], []string{"p", "y"}) {
		t.Errorf("key-less column dropped: %v %v", h, rows)
	}

	h, rows = tb.Records()
	if !reflect.DeepEqual(h, []string{"B"}) {
		t.Errorf("headers = %v, want [B]", h)
	}
	for _, r := range rows {
		if len(r) != len(h) {
			t.Errorf("row %v is not as wide as the headers %v", r, h)
		}
	}
	if !reflect.DeepEqual(rows, [][]string{{"1000"}, {"2000"}, {"3000"}}) {
		t.Errorf("rows = %v", rows)
	}
	h, rows = keyed().Records()
	if !reflect.DeepEqual(h, []string{"A", "C"}) || !reflect.DeepEqual(rows[2], []string{"Total", ""}) {
		t.Errorf("default records = %v %v", h, rows)
	}
	csv := string(keyed().CSV())
	if strings.Contains(csv, "1000") || !strings.Contains(csv, "A,C") {
		t.Errorf("CSV carries a hidden column: %q", csv)
	}

	out := keyed().Render()
	if strings.Contains(out, ">B<") || strings.Contains(out, "1,000") || strings.Contains(out, "3,000") {
		t.Errorf("Render shows the optional column: %s", out)
	}
	if !strings.Contains(out, `<a href="/r1">a1</a>`) {
		t.Errorf("row link lost: %s", out)
	}
	// The row link goes on the first cell shown.
	out = tb.Render()
	if !strings.Contains(out, `<a href="/r1">1,000</a>`) || strings.Contains(out, "a1") {
		t.Errorf("row link not on the first visible cell: %s", out)
	}
	if empty := NewTable(keyed().cols...).Choose([]string{"b"}).Render(); !strings.Contains(empty, `colspan="1"`) {
		t.Error("the empty message spans the hidden columns")
	}
}

func TestChooseFallsBack(t *testing.T) {
	if got := keyed().Choose([]string{"zzz"}).Visible(); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Errorf("Choose(zzz).Visible = %v, want [a c]", got)
	}
	if got := keyed().Choose([]string{}).Visible(); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Errorf("Choose([]).Visible = %v, want [a c]", got)
	}
	// Choosing again replaces the earlier choice.
	if got := keyed().Choose([]string{"b"}).Choose(nil).Visible(); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Errorf("Choose(nil) after Choose(b) = %v, want [a c]", got)
	}
}

func TestNeverZeroColumns(t *testing.T) {
	tb := NewTable(Col{Title: "X", Key: "x", Optional: true}, Col{Title: "Y", Key: "y", Optional: true}).AddRow("1", "2")
	if got := tb.Choose(nil).Visible(); !reflect.DeepEqual(got, []string{"x", "y"}) {
		t.Errorf("all-optional table: Visible = %v, want [x y]", got)
	}
	if h, _ := tb.Records(); len(h) != 2 {
		t.Errorf("all-optional table: headers = %v", h)
	}
	if got := tb.Choose([]string{"y"}).Visible(); !reflect.DeepEqual(got, []string{"y"}) {
		t.Errorf("Choose(y).Visible = %v, want [y]", got)
	}
}

func TestParseCols(t *testing.T) {
	q, _ := url.ParseQuery("cols=a,b&cols=c")
	if keys, set := ParseCols(q, "cols"); !reflect.DeepEqual(keys, []string{"a", "b", "c"}) || !set {
		t.Errorf("ParseCols = %v %v, want [a b c] true", keys, set)
	}
	if keys, set := ParseCols(url.Values{}, "cols"); keys != nil || set {
		t.Errorf("no param: ParseCols = %v %v, want nil false", keys, set)
	}
	q, _ = url.ParseQuery("cols=default")
	if keys, set := ParseCols(q, "cols"); keys != nil || !set {
		t.Errorf("default: ParseCols = %v %v, want nil true", keys, set)
	}
	// An all-unchecked picker sends only its empty hidden value.
	q, _ = url.ParseQuery("cols=")
	if keys, set := ParseCols(q, "cols"); keys != nil || !set {
		t.Errorf("empty: ParseCols = %v %v, want nil true", keys, set)
	}
	q, _ = url.ParseQuery("cols=&cols=a")
	if keys, set := ParseCols(q, "cols"); !reflect.DeepEqual(keys, []string{"a"}) || !set {
		t.Errorf("ParseCols = %v %v, want [a] true", keys, set)
	}
	q, _ = url.ParseQuery("cols=+a+,,b")
	if keys, _ := ParseCols(q, "cols"); !reflect.DeepEqual(keys, []string{"a", "b"}) {
		t.Errorf("ParseCols = %v, want [a b]", keys)
	}
}

func TestPickerKeepsOtherParams(t *testing.T) {
	q, _ := url.ParseQuery(`month=2026-11&export=csv&cols=b&wpage=2&q=<x>"`)
	out := keyed().Choose([]string{"a", "b"}).Picker("/revenue", "cols", q).Render()
	for _, want := range []string{
		`<details class="rp-colpick">`,
		`<form method="get" action="/revenue"`,
		`type="hidden" name="month" value="2026-11"`,
		`type="hidden" name="wpage" value="2"`,
		`name="q" value="&lt;x&gt;&#34;"`,
		`<input type="hidden" name="cols" value="">`,
		`name="cols" value="a" checked`,
		`name="cols" value="b" checked`,
		`name="cols" value="c">`,
		`>Show</button>`,
		`>Reset</a>`,
		`cols=default`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("picker lacks %s:\n%s", want, out)
		}
	}
	for _, bad := range []string{`name="export"`, `export=csv`, `type="hidden" name="cols" value="b"`, `<x>`} {
		if strings.Contains(out, bad) {
			t.Errorf("picker holds %s:\n%s", bad, out)
		}
	}
	if strings.Contains(keyed().Render(), "rp-colpick") {
		t.Error("a table without Picker shows a picker")
	}
}
