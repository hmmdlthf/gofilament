package reports

import (
	"strings"
	"testing"
)

func TestTablesFilterFromTheirHeadings(t *testing.T) {
	fill := func(tb *Table, n int) *Table {
		for i := 0; i < n; i++ {
			tb.AddRow("a", i)
		}
		return tb
	}
	cols := []Col{{Title: "Campus"}, {Title: "Owes", Num: true}, {Title: ""}}
	if got := fill(NewTable(cols...), 3).Render(); strings.Count(got, "data-tf=") != 2 || !strings.Contains(got, `data-tf="Owes"`) {
		t.Errorf("three rows: %s", got)
	}
	for name, tb := range map[string]*Table{
		"two rows":       fill(NewTable(cols...), 2),
		"Plain":          fill(NewTable(cols...), 5).Plain(),
		"fields to fill": fill(NewTable(cols...), 3).AddRow(HTML(`<input name="x">`), 1),
	} {
		if got := tb.Render(); strings.Contains(got, "data-tf") {
			t.Errorf("%s: %s", name, got)
		}
	}
	// a hidden token is not a field; the column of its button can't be filtered
	got := fill(NewTable(cols...), 3).AddRow(HTML(`<form><input type="hidden" name="t"><button>Move</button></form>`), 1).Render()
	if strings.Contains(got, `data-tf="Campus"`) || !strings.Contains(got, `data-tf="Owes"`) {
		t.Errorf("a column of buttons: %s", got)
	}
}

func TestLiveList(t *testing.T) {
	if got := LiveList("/x?a=1&b=2", "<p>first</p>"); got != `<div class="gf-live-list" data-live-list="/x?a=1&amp;b=2"><p>first</p></div>` {
		t.Error(got)
	}
}
