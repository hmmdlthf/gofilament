package reports

import (
	"strings"
	"testing"
)

func TestFormula(t *testing.T) {
	out := string(Formula{Label: "Earned", Value: "50,000", Terms: []Term{
		{Label: "Per day", Value: "2,500", Ref: "per_day"}, {Op: "×", Label: "Days", Value: HTML("<b>20</b>"), Ref: "days"}, {Op: "−", Label: "<tax>", Value: "0"},
		{Label: "Per day again", Value: "1", Ref: "per_day"}}}.HTML())
	for _, want := range []string{
		`<b>Earned</b> <i>=</i> <span class="rp-term rp-ref-1" data-rp-ref="per_day">Per day</span> <i>×</i> <span class="rp-term rp-ref-2" data-rp-ref="days">Days</span>`,
		`<span class="rp-term">&lt;tax&gt;</span>`, `<i>+</i> <span class="rp-term rp-ref-1" data-rp-ref="per_day">Per day again`,
		`<span><i>×</i>Days</span><span><b>20</b></span>`, `<div class="rp-strong"><span><i>=</i>Earned</span><span>50,000</span></div>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	if x := (Formula{Label: "Students", Value: "5"}).HTML(); x != "" {
		t.Errorf("a formula with no terms wrote %s", x)
	}
}

func TestWorking(t *testing.T) {
	out := string(Working("1 < 2", "Per day", "<p>why</p>"))
	m := controlsRE.FindStringSubmatch(out)
	if m == nil || !strings.Contains(out, `id="`+m[1]+`"`) || !strings.Contains(out, `>1 &lt; 2</button>`) || strings.Contains(out, "rp-pop-trigger") {
		t.Errorf("working markup: %s", out)
	}
}

// A formula finds the figures it names by these attributes.
func TestFiguresHaveNames(t *testing.T) {
	table := NewTable(Col{Title: "Student"}, Col{Title: "Per day", Key: "per_day", Num: true}).AddRow("Ann", "5").Render()
	for _, want := range []string{`<td data-record="">Ann</td>`, `<td class="rp-num" data-col="per_day">5</td>`} {
		if !strings.Contains(table, want) {
			t.Errorf("no %s in %s", want, table)
		}
	}
	if out := Tiles(Tile{Label: "Owes & owed", Value: "1", URL: "/x", Info: "<p>why</p>"}); strings.Count(out, `data-rp-name="Owes &amp; owed"`) != 1 {
		t.Errorf("the tile has no name: %s", out)
	}
}

// Two formulas in one panel share their colours: a cell or card can't take two.
func TestFormulasShareColours(t *testing.T) {
	out := string(Formulas(
		Formula{Intro: "First:", Label: "A", Value: "3", Terms: []Term{{Label: "b", Value: "1", Ref: "B"}, {Op: "+", Label: "c", Value: "2", Ref: "C"}}},
		Formula{Label: "C", Value: "2", Terms: []Term{{Label: "c", Value: "2", Ref: "C"}, {Op: "+", Label: "d", Value: "0", Ref: "D"}}, Note: "Done."},
		Formula{Label: "empty"}))
	for want, n := range map[string]int{`rp-ref-1" data-rp-ref="B"`: 1, `rp-ref-2" data-rp-ref="C"`: 2, `rp-ref-3" data-rp-ref="D"`: 1, "<p>First:</p>": 1, "<p>Done.</p>": 1, "empty": 0} {
		if got := strings.Count(out, want); got != n {
			t.Errorf("%q stands %d times, want %d: %s", want, got, n, out)
		}
	}
}
